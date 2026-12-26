// Package adapters 是所有游戏适配器的汇总点。
//
// ADR-010 要求"静态注册"：新增游戏 = 在本文件的 Default() 里加一行。
// 不用插件、不扫描目录、不运行时下载。
package adapters

import (
	hsa "silver-wolf-launcher/internal/adapters/hsr"
	"silver-wolf-launcher/internal/adapters/lab"
	"silver-wolf-launcher/internal/core"
)

// Default 返回内置的游戏注册表。
//
// 顺序即界面展示顺序：HSR 是第一个完整适配目标，排在最前。
func Default() (*core.Registry, error) {
	return DefaultWith()
}

// DefaultWith 用额外的适配器扩展默认注册表，供测试与将来的游戏使用。
func DefaultWith(extra ...core.GameAdapter) (*core.Registry, error) {
	all := append([]core.GameAdapter{hsa.New()}, lab.Adapters()...)
	all = append(all, extra...)
	return core.NewRegistry(all...)
}
