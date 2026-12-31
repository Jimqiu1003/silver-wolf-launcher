package hsr

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Runtime 是服务端 Config.json 里对启动链路有意义的那部分。
//
// 只读。本项目不写服务端的配置文件——那是服务端自己的地盘，它退出时还会回写。
type Runtime struct {
	// HTTPAddress 是 dispatch/gateway 的绑定地址。
	HTTPAddress string
	HTTPPort    int
	// PublicAddress 是服务端对外宣告的地址。配成 127.0.0.1 时，
	// dispatch 返回的 dispatch_url 与 gateway 返回的服务器地址都是 loopback，
	// 客户端因此不需要任何地址改写（见 docs/archive/P2-PROBE.md）。
	PublicAddress string
	UseSSL        bool

	GameAddress       string
	GamePublicAddress string
	GamePort          int
	GameServerID      string
	GameServerName    string

	DatabaseType string
	DatabaseName string
	DatabaseDir  string
}

// serverConfigFile 只取需要的字段，其余忽略。
type serverConfigFile struct {
	HttpServer struct {
		BindAddress   string `json:"BindAddress"`
		PublicAddress string `json:"PublicAddress"`
		Port          int    `json:"Port"`
		UseSSL        bool   `json:"UseSSL"`
	} `json:"HttpServer"`
	GameServer struct {
		BindAddress    string `json:"BindAddress"`
		PublicAddress  string `json:"PublicAddress"`
		Port           int    `json:"Port"`
		GameServerID   string `json:"GameServerId"`
		GameServerName string `json:"GameServerName"`
	} `json:"GameServer"`
	Path struct {
		DatabasePath string `json:"DatabasePath"`
	} `json:"Path"`
	Database struct {
		DatabaseType string `json:"DatabaseType"`
		DatabaseName string `json:"DatabaseName"`
	} `json:"Database"`
}

// Runtime 读取并解析服务端的 Config.json。
func (s Server) Runtime() (Runtime, error) {
	path := filepath.Join(s.Dir, "Config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return Runtime{}, fmt.Errorf("读取服务端配置失败: %w", err)
	}
	var raw serverConfigFile
	if err := json.Unmarshal(data, &raw); err != nil {
		return Runtime{}, fmt.Errorf("服务端配置不是合法 JSON（%s）: %w", path, err)
	}

	rt := Runtime{
		HTTPAddress:       raw.HttpServer.BindAddress,
		HTTPPort:          raw.HttpServer.Port,
		PublicAddress:     raw.HttpServer.PublicAddress,
		UseSSL:            raw.HttpServer.UseSSL,
		GameAddress:       raw.GameServer.BindAddress,
		GamePublicAddress: raw.GameServer.PublicAddress,
		GamePort:          raw.GameServer.Port,
		GameServerID:      raw.GameServer.GameServerID,
		GameServerName:    raw.GameServer.GameServerName,
		DatabaseType:      raw.Database.DatabaseType,
		DatabaseName:      raw.Database.DatabaseName,
	}
	if raw.Path.DatabasePath != "" {
		rt.DatabaseDir = filepath.Join(s.Dir, filepath.FromSlash(raw.Path.DatabasePath))
	} else {
		rt.DatabaseDir = filepath.Join(s.Dir, "Config", "Database")
	}
	return rt, nil
}

// Validate 检查服务端配置里必须有效的字段。
//
// 端口为 0 或越界时不能继续：后续「等 TCP/UDP 就绪」会挂到超时，
// 而现象只是「服务端没起来」，极难归因。
func (rt Runtime) Validate() error {
	if rt.HTTPPort < 1 || rt.HTTPPort > 65535 {
		return fmt.Errorf("服务端 Config.json 的 HttpServer.Port 无效（%d），拒绝启动", rt.HTTPPort)
	}
	if rt.GamePort < 1 || rt.GamePort > 65535 {
		return fmt.Errorf("服务端 Config.json 的 GameServer.Port 无效（%d），拒绝启动", rt.GamePort)
	}
	return nil
}

