package gamelab

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type command struct {
	name, exe, dir string
	args           []string
}

func (l Layout) binary(name string) string {
	return filepath.Join(l.ServerPath, "zig-out", "bin", name)
}

func (l Layout) plan() ([]command, error) {
	if isFile(l.updateMarker()) {
		return nil, errors.New("服务端更新未完成，先核对备份和组件版本")
	}
	if !isDir(l.ServerPath) {
		return nil, errors.New("未找到 " + l.Server + " 服务端目录")
	}
	switch l.Key {
	case Genshin:
		return l.genshinPlan()
	case ZZZ:
		return l.ceciliaPlan()
	}
	if l.Key == WuWa && (!isDir(filepath.Join(l.ServerPath, "assets", "BinData")) || !isDir(filepath.Join(l.ServerPath, "state", "cfg"))) {
		return nil, errors.New("zizzy 缺少 BinData 或 state/cfg，无法启动")
	}
	var cmds []command
	for _, exe := range l.Services {
		path := l.binary(exe)
		if !isFile(path) {
			return nil, fmt.Errorf("找不到已构建的 %s", exe)
		}
		cmd := command{strings.TrimSuffix(exe, ".exe"), path, l.ServerPath, nil}
		cmds = append(cmds, cmd)
	}
	return cmds, nil
}

func (l Layout) endpoints() []Endpoint { return l.Endpoints }
func (l Layout) timeout() time.Duration {
	if l.Key == Genshin {
		// Loading tens of thousands of small resource files is slow on a
		// cold disk. The desktop can cancel this wait via the host's stop file.
		return 8 * time.Minute
	}
	return 90 * time.Second
}

// Leave proxy settings intact for internet traffic. Only add local exclusions
// in this child environment. Windows system proxy, TUN and DNS stay untouched.
func localEnv(env []string) []string {
	out := make([]string, 0, len(env)+1)
	values := []string{"localhost", "127.0.0.1", "::1"}
	for _, entry := range env {
		k, v, _ := strings.Cut(entry, "=")
		if strings.EqualFold(k, "NO_PROXY") {
			if v != "" {
				values = append(values, v)
			}
			continue
		}
		out = append(out, entry)
	}
	return append(out, "NO_PROXY="+strings.Join(values, ","))
}
