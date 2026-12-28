package gamelab

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/proc"
)

type run struct {
	Channel  string     `json:"channel"`
	Host     identity   `json:"host"`
	Children []identity `json:"children"`
	Phase    string     `json:"phase"`
	Message  string     `json:"message"`
	Nonce    string     `json:"nonce"`
	Started  time.Time  `json:"started"`
}

func (l Layout) readRun() (run, error) {
	b, err := readSmall(filepath.Join(l.Data, "run.json"), 16384)
	if os.IsNotExist(err) {
		return run{Phase: "idle"}, nil
	}
	var r run
	if err != nil || json.Unmarshal(b, &r) != nil || len(r.Nonce) != 32 {
		return r, errors.New("无法核对服务端会话文件")
	}
	if _, err := hex.DecodeString(r.Nonce); err != nil {
		return r, errors.New("服务端会话标识无效")
	}
	if r.Channel != l.Channel && !(l.Key == WuWa && r.Channel == "") {
		if r.active() && r.Host.alive() {
			return run{}, errors.New("其他版本的服务端正在运行，请刷新")
		}
		return run{Phase: "idle"}, nil
	}
	if r.active() && !r.Host.alive() {
		return run{Phase: "failed", Message: "管理进程已退出，请检查端口和最后的日志"}, nil
	}
	return r, nil
}
func (r run) active() bool {
	return r.Phase == "starting" || r.Phase == "ready" || r.Phase == "stopping" || r.Phase == "attention"
}
func (l Layout) stopPath(nonce string) string {
	return filepath.Join(l.Data, "stop-"+filepath.Base(nonce)+".json")
}
func (l Layout) requested(r run) bool  { return isFile(l.stopPath(r.Nonce)) }
func (l Layout) lock() (func(), error) { return exclusive(filepath.Join(l.Data, "owner.lock")) }

type Port struct {
	Endpoint
	PID      int  `json:"pid"`
	Verified bool `json:"verified"`
	Conflict bool `json:"conflict"`
}

func inspectPorts(endpoints []Endpoint, owners []identity, table win.Listeners) ([]Port, bool, error) {
	ports := make([]Port, 0, len(endpoints))
	ready := true
	var problem error
	for _, e := range endpoints {
		rows := table.TCP[e.Port]
		if e.Protocol == "UDP" {
			rows = table.UDP[e.Port]
		}
		p := Port{Endpoint: e}
		if len(rows) > 0 {
			p.PID = rows[0].PID
			p.Verified = len(rows) == 1 && rows[0].Local && p.PID > 0 && e.Service < len(owners) && owners[e.Service].PID == p.PID
			if !p.Verified {
				p.Conflict = true
				if problem == nil {
					problem = fmt.Errorf("%s %d 已占用或未独占绑定 127.0.0.1，已阻止连接", e.Protocol, e.Port)
				}
			}
		}
		ready = ready && p.Verified
		ports = append(ports, p)
	}
	return ports, ready, problem
}
func (l Layout) ports(r run) ([]Port, bool, error) {
	table, err := win.ReadListeners()
	if err != nil {
		return nil, false, fmt.Errorf("读取网络端点失败: %w", err)
	}
	var ids []identity
	if r.active() {
		ids = append([]identity(nil), r.Children...)
		for i, p := range ids {
			if !p.alive() {
				ids[i] = identity{}
			}
		}
	}
	return inspectPorts(l.endpoints(), ids, table)
}

func (l Layout) idle() error {
	if _, _, err := l.ports(run{}); err != nil {
		return err
	}
	{
		names := l.Services
		if l.Key == Genshin {
			names = names[:1]
		} // Other Java processes may belong to unrelated applications.
		processes, err := proc.FindByName(names...)
		if err != nil {
			return err
		}
		if len(processes) > 0 {
			return errors.New("已有同名服务端进程，请先从原入口正常停止")
		}
	}
	return nil
}