// CheckPorts 比较本项目配置的端口与服务端实际绑定的端口。
//
// 为什么必须查：私服会话会「等 TCP <配置端口> 就绪」。如果两者不一致，等待
// 会一直挂到超时，而现象只是「服务端没起来」，极难归因。宁可启动前就报错。
func (rt Runtime) CheckPorts(httpPort, gamePort int) error {
	if httpPort != 0 && rt.HTTPPort != 0 && httpPort != rt.HTTPPort {
		return fmt.Errorf(
			"端口不一致：配置里 dispatch/gateway 是 %d，服务端 Config.json 实际是 %d。\n"+
				"  改用 `silverwolf-cli config --http-port %d --save` 对齐，或修改服务端配置",
			httpPort, rt.HTTPPort, rt.HTTPPort)
	}
	if gamePort != 0 && rt.GamePort != 0 && gamePort != rt.GamePort {
		return fmt.Errorf(
			"端口不一致：配置里游戏端口是 %d，服务端 Config.json 实际是 %d。\n"+
				"  改用 `silverwolf-cli config --game-port %d --save` 对齐，或修改服务端配置",
			gamePort, rt.GamePort, rt.GamePort)
	}
	return nil
}

// LoopbackPublic 报告服务端是否把自己宣告在 loopback 上。
//
// 这一点直接决定客户端要不要改写地址：配成 127.0.0.1 时，dispatch 与 gateway
// 返回的都是 loopback，客户端顺着走即可。
func (rt Runtime) LoopbackPublic() bool {
	if rt.PublicAddress == "" {
		return false
	}
	if rt.PublicAddress == "localhost" {
		return true
	}
	ip := net.ParseIP(rt.PublicAddress)
	return ip != nil && ip.IsLoopback()
}

// Address 拼出 dispatch/gateway 的绑定地址。
func (rt Runtime) Address() string {
	return net.JoinHostPort(rt.HTTPAddress, strconv.Itoa(rt.HTTPPort))
}

// ValidateLoopback 检查服务端对外宣告与绑定的四个地址是否都是 loopback。
//
// ADR-006 的前提是整条链路只用 loopback 字面量：配成 LAN IP 时客户端会被指到
// 那个地址，我们的本地代理根本不在路径上，链路设计立刻失效。
// 因此这不是提示项，而是启动前的硬校验。
func (rt Runtime) ValidateLoopback() error {
	checks := []struct{ name, addr string }{
		{"HttpServer.BindAddress", rt.HTTPAddress},
		{"HttpServer.PublicAddress", rt.PublicAddress},
		{"GameServer.BindAddress", rt.GameAddress},
		{"GameServer.PublicAddress", rt.GamePublicAddress},
	}
	var bad []string
	for _, c := range checks {
		// 用与运行期一致的判定：能通过这里的地址，就一定是程序真的能连的地址。
		// 旧实现用宽松的 isLoopbackAddr（接受 ::1 / localhost），
		// 而探测固定拨 127.0.0.1，于是「校验通过但永远连不上」。
		//
		// 空值单独拒绝：NormalizeListenAddr 把空当成「用默认回环」，
		// 但服务端配置里留空往往意味着「绑定所有接口」，不能默默替他决定。
		if strings.TrimSpace(c.addr) == "" {
			bad = append(bad, fmt.Sprintf("%s 为空（必须显式写出 127.0.0.1）", c.name))
			continue
		}
		if _, err := NormalizeListenAddr(c.addr); err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", c.name, err))
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("服务端地址必须全部是 loopback（ADR-006）：%s", strings.Join(bad, "，"))
	}
	return nil
}

// isLoopbackAddr 判断一个地址字面量是否指向本机。
func isLoopbackAddr(s string) bool {
	if s == "" {
		return false
	}
	if strings.EqualFold(s, "localhost") {
		return true
	}
	ip := net.ParseIP(s)
	return ip != nil && ip.IsLoopback()
}

// NormalizeListenAddr 把配置里的地址规整成程序**真正支持**的监听地址。
//
// 这是 R6-09 的统一入口。此前的约束不一致：
// ValidateLoopback 接受 "localhost" 和 "::1"，而就绪探测固定拨 127.0.0.1。
// 配成 ::1 时校验通过，但永远连不上，表现为「等待服务端就绪超时」。
//
// 现在只认 IPv4 回环：
//
//	""            → 127.0.0.1
//	"localhost"   → 127.0.0.1
//	127.x.x.x     → 原样返回
//	其他一切       → 明确报错（包括 ::1）
func NormalizeListenAddr(addr string) (string, error) {
	s := strings.TrimSpace(addr)
	if s == "" || strings.EqualFold(s, "localhost") {
		return "127.0.0.1", nil
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return "", fmt.Errorf("地址无法识别：%q（只支持 IPv4 回环地址）", addr)
	}
	if ip.To4() == nil {
		return "", fmt.Errorf("地址 %q 是 IPv6；本程序只支持 IPv4 回环（127.0.0.1）", addr)
	}
	if !ip.IsLoopback() {
		return "", fmt.Errorf("地址 %q 不是回环地址；私服链路必须全部在本机", addr)
	}
	return ip.To4().String(), nil
}
