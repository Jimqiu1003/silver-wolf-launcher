package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"silver-wolf-launcher/internal/components"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/update"
)

// componentRepo 从登记表里取出每个需要检查的外部组件对应的仓库。
func componentRepos() (map[string]string, []string) {
	byID := map[string]string{}
	var repos []string
	m, err := components.Default()
	if err != nil {
		return byID, nil
	}
	for _, c := range m.Components {
		if c.Check != components.CheckRelease {
			continue
		}
		repo, ok := c.SourceRepo()
		if !ok {
			continue
		}
		byID[c.ID] = repo
		repos = append(repos, repo)
	}
	return byID, repos
}

// CheckComponents 查询外部组件上游的最新发布（只读，不下载）。
//
// 与自更新检查共用同一个 Checker，但结果单独缓存：
// 外部组件查询失败不该影响「本程序有没有新版」这件事。
func (l *Launcher) CheckComponents() ([]ComponentRow, error) {
	_, repos := componentRepos()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	cc := l.updateChecker().RefreshComponents(ctx, repos)

	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	rows := l.resolveComponents(cfg)

	// 记录一次「查过了」。查询本身失败（HTTP 403、限流）仍算这次检查做完了：
	// 界面确实拿到了新结论（哪些取不到），不记反而会让历史与界面不一致。
	detail := fmt.Sprintf("检查 %d 个外部组件的上游发布", len(repos))
	if n := len(cc.Errors); n > 0 {
		detail += fmt.Sprintf("，其中 %d 个查询失败", n)
	}
	l.recordOperation(OpKindComponentsCheck, "", detail)

	return rows, nil
}

// applyComponentLatest 把缓存里的上游版本合并进组件行。
//
// 合并策略因组件而异——这正是「本地版本怎么和上游比」不能一刀切的原因：
//   - semver 组件（SRMI）直接比版本号
//   - 服务端的版本号里带构建哈希，比的是哈希，不是版本号
//   - 来源不明的（CyreneHook）只展示，不判断
func applyComponentLatest(rows []ComponentRow, repoByID map[string]string, cc update.ComponentCache) {
	for i := range rows {
		repo, ok := repoByID[rows[i].ID]
		if !ok {
			continue
		}
		if msg, failed := cc.Errors[repo]; failed {
			rows[i].Status = "unknown"
			rows[i].Message = msg
			continue
		}
		lt, found := cc.ByRepo[repo]
		if !found {
			continue
		}
		rows[i].LatestVersion = lt.Tag
		rows[i].LatestURL = lt.URL

		// 老实说：这两个外部组件的「本地版本」和「上游发布号」根本不是同一个东西，
		// 强行比对只会产生假阳性。所以只呈现信息，不冒充「有更新」的判断。
		switch rows[i].ID {
		case "server":
			// 本地 ProductVersion 形如 1.0.0+d729daba…：前段是服务端软件版本，
			// 后段是构建哈希。上游 release 的 target_commitish 实测是 "main"，
			// 不是哈希，所以没有可比对的锚点。
			rows[i].Status = "unknown"
			rows[i].Message = mergeMessage(rows[i].Message,
				fmt.Sprintf("上游发布 %s；本地版本不含可比对的发布号，未自动判断", lt.Tag))
		case "srmi":
			// 本地读的是 d3d11.dll 的版本（3DMigoto 自己的版本号），
			// 上游是 XXMI 启动器的版本号。两者不同源。
			rows[i].Status = "unknown"
			rows[i].Message = mergeMessage(rows[i].Message,
				fmt.Sprintf("上游 XXMI %s（启动器版本）；本地是 3DMigoto DLL 版本，二者不同源", lt.Tag))
		default:
			local := strings.TrimPrefix(rows[i].LocalVersion, "v")
			if local == "" || lt.Tag == "" {
				rows[i].Status = "unknown"
				rows[i].Message = mergeMessage(rows[i].Message, "无法比对：缺少版本号")
				continue
			}
			if update.Compare(lt.Tag, local) > 0 {
				rows[i].Status = "update"
				rows[i].Message = mergeMessage(rows[i].Message, "上游有更新")
			} else {
				rows[i].Message = mergeMessage(rows[i].Message, "已是最新")
			}
		}
	}
}

func mergeMessage(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + " · " + b
}
