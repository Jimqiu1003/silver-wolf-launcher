package app

import (
	"errors"
	"fmt"

	hsradapter "silver-wolf-launcher/internal/adapters/hsr"
	"silver-wolf-launcher/internal/mods"
)

// MOD 启停的前端绑定。
//
// 「启用/禁用」的真实语义完全在 internal/mods 里（目录名加/去 DISABLED 前缀，
// 与 d3dx.ini 的 exclude_recursive = DISABLED* 对齐）。本文件只负责
// 找到 MOD 目录、调对应方法、把结果变成一句可展示的话。

// ToggleMod 启用或禁用单个 MOD，返回可展示的中文结果。
//
// MOD 目录复用 l.modsDir()（ADR-012：XXMI 配置是唯一权威路径）。
// 这里不另写一套路径解析——两套解析迟早会指向不同目录，
// 而那种分歧在界面上表现为"开关点了但没反应"。
//
// 错误原样透传：mods 包的 ErrUnsafePath / ErrConflict / ErrNotExist /
// ErrAlreadyDisabled / ErrNotDisabled 都带明确语义，包装成新错误会破坏
// errors.Is 判定，界面也就无法区分"路径非法"和"磁盘故障"。
func (l *Launcher) ToggleMod(relPath string, enabled bool) (string, error) {
	environmentMu.Lock()
	defer environmentMu.Unlock()
	dir, err := l.modsDir()
	if err != nil {
		// 这一层换成可行动的说明：原文是「未配置 SRMI 目录」这类
		// 内部措辞，用户需要知道去哪个页面改什么。
		return "", errors.New(modsDirReason(err))
	}

	s := mods.New(dir)

	var newPath string
	if enabled {
		newPath, err = s.Enable(relPath)
	} else {
		newPath, err = s.Disable(relPath)
	}
	if err != nil {
		return "", err
	}

	name := mods.DisplayName(newPath)
	if enabled {
		l.recordOperation(OpKindModEnable, hsradapter.GameID,
			fmt.Sprintf("启用 MOD「%s」（%s）", name, newPath))
		return fmt.Sprintf("已启用 MOD「%s」（目录 %s）", name, newPath), nil
	}
	l.recordOperation(OpKindModDisable, hsradapter.GameID,
		fmt.Sprintf("禁用 MOD「%s」（%s → %s）", name, relPath, newPath))
	return fmt.Sprintf("已禁用 MOD「%s」（目录已重命名为 %s，3DMigoto 会跳过它）", name, newPath), nil
}
