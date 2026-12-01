package uiview

import (
	"silver-wolf-launcher/internal/packages"
)

// PackagesView 是「组件与包」区块的视图。
type PackagesView struct {
	Field[[]PackageView]
}

// PackageView 是一个包的可见状态。
type PackageView struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Verdict 是三态结论的字符串形式（current / update-available / ...）。
	Verdict string `json:"verdict"`
	// Message 是可直接展示的一句话。
	Message string `json:"message"`
	// Prompt 表示界面是否需要主动提示（只有"可更新"为真）。
	Prompt bool `json:"prompt"`

	Latest   string `json:"latest"`
	Deployed string `json:"deployed"`
	Skipped  string `json:"skipped"`
}

// PackageInput 是构造视图的输入。
type PackageInput struct {
	Key   string         `json:"key"`
	Name  string         `json:"name"`
	State packages.State `json:"state"`
}

// BuildPackages 把包状态转成视图。
//
// 判定逻辑全部委托给 packages.Evaluate：视图层不做第二套版本比较，
// 否则界面与后端迟早给出不同结论。
func BuildPackages(inputs []PackageInput) PackagesView {
	if len(inputs) == 0 {
		return PackagesView{Field: NewUnavailable[[]PackageView](
			"没有可展示的组件；请先在「设置」中指定 XXMI 或 SRMI 位置")}
	}

	out := make([]PackageView, 0, len(inputs))
	for _, in := range inputs {
		verdict, msg := packages.Evaluate(in.State)
		out = append(out, PackageView{
			Key:      in.Key,
			Name:     in.Name,
			Verdict:  string(verdict),
			Message:  msg,
			Prompt:   packages.ShouldPrompt(verdict),
			Latest:   in.State.Latest,
			Deployed: in.State.Deployed,
			Skipped:  in.State.Skipped,
		})
	}
	return PackagesView{Field: NewOK(out)}
}
