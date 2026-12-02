// Package packages 实现包版本的"三态"判定（U3-6 / 矩阵 M-05）。
//
// 三态来自 XXMI 的 Packages 段：latest_version / skipped_version / deployed_version。
// 第三个状态「跳过」是本项目此前完全没有的概念：
// 用户可以说"这个版本我暂时不装"，之后不再反复提示。
//
// 决策依据：docs/V1.0-FEATURE-PARITY.md（M-05）
package packages

import (
	"fmt"
	"strings"

	"silver-wolf-launcher/internal/update"
)

// Verdict 是对某个包当前状态的结论。
type Verdict string

const (
	// Current 已是最新。
	Current Verdict = "current"
	// UpdateAvailable 有新版本且用户没有跳过它。
	UpdateAvailable Verdict = "update-available"
	// Skipped 有新版本，但用户明确跳过了那个版本。
	Skipped Verdict = "skipped"
	// NotInstalled 本地没有已部署版本。
	NotInstalled Verdict = "not-installed"
	// Unknown 版本信息不全，无法判断。
	//
	// **这是与 bool 的关键区别**：信息不足时给出"不知道"，
	// 而不是默认"已是最新"或"有更新"。
	Unknown Verdict = "unknown"
)

// State 是一个包的三个版本值。
type State struct {
	Latest   string
	Deployed string
	Skipped  string
}

// Evaluate 判定状态并给出可展示的说明。
//
// 判定顺序（顺序本身是规格的一部分）：
//  1. 缺 latest 或 deployed → Unknown（信息不足，不做猜测）
//  2. deployed == latest → Current
//  3. latest > deployed 且 skipped == latest → Skipped
//  4. latest > deployed → UpdateAvailable
//  5. deployed > latest（本地比"最新"还新）→ Unknown 并说明
func Evaluate(s State) (Verdict, string) {
	latest := strings.TrimSpace(s.Latest)
	deployed := strings.TrimSpace(s.Deployed)
	skipped := strings.TrimSpace(s.Skipped)

	if latest == "" && deployed == "" {
		return Unknown, "尚未获取版本信息"
	}
	if latest == "" {
		return Unknown, fmt.Sprintf("已安装 %s，但未获取到上游最新版本", deployed)
	}
	if deployed == "" {
		return NotInstalled, fmt.Sprintf("未安装，上游最新为 %s", latest)
	}

	switch c := update.Compare(latest, deployed); {
	case c == 0:
		return Current, fmt.Sprintf("已是最新（%s）", deployed)
	case c > 0:
		if skipped != "" && update.Compare(skipped, latest) == 0 {
			return Skipped, fmt.Sprintf("上游 %s 已发布，但你已跳过该版本（当前 %s）", latest, deployed)
		}
		return UpdateAvailable, fmt.Sprintf("可更新：%s → %s", deployed, latest)
	default:
		// 本地版本比上游"最新"还新：通常是预发布或手动安装，
		// 不当作可更新，也不当作已是最新。
		return Unknown, fmt.Sprintf("本地版本 %s 高于上游最新 %s（可能是预发布或手动安装）", deployed, latest)
	}
}

// ShouldPrompt 表示界面是否需要提示用户。
//
// 只有 UpdateAvailable 需要主动提示：Skipped 是用户的明确意愿，
// Unknown 需要的是信息补全而不是提示更新。
func ShouldPrompt(v Verdict) bool { return v == UpdateAvailable }

// ClearSkip 在用户取消跳过时返回空的 Skipped 值。
//
// 单独成函数是为了让"清除跳过"这个动作在调用处可读，
// 而不是散落一个魔法空字符串。
func ClearSkip() string { return "" }
