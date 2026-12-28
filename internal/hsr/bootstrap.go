package hsr

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"silver-wolf-launcher/internal/proc"
)

// BootstrapResult 描述一次服务端首次初始化做了什么。
type BootstrapResult struct {
	// Generated 表示为了生成 Config.json / Hotfix.json 启动过服务端一次。
	Generated bool
	// Normalized 表示把通配的 BindAddress 改成了 127.0.0.1。
	Normalized bool
	// Backup 是修改 Config.json 前的备份路径（未修改时为空）。
	Backup string
}

// EnsureBootstrapped 让一个新解压的服务端目录达到可被启动器拉起的状态：
//
//  1. Config.json 或 Config/Hotfix.json 缺失时，按服务端的正常流程启动一次，
//     等它生成这两个文件后停止。4.8.0 的新包默认不带 Config.json，而启动器的
//     版本闸门与端口校验都必须先有 Hotfix.json / Config.json。
//  2. 把通配的 BindAddress（0.0.0.0 / :: / 空）改为 127.0.0.1：上游 4.8.0 默认
//     绑 0.0.0.0，既暴露到局域网又不满足 ADR-006 的 loopback 闸门。只改
//     BindAddress，PublicAddress 与其余配置原样保留；修改前备份 Config.json。
//
// 调用方必须确保服务端当前没有在运行。
func EnsureBootstrapped(dir string) (BootstrapResult, error) {
	var res BootstrapResult
	s := Server{Dir: dir, Name: filepath.Base(filepath.Clean(dir))}
	if !isFile(s.Exe()) {
		return res, fmt.Errorf("服务端目录下没有 March7thHoney.exe: %s", dir)
	}

	cfgPath := filepath.Join(dir, "Config.json")
	hotfixPath := filepath.Join(dir, "Config", "Hotfix.json")
	if !isFile(cfgPath) || !isFile(hotfixPath) {
		if err := bootstrapServer(s, cfgPath, hotfixPath); err != nil {
			return res, err
		}
		res.Generated = true
	}

	changed, backup, err := normalizeBindLoopback(cfgPath)
	if err != nil {
		return res, err
	}
	res.Normalized = changed
	res.Backup = backup
	return res, nil
}

// bootstrapServer 启动服务端一次，等它生成配置后优雅停止。
//
// 日志仍写到 ServerLogPath（在 Config/Logs 之外）：服务端退出时会打包自己的
// Config/Logs，父进程持有那里面的句柄会让它退出失败。
func bootstrapServer(s Server, cfgPath, hotfixPath string) error {
	logPath := ServerLogPath(s.Dir)
	cmd, err := s.Start(StartOptions{LogPath: logPath})
	if err != nil {
		return fmt.Errorf("首次启动服务端失败: %w", err)
	}
	pid := cmd.Process.Pid

	deadline := time.Now().Add(45 * time.Second)
	generated := false
	for time.Now().Before(deadline) {
		if isFile(cfgPath) && isFile(hotfixPath) {
			generated = true
			break
		}
		if !proc.Alive(pid) {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	// Hotfix.json 与 Config.json 陆续写出，稍等落盘完整再读。
	if generated {
		time.Sleep(800 * time.Millisecond)
	}
	_, _ = StopGraceful(pid, 15*time.Second)
	if !generated {
		return fmt.Errorf("服务端首次启动未生成 Config.json 与 Config/Hotfix.json（日志 %s）", logPath)
	}
	// 停止后端口可能还在释放；等一下，避免紧接着的启动撞上 TIME_WAIT/旧监听。
	time.Sleep(500 * time.Millisecond)
	return nil
}

// normalizeBindLoopback 把 Config.json 里 HttpServer/GameServer 的 BindAddress
// 从通配地址改成 127.0.0.1。
//
// 只动这两个字段；其余顶层与嵌套字段通过 json.RawMessage 原样保留。已有
// Config.json 不是合法 JSON、或写回失败时返回错误，不破坏原文件。
func normalizeBindLoopback(cfgPath string) (bool, string, error) {
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return false, "", fmt.Errorf("读取服务端 Config.json 失败: %w", err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return false, "", fmt.Errorf("服务端 Config.json 不是合法 JSON: %w", err)
	}

	changed := false
	for _, section := range []string{"HttpServer", "GameServer"} {
		secRaw, ok := root[section]
		if !ok {
			continue
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(secRaw, &fields); err != nil {
			return false, "", fmt.Errorf("服务端 Config.json 的 %s 段无法解析: %w", section, err)
		}
		bindRaw, ok := fields["BindAddress"]
		if !ok {
			continue
		}
		var addr string
		if err := json.Unmarshal(bindRaw, &addr); err != nil {
			continue
		}
		if !isWildcardBind(addr) {
			continue
		}
		newAddr, _ := json.Marshal("127.0.0.1")
		fields["BindAddress"] = newAddr
		secOut, err := json.Marshal(fields)
		if err != nil {
			return false, "", fmt.Errorf("重写 %s 段失败: %w", section, err)
		}
		root[section] = secOut
		changed = true
	}
	if !changed {
		return false, "", nil
	}

	backup := fmt.Sprintf("%s.bak-%s", cfgPath, time.Now().Format("20060102-150405"))
	if err := os.WriteFile(backup, raw, 0o600); err != nil {
		return false, "", fmt.Errorf("备份服务端 Config.json 失败: %w", err)
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, "", fmt.Errorf("序列化服务端 Config.json 失败: %w", err)
	}
	out = append(out, '\n')
	tmp := cfgPath + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return false, "", fmt.Errorf("写入服务端 Config.json 失败: %w", err)
	}
	if err := os.Rename(tmp, cfgPath); err != nil {
		_ = os.Remove(tmp)
		return false, "", fmt.Errorf("替换服务端 Config.json 失败: %w", err)
	}
	return true, backup, nil
}

// isWildcardBind 判断 BindAddress 是否监听所有网卡。空串在 Kestrel/上游里
// 同样表示绑定全部接口，不能当成「不用改」。
func isWildcardBind(addr string) bool {
	switch strings.ToLower(strings.TrimSpace(addr)) {
	case "", "0.0.0.0", "::", "[::]", "*":
		return true
	default:
		return false
	}
}
