package mods

import (
	"fmt"
	"strings"
)

// 冲突检测。
//
// 3DMigoto 的 include_recursive 会把 Mods 下**所有** ini 都加载进来。
// 两个 MOD 内容相同或名字撞车时，后果是覆盖顺序不可预测——
// 表现成"某个 MOD 一半生效一半不生效"，这类问题用户在游戏里根本归因不了。
//
// 我们能可靠判定的是**名字层面**的冲突，因此只报这些，
// 不假装能判断贴图/着色器级别的冲突。

// ConflictKind 是冲突类型。
type ConflictKind string

const (
	// ConflictDuplicateName 同一个展示名出现了多次（通常是一个启用、一个禁用）。
	//
	// 例：`Evanescia` 与 `DISABLEDEvanescia` 同时存在——
	// 启用被禁用的那个之后，两个目录会同时被加载。
	ConflictDuplicateName ConflictKind = "duplicate-name"

	// ConflictCaseCollision 名字仅大小写不同。
	//
	// Windows 文件系统不区分大小写，这种组合通常来自复制粘贴或解压，
	// 在网络上共享的 Mods 目录里可能出现，启用/禁用时会互相踩。
	ConflictCaseCollision ConflictKind = "case-collision"

	// ConflictReservedName 名字以禁用前缀开头但去掉后为空（如 `DISABLED`）。
	ConflictReservedName ConflictKind = "reserved-name"
)

// Conflict 是一条冲突记录。
type Conflict struct {
	Kind ConflictKind
	// Names 是涉及的目录名（磁盘上的实际名字）。
	Names []string
	// Reason 是可直接展示给用户的一句话。
	Reason string
}

// DetectConflicts 检查一批 MOD 的名字冲突。
//
// 只做静态名字分析，不读文件内容、不比较哈希——那属于"完整性检查"，
// 交给 U5 的 Integrity Manager，两边职责分开。
func DetectConflicts(list []Mod) []Conflict {
	var out []Conflict

	// 按展示名分组（大小写不敏感：Windows 上 Mod 与 mod 是同一个目录）
	byName := map[string][]Mod{}
	for _, m := range list {
		key := strings.ToLower(m.Name)
		byName[key] = append(byName[key], m)
	}

	for _, group := range byName {
		switch len(group) {
		case 0, 1:
			continue
		}

		names := make([]string, 0, len(group))
		allSameCase := true
		first := group[0].DirName
		for _, m := range group {
			names = append(names, m.DirName)
			if m.DirName != first {
				allSameCase = false
			}
		}

		if allSameCase && strings.EqualFold(names[0], names[len(names)-1]) {
			// 逐字相同只可能来自重复扫描同一目录，不是冲突
			continue
		}

		// 全部目录名的大小写写法完全一致（例如两个都是 "DISABLEDX"）不可能发生在同一目录下；
		// 因此这里只需区分"仅大小写不同"与"启停状态不同"。
		if caseOnlyCollision(names) {
			out = append(out, Conflict{
				Kind:  ConflictCaseCollision,
				Names: names,
				Reason: fmt.Sprintf("这些目录名仅大小写不同：%s。Windows 上会被视为同一个，"+
					"启用/禁用时可能互相覆盖，建议合并或改名。", strings.Join(names, "、")),
			})
			continue
		}

		out = append(out, Conflict{
			Kind:  ConflictDuplicateName,
			Names: names,
			Reason: fmt.Sprintf("同一个 MOD 存在多个副本：%s。全部启用时加载顺序不确定，"+
				"可能互相覆盖；请只保留一个启用的副本。", strings.Join(names, "、")),
		})
	}

	// 保留名：去掉前缀后为空，无法通过界面恢复
	for _, m := range list {
		if m.Name == "" {
			out = append(out, Conflict{
				Kind:   ConflictReservedName,
				Names:  []string{m.DirName},
				Reason: fmt.Sprintf("目录名 %q 去掉禁用前缀后为空，无法在界面中启用。", m.DirName),
			})
		}
	}

	return out
}

// caseOnlyCollision 判断一组名字是否仅大小写不同（去前缀后逐字相同）。
func caseOnlyCollision(names []string) bool {
	if len(names) < 2 {
		return false
	}
	first := names[0]
	for _, n := range names[1:] {
		if !strings.EqualFold(first, n) {
			return false
		}
	}
	return true
}

// ConflictFree 是便利判定，供界面决定是否显示警告条。
func ConflictFree(list []Mod) bool { return len(DetectConflicts(list)) == 0 }
