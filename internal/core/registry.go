package core

import (
	"fmt"
	"sort"
)

// Registry 是游戏适配器的静态注册表。
//
// 「静态」是刻意的（ADR-010）：没有动态加载、没有插件目录扫描、没有运行时下载适配器。
// 新增游戏 = 在 registry.go 的默认列表里加一行 + 写一个 adapter 包。
//
// 代价是新增游戏要改一处代码；收益是加载顺序、签名、版本兼容、崩溃隔离四个问题
// 都不存在。以当前规模，这笔交换是划算的。
type Registry struct {
	byID  map[string]GameAdapter
	order []string // 保持注册顺序，供界面稳定展示
}

// NewRegistry 用给定的适配器构造注册表。
//
// 重复 ID 直接报错而不是后者覆盖前者：ID 会写进数据库并作为外键，
// 静默覆盖会让已有数据指向另一个实现。
func NewRegistry(adapters ...GameAdapter) (*Registry, error) {
	r := &Registry{byID: make(map[string]GameAdapter, len(adapters))}
	for _, a := range adapters {
		if a == nil {
			return nil, fmt.Errorf("注册适配器失败: 传入 nil")
		}
		id := a.ID()
		if id == "" {
			return nil, fmt.Errorf("注册适配器失败: ID 为空（%s）", a.Name())
		}
		if _, dup := r.byID[id]; dup {
			return nil, fmt.Errorf("注册适配器失败: 游戏 ID 重复 %q", id)
		}
		r.byID[id] = a
		r.order = append(r.order, id)
	}
	return r, nil
}

// Get 按游戏 ID 取适配器。
func (r *Registry) Get(id string) (GameAdapter, error) {
	if a, ok := r.byID[id]; ok {
		return a, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrUnknownGame, id)
}

// All 按注册顺序返回全部适配器。
func (r *Registry) All() []GameAdapter {
	out := make([]GameAdapter, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.byID[id])
	}
	return out
}

// IDs 返回全部游戏 ID（注册顺序）。
func (r *Registry) IDs() []string {
	out := make([]string, len(r.order))
	copy(out, r.order)
	return out
}

// Len 返回注册数量。
func (r *Registry) Len() int { return len(r.order) }

// Supports 判断某个游戏是否声明了某能力。
//
// 游戏不存在时返回 false 而不是报错：调用方用它决定"是否显示入口"，
// 未知游戏本来就不该显示入口。
func (r *Registry) Supports(id string, cap Capability) bool {
	a, ok := r.byID[id]
	if !ok {
		return false
	}
	return HasCapability(a, cap)
}

// RequireCapability 在执行操作前做硬校验。
//
// 与 Supports 的分工：Supports 只用于界面展示；执行路径必须走这个，
// 拿到的是带能力名的、可展示的错误。
func (r *Registry) RequireCapability(id string, cap Capability) error {
	a, err := r.Get(id)
	if err != nil {
		return err
	}
	return Requires(a, cap)
}

// SortedIDs 返回按字母序排列的 ID，供需要稳定排序的场合使用。
func (r *Registry) SortedIDs() []string {
	out := append([]string(nil), r.order...)
	sort.Strings(out)
	return out
}
