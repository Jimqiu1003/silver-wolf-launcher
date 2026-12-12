package app

import (
	"os"
	"path/filepath"
	"strings"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/hsr"
)

// DiscoverSettings 只返回建议。已保存的设置和编辑中的草稿由界面分别保留。
func (l *Launcher) DiscoverSettings(game, server string) config.Config {
	c := config.Default()
	if game != "" {
		c.GamePath = game
	}
	if server != "" {
		c.ServerPath = server
	}
	if c.ServerPath == "" {
		c.HTTPPort, c.GamePort = 0, 0
		return c
	}
	if server == "" && c.GamePath != "" {
		if ver, err := hsr.ClientVersion(c.GamePath); err == nil {
			servers, _ := hsr.FindServers(filepath.Dir(c.ServerPath))
			for i := len(servers) - 1; i >= 0; i-- {
				if declared, err := servers[i].DeclaredVersionStrict(); err == nil && hsr.Compatible(ver, declared) {
					c.ServerPath = servers[i].Dir
					break
				}
			}
		}
	}
	if rt, err := (hsr.Server{Dir: c.ServerPath}).Runtime(); err == nil && rt.Validate() == nil {
		c.HTTPPort, c.GamePort = rt.HTTPPort, rt.GamePort
	} else {
		c.HTTPPort, c.GamePort = 0, 0
	}
	return c
}

type SessionReview struct {
	Time  string `json:"time"`
	Stage string `json:"stage"`
}

// 只返回最近的阶段，不把日志里的请求参数、路径或登录信息带到摘要里。
func (l *Launcher) SessionReviews() ([]SessionReview, error) {
	dir, err := config.Dir()
	if err != nil {
		return nil, err
	}
	logs, err := filepath.Glob(filepath.Join(dir, "logs", "session-*.log"))
	if err != nil {
		return nil, err
	}
	out := []SessionReview{}
	for i := len(logs) - 1; i >= 0 && i >= len(logs)-20 && len(out) < 6; i-- {
		name := filepath.Base(logs[i])
		if len(name) != len("session-20060102-150405.log") {
			continue
		}
		raw, err := tailFile(logs[i], 300)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		stage := reviewStage(raw)
		if stage != "" {
			out = append(out, SessionReview{Time: name[8:12] + "-" + name[12:14] + "-" + name[14:16] + " " + name[17:19] + ":" + name[19:21] + ":" + name[21:23], Stage: stage})
		}
	}
	return out, nil
}

func reviewStage(raw string) string {
	stage := ""
	for _, line := range strings.Split(raw, "\n") {
		if len(line) < 9 || line[2] != ':' || line[5] != ':' {
			continue
		}
		body := line[9:]
		if rest, ok := strings.CutPrefix(body, "连接检查 ["); ok {
			v, _, ok := strings.Cut(rest, "]")
			if ok {
				switch v {
				case "waiting", "delayed", "dispatch", "login", "gateway", "handshake", "confirmed", "offline", "unknown":
					stage = v
				}
			}
		} else if strings.HasPrefix(body, "启动失败：") {
			stage = "failed"
			switch {
			case strings.Contains(body, "端口"):
				stage = "ports"
			case strings.Contains(body, "初始化"):
				stage = "boot"
			case strings.Contains(body, "接口"):
				stage = "service"
			}
		}
	}
	return stage
}
