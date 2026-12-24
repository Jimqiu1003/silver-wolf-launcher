//go:build windows

package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/netenv"
	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/proc"
)

// March7thHoney 的输出是跨多次启动的追加文件。只处理标记点之后的完整行。
// 截断、替换或首次定位失败时停止采信，不能把旧玩家的记录当成本次连接。
type serverTail struct {
	path    string
	file    os.FileInfo
	offset  int64
	partial []byte
	err     error
}

func newServerTail(path string) *serverTail {
	t := &serverTail{path: path}
	info, err := os.Stat(path)
	if err == nil {
		t.file, t.offset = info, info.Size()
	} else if !os.IsNotExist(err) {
		t.err = err
	}
	return t
}

func (t *serverTail) read(visit func(string)) error {
	if t.err != nil {
		return t.err
	}
	f, err := os.Open(t.path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < t.offset || (t.file != nil && !os.SameFile(t.file, info)) {
		t.err = errors.New("服务端日志已更换或截断")
		return t.err
	}
	t.file = info
	if info.Size() == t.offset {
		return nil
	}
	data, err := io.ReadAll(io.NewSectionReader(f, t.offset, min(info.Size()-t.offset, 1<<20)))
	if err != nil {
		return err
	}
	t.offset += int64(len(data))
	buf := append(t.partial, data...)
	for {
		line, rest, ok := bytes.Cut(buf, []byte{'\n'})
		if !ok {
			break
		}
		visit(strings.TrimSuffix(string(line), "\r"))
		buf = rest
	}
	if len(buf) > 65536 {
		buf = nil
	}
	t.partial = bytes.Clone(buf)
	return nil
}

func watchServer(ctx context.Context, pid int, cancel context.CancelFunc) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !proc.Alive(pid) {
				cancel()
				return
			}
		}
	}
}

