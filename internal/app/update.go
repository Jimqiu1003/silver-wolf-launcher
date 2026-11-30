package app

import (
	"context"
	"path/filepath"
	"time"

	"silver-wolf-launcher/internal/components"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/update"
	"silver-wolf-launcher/internal/version"
)

// updateChecker 按组件登记表里的 launcher 条目构造检查器。
//
// 上游仓库不写死在代码里：登记表已经声明了「我们是谁、从哪来」，
// 再从别处重复一遍就会出现两处不一致。
func (l *Launcher) updateChecker() *update.Checker {
	repo := ""
	if m, err := components.Default(); err == nil {
		for _, c := range m.Components {
			if c.ID == "launcher" {
				if r, ok := c.SourceRepo(); ok {
					repo = r
				}
				break
			}
		}
	}

	cache := ""
	if dir, err := config.Dir(); err == nil {
		cache = filepath.Join(dir, "update-check.json")
	}
	return &update.Checker{
		Repo:    repo,
		Current: version.Version,
		Cache:   cache,
		TTL:     6 * time.Hour,
	}
}

// updateStatus 只读缓存，不发起网络请求。
//
// 界面每两秒刷新一次快照，这条路必须是无 I/O 的。
func (l *Launcher) updateStatus() update.Status {
	return l.updateChecker().Cached()
}

// CheckUpdate 显式检查一次更新（会发网络请求，最长约 10 秒）。
//
// 只做检测：不下载、不替换。下载与替换是独立的、需要用户确认的动作。
func (l *Launcher) CheckUpdate() (update.Status, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return l.updateChecker().Refresh(ctx), nil
}
