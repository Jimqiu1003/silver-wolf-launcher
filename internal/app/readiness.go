package app

import "silver-wolf-launcher/internal/uiview"

// 应用级功能的就绪度入口（0.9.5 ADR 决策四）。
//
// 界面启动时要先知道"哪些功能真的能用"，才能决定导航里放什么。
// 因此这里**不发网络请求、不打开数据库**：它必须是最便宜的一次调用，
// 数据库不可用时（见 downloads.go 的延迟初始化）这条路照样要能返回。
func (l *Launcher) Features() uiview.FeaturesView {
	return uiview.BuildFeatures(uiview.DefaultFeatureStatuses())
}