func waitInitialized(ctx context.Context, tail *serverTail) error {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		ready := false
		err := tail.read(func(line string) {
			if strings.Contains(line, "][Program] 启动完成") || strings.Contains(line, "][Program] Startup complete") {
				ready = true
			}
		})
		if err != nil {
			return err
		}
		if ready {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// Connection 只保存阶段、时间和本地环境标志，不保存账号、请求内容或客户端端口。
type Connection struct {
	ProxyOn       bool   `json:"proxyOn"`
	ProxyObserved bool   `json:"proxyObserved"`
	Reused        bool   `json:"reused"`
	Sampled       bool   `json:"sampled"`
	Stage         string `json:"stage"`
	Message       string `json:"message"`
	CheckedAt     string `json:"checkedAt"`
	Confirmed     bool   `json:"confirmed"`
}

type evidence struct {
	dispatch, login, gateway, accepted, confirmed bool
	peer                                          string
}

var localHandshake = regexp.MustCompile(`^\[\d\d:\d\d:\d\d\]\[GameServer\] Accepting game handshake from (127\.0\.0\.1:[0-9]+)\.`)

// 4.8.0 起 PlayerGetToken 接受后的 Info 级日志（旧 Debug 行默认日志级别看不到）。
// 中文 / 繁体 / 英文三种语言包都要认；只认本机回环的远程地址。
var localPlayerConnected = regexp.MustCompile(`^\[\d\d:\d\d:\d\d\]\[GameServer\] (?:玩家 [0-9]+ 已从|玩家 [0-9]+ 已從|Player [0-9]+ connected from) (127\.0\.0\.1:[0-9]+)`)

func (e *evidence) observe(line string) {
	switch {
	case strings.Contains(line, "][ComboLoginV2]") && strings.Contains(line, "Combo login validated"):
		e.login = true
	case strings.Contains(line, "][GatewayServer] Client request: query_gateway"):
		e.gateway = true
	case strings.Contains(line, "][GameServer]"):
		if m := localPlayerConnected.FindStringSubmatch(line); m != nil {
			e.peer = m[1]
			e.accepted = true
			e.confirmed = true
			return
		}
		if match := localHandshake.FindStringSubmatch(line); match != nil {
			e.peer = match[1]
			e.accepted = false
		} else if e.peer != "" {
			if strings.Contains(line, "][GameServer] PlayerGetToken accepted. remote="+e.peer+" ") {
				e.accepted = true
			}
			if e.accepted && strings.HasSuffix(line, "][GameServer] "+e.peer+" key exchange successful") {
				e.confirmed = true
			}
		}
	}
}

func (e evidence) result(elapsed time.Duration, logOK, alive bool) Connection {
	var stage, msg string
	switch {
	case !alive:
		stage, msg = "offline", "本地服务端已退出，请正常退出游戏后重试"
	case e.confirmed:
		stage, msg = "confirmed", "本次已确认本地玩家握手和密钥交换"
	case !logOK:
		stage, msg = "unknown", "无法读取本次服务端日志，不能确认玩家连接"
	case e.peer != "":
		stage, msg = "handshake", "已收到本地握手，尚未确认交换完成"
	case e.gateway:
		stage, msg = "gateway", "本地网关已收到请求，等待玩家握手"
	case e.login:
		stage, msg = "login", "本地登录已验证，等待网关请求"
	case e.dispatch:
		stage, msg = "dispatch", "已观察到本地分发响应，等待本地登录"
	case elapsed >= 30*time.Second:
		stage, msg = "delayed", "尚未确认客户端获得本地分发响应。请核对登录界面，暂勿输入正式账号"
	default:
		stage, msg = "waiting", "服务端已就绪，等待客户端请求本地分发"
	}
	return Connection{Stage: stage, Message: msg, Confirmed: e.confirmed}
}

// Windows 支持单个代理或按协议指定代理。只采样本地 IPv4，不解析域名。
func proxyPorts(r netenv.Report) []uint16 {
	var ports []uint16
	if !r.ProxyOn {
		return nil
	}
	for _, part := range strings.Split(r.ProxyAddr, ";") {
		if _, v, ok := strings.Cut(part, "="); ok {
			part = v
		}
		host, p, err := net.SplitHostPort(strings.TrimSpace(part))
		if err != nil || !(host == "127.0.0.1" || strings.EqualFold(host, "localhost")) {
			continue
		}
		if n, err := strconv.ParseUint(p, 10, 16); err == nil && n > 0 {
			ports = append(ports, uint16(n))
		}
	}
	return ports
}

// 只观察已有记录，超时不强退游戏。用户停在标题画面数分钟也能继续确认。
func (r *runner) followPlayer(done <-chan struct{}, tail *serverTail, pid, gamePID int, reused bool, env netenv.Report, change func(Connection)) Connection {
	var e evidence
	var previous Connection
	ports := proxyPorts(env)
	observed := false
	started := time.Now()
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	for {
		ended := false
		select {
		case <-done:
			ended = true
		case <-timer.C:
		}
		var logErr error
		if !e.confirmed {
			logErr = tail.read(e.observe)
		}
		e.dispatch = r.clientDispatch.Load()
		c := e.result(time.Since(started), logErr == nil, proc.Alive(pid))
		if !ended && !observed && !c.Confirmed && time.Since(started) <= 90*time.Second {
			observed = win.ConnectedToLoopback(gamePID, ports)
		}
		c.Sampled, c.ProxyOn, c.ProxyObserved, c.Reused = !env.ProxyUnknown, env.ProxyOn, observed, reused
		if c.Stage == "delayed" && observed {
			c.Message = "尚未确认本地分发响应，游戏曾连接系统代理端口。请勿输入正式账号，可退出后核对代理状态"
		}
		if c != previous {
			r.printf("连接检查 [%s] %s", c.Stage, c.Message)
			change(c)
			previous = c
		}
		if ended {
			c.CheckedAt = time.Now().Format(time.RFC3339)
			return c
		}
	}
}

func saveConnection(c Connection) error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "connection-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return replaceFile(f.Name(), filepath.Join(dir, "last-private.json"))
}

func LastConnection() *Connection {
	dir, err := config.Dir()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, "last-private.json"))
	var c Connection
	if err != nil || json.Unmarshal(data, &c) != nil || c.CheckedAt == "" {
		return nil
	}
	return &c
}
