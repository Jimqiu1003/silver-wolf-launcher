package app

import (
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/uiview"
)

// Components 返回组件页的首屏视图。
//
// **不联网**：只读本地配置 + 已安装状态 + 上次「检查组件更新」的缓存。
// 耗时量级是一次配置读取、几次文件 stat、一次证书库诊断与一次进程枚举，
// 实测在几十毫秒以内（见 components_test.go 里的耗时闸门）。
//
// 为什么不复用 CheckComponents：那条路径要走 GitHub 查上游最新发布，
// 带 25 秒超时。把它放在首屏意味着每次进页面都可能卡 25 秒。
// 所以这里明确分工：
//   - Components()      首屏数据源，快，可以随便调；
//   - CheckComponents() 用户点「检查更新」时才调，慢，结果进缓存。
//
// 上游版本不在这里查，但**不丢**：resolveComponents 会把缓存里的上次结果
// 合并进来，所以「查过之后再进页面」仍然能看到 latestVersion。
func (l *Launcher) Components() uiview.ComponentsView {
	cfg, err := config.Load()
	if err != nil {
		return uiview.ComponentsView{Field: uiview.NewError[[]uiview.ComponentView](
			"读取配置失败: " + err.Error())}
	}
	return uiview.BuildComponents(componentInputs(l.resolveComponents(cfg)))
}

// componentInputs 把内部行结构搬成视图输入。
//
// 只搬不判：状态与措辞在 resolveComponents 里已经定好，
// 视图层再算一遍会让「界面与后端给出不同结论」重新变成可能。
func componentInputs(rows []ComponentRow) []uiview.ComponentInput {
	if len(rows) == 0 {
		return nil
	}
	out := make([]uiview.ComponentInput, 0, len(rows))
	for _, r := range rows {
		out = append(out, uiview.ComponentInput{
			ID:            r.ID,
			Name:          r.Name,
			Kind:          r.Kind,
			Source:        r.Source,
			Check:         r.Check,
			LocalVersion:  r.LocalVersion,
			LocalPath:     r.LocalPath,
			Status:        r.Status,
			Message:       r.Message,
			Note:          r.Note,
			LatestVersion: r.LatestVersion,
			LatestURL:     r.LatestURL,
		})
	}
	return out
}
