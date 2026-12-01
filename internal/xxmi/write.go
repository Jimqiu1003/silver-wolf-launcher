package xxmi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 受控写入：修改 XXMI 配置文件里的 importer_folder（ADR-012 §决策 6）。
//
// **本函数当前没有任何调用方**，也不应被界面直接接上。
// 之所以现在实现，是因为规则 6 定义了"若将来允许修改"的完整约束：
//   - 必须写 XXMI 的配置，而不是在别处另存一份
//   - 必须验证写入结果真的能解析出预期目录
//   - 验证失败必须还原原文件
//   - 只有验证通过之后，调用方才允许更新缓存
//
// 把它写成可测函数而不是文档承诺，是为了让这条约束将来不会因为"赶时间"而走样。

// SetImporterFolder 受控地把某个 importer 的 importer_folder 改到新值。
//
// 保证：
//  1. 原文先备份，失败必还原
//  2. 写入用唯一临时名 + 原子替换
//  3. 写完后重新解析，必须解析到 newFolder 指向的目录
//  4. 任何一步失败都还原原文件并返回错误
//
// 参数 folder 可以是相对（相对于配置文件目录）或绝对路径。
func SetImporterFolder(configPath, importerKey, folder string) error {
	if strings.TrimSpace(importerKey) == "" {
		return fmt.Errorf("%w: importer 名为空", ErrImporterMissing)
	}
	if strings.TrimSpace(folder) == "" {
		return fmt.Errorf("%w: 目标路径为空", ErrPathInvalid)
	}

	abs, err := filepath.Abs(configPath)
	if err != nil {
		return fmt.Errorf("%w: 配置路径无效: %v", ErrConfigCorrupt, err)
	}

	original, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("%w: 读取失败: %v", ErrConfigCorrupt, err)
	}

	// 用一个宽松的 map 承载，未知字段原样保留——
	// 用强类型结构体重新序列化会把 XXMI 的其他设置全部丢掉。
	var doc map[string]any
	if err := json.Unmarshal(original, &doc); err != nil {
		return fmt.Errorf("%w: %v", ErrConfigCorrupt, err)
	}

	importers, ok := doc["Importers"].(map[string]any)
	if !ok {
		return fmt.Errorf("%w: 配置缺少 Importers 段", ErrConfigCorrupt)
	}

	// 大小写不敏感地定位实际键名，保持原始键不变
	actualKey := ""
	for k := range importers {
		if strings.EqualFold(k, importerKey) {
			actualKey = k
			break
		}
	}
	if actualKey == "" {
		return fmt.Errorf("%w: %s", ErrImporterMissing, importerKey)
	}

	entry, ok := importers[actualKey].(map[string]any)
	if !ok {
		return fmt.Errorf("%w: %s 段格式异常", ErrConfigCorrupt, actualKey)
	}
	imp, ok := entry["Importer"].(map[string]any)
	if !ok {
		return fmt.Errorf("%w: %s 缺少 Importer 段", ErrConfigCorrupt, actualKey)
	}

	// 统一用正斜杠，和 XXMI 自己的写法一致（"SRMI/"）
	imp["importer_folder"] = filepath.ToSlash(folder)
	entry["Importer"] = imp
	importers[actualKey] = entry
	doc["Importers"] = importers

	updated, err := json.MarshalIndent(doc, "", "    ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}

	// 备份
	backupPath := abs + ".silverwolf.bak"
	if err := os.WriteFile(backupPath, original, 0o600); err != nil {
		return fmt.Errorf("备份原配置失败，已中止: %w", err)
	}

	restore := func() {
		_ = os.WriteFile(abs, original, 0o600)
	}

	// 原子写入
	tmp := fmt.Sprintf("%s.%d.tmp", abs, os.Getpid())
	if err := os.WriteFile(tmp, updated, 0o600); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("写入临时配置失败: %w", err)
	}
	if err := os.Rename(tmp, abs); err != nil {
		os.Remove(tmp)
		restore()
		return fmt.Errorf("替换配置失败，已还原: %w", err)
	}

	// 验证：重新解析并确认指向目标目录
	res, verr := Resolve(abs, importerKey)
	if verr != nil {
		restore()
		return fmt.Errorf("写入后验证失败，已还原原配置: %w", verr)
	}

	want := filepath.FromSlash(folder)
	if !filepath.IsAbs(want) {
		want = filepath.Join(filepath.Dir(abs), want)
	}
	want = filepath.Clean(want)
	if !strings.EqualFold(res.ImporterRoot, want) {
		restore()
		return fmt.Errorf("写入后解析结果不符（期望 %s，实际 %s），已还原", want, res.ImporterRoot)
	}

	return nil
}