// Host owns a single game's children independently of Wails. It is the only
// process allowed to signal them. The stop request contains no PID or command.
func Host(args []string) error {
	if len(args) != 3 {
		return errors.New("无效启动参数")
	}
	nonce, err := hex.DecodeString(args[1])
	if err != nil || len(nonce) != 16 {
		return errors.New("无效会话标识")
	}
	l, err := Resolve(args[0])
	if err != nil {
		return err
	}
	release, err := l.lock()
	if err != nil {
		return err
	}
	defer release()
	if err = l.current(); err != nil {
		return err
	}
	if args[2] != l.Channel {
		return errors.New("启动前版本选择已变更")
	}
	if err = l.pinEdition(); err != nil {
		return err
	}
	id, err := identify(os.Getpid())
	if err != nil {
		return err
	}
	r := run{Host: id, Channel: l.Channel, Nonce: args[1], Started: time.Now()}
	defer os.Remove(l.stopPath(r.Nonce))
	book, err := l.openLog()
	if err != nil {
		return err
	}
	defer book.close()
	publish := func(phase, message string) error {
		r.Phase, r.Message = phase, redact(message)
		book.line("银狼", message)
		return saveJSON(filepath.Join(l.Data, "run.json"), r)
	}
	if err := publish("starting", "正在核对本机端口和服务端文件"); err != nil {
		return err
	}
	plans, problem := l.plan()
	if problem == nil {
		problem = l.verifyPlan(plans)
	}
	if problem == nil {
		problem = l.idle()
	}
	var children []*child
	r.Children = make([]identity, len(plans))
	start := func(i int) error {
		c, err := launchService(plans[i], book)
		if c != nil {
			children = append(children, c)
			r.Children[i] = c.id
		}
		if err != nil {
			return err
		}
		if l.Key == Genshin && i == 1 {
			return publish("starting", "正在加载 AstaPS 本地资源，首次启动可能需要几分钟")
		}
		return publish("starting", fmt.Sprintf("%s 已启动，等待本机接口", plans[i].name))
	}
	if problem == nil {
		for i := range plans {
			if l.requested(r) {
				break
			}
			if problem = start(i); problem != nil {
				break
			}
			if i == 0 && l.Key == Genshin {
				if problem = l.waitMongo(r, children[0]); problem != nil {
					break
				}
			}
		}
	}
	deadline := r.Started.Add(l.timeout())
	// Checking a stop-file is cheap. Poll the OS tables only while starting.
	for problem == nil && !l.requested(r) {
		for _, c := range children {
			if c.exited() {
				problem = fmt.Errorf("%s 提前退出，请查看本次日志", c.name)
				break
			}
		}
		if problem != nil {
			break
		}
		if r.Phase == "starting" {
			if time.Now().After(deadline) {
				problem = errors.New("服务端就绪超时，已取消本次启动")
				break
			}
			_, ok, err := l.ports(r)
			if err != nil {
				problem = err
				break
			}
			if ok {
				problem = publish("ready", "已核验所有本机监听地址和进程")
			}
		}
		time.Sleep(350 * time.Millisecond)
	}
	if problem != nil {
		book.line("银狼", problem.Error())
	}
	// Reverse dependency order: game -> login -> config, login before config.
	for i := len(children) - 1; i >= 0; i-- {
		c := children[i]
		for !c.exited() {
			_ = publish("stopping", "正在保存并关闭 "+c.name)
			if err := c.interrupt(); err != nil && !c.exited() {
				_ = publish("attention", c.name+" 尚未退出："+err.Error())
				_ = os.Remove(l.stopPath(r.Nonce))
				for !c.exited() && !l.requested(r) {
					time.Sleep(time.Second)
				}
			}
		}
	}
	if problem != nil && !errors.Is(problem, context.Canceled) {
		_ = publish("failed", problem.Error())
		return problem
	}
	return publish("idle", "服务端已关闭")
}

func (l Layout) Start(ctx context.Context) error {
	if e := l.current(); e != nil {
		return e
	}
	if _, err := l.plan(); err != nil {
		return err
	}
	r, err := l.readRun()
	if err != nil {
		return err
	}
	if r.Phase == "ready" {
		if _, ok, e := l.ports(r); e == nil && ok {
			return nil
		}
		return errors.New("端口或进程身份变化，请重新启动服务端")
	}
	if r.active() {
		return errors.New("请等待当前服务端操作结束")
	}
	if err = l.idle(); err != nil {
		return err
	}
	nonce := make([]byte, 16)
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	token := hex.EncodeToString(nonce)
	pid, err := spawnHost(l, token)
	if err != nil {
		return err
	}
	timeout := time.NewTimer(l.timeout() + 10*time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(220 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return errors.New("启动超时，请查看服务端状态")
		case <-tick.C:
			current, err := l.readRun()
			if err != nil {
				return err
			}
			if current.Nonce == token {
				switch current.Phase {
				case "ready":
					return nil
				case "failed", "attention":
					return errors.New(current.Message)
				case "idle", "stopping":
					return errors.New("已取消启动")
				}
			}
			if !proc.Alive(pid) {
				return errors.New("管理进程退出或已有其他启动任务，请检查服务端状态")
			}
		}
	}
}

func (l Layout) Stop(ctx context.Context) error {
	if e := l.current(); e != nil {
		return e
	}
	r, err := l.readRun()
	if err != nil {
		return err
	}
	if !r.active() {
		return errors.New("当前没有由银狼管理的服务端")
	}
	if r.Phase == "ready" {
		// A cold start may be cancelled, but once ready do not stop the
		// server between the final ownership check and the client appearing.
		release, e := exclusive(filepath.Join(l.Data, "launch.lock"))
		if e != nil {
			return errors.New("正在启动客户端，请稍后再停止服务端")
		}
		defer release()
	}
	if l.privateGameMayRun() {
		return errors.New("请先正常退出游戏，避免损坏存档")
	}
	if err = saveJSON(l.stopPath(r.Nonce), true); err != nil {
		return err
	}
	deadline := time.NewTimer(time.Minute)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("仍在等待服务端退出，请查看日志")
		case <-tick.C:
			state, e := l.readRun()
			if e != nil {
				return e
			}
			if state.Nonce != r.Nonce {
				return errors.New("会话已切换，请刷新")
			}
			if state.Phase == "attention" && !l.requested(state) {
				return errors.New(state.Message)
			}
			if !state.active() && !r.Host.alive() {
				if state.Phase == "failed" {
					return errors.New(state.Message)
				}
				return nil
			}
		}
	}
}
