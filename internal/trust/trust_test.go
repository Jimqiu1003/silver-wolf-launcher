package trust

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func tmpStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func makeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// 首次运行：清单不存在 → 没有任何信任，但不是错误。
func TestLoadMissingFileIsNotError(t *testing.T) {
	s, _ := tmpStore(t)
	if s.Exists() {
		t.Fatal("新建目录不应已有清单")
	}
	recs, err := s.Load()
	if err != nil {
		t.Fatalf("文件不存在不应报错: %v", err)
	}
	if len(recs) != 0 {
		t.Fatalf("应无记录: %+v", recs)
	}
}

// 授权 → 校验通过 → 重启（新 Store 实例）后仍有效。
func TestAuthorizeThenVerify(t *testing.T) {
	s, dir := tmpStore(t)
	exe := makeFile(t, filepath.Join(dir, "game", "StarRail.exe"), "MZ fake")

	if err := s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable, Path: exe}); err != nil {
		t.Fatalf("授权失败: %v", err)
	}
	if !s.Exists() {
		t.Fatal("授权后清单文件应存在")
	}

	if err := s.Verify("hsr", RoleGameExecutable, exe); err != nil {
		t.Fatalf("已授权路径应通过: %v", err)
	}

	// 新实例模拟重启
	s2, _ := Open(dir)
	if err := s2.Verify("hsr", RoleGameExecutable, exe); err != nil {
		t.Fatalf("重启后应仍有效: %v", err)
	}
}

// 未授权的角色必须拒绝——每种角色独立校验。
func TestVerifyDifferentRoleFails(t *testing.T) {
	s, dir := tmpStore(t)
	exe := makeFile(t, filepath.Join(dir, "StarRail.exe"), "MZ")

	_ = s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable, Path: exe})

	if err := s.Verify("hsr", RoleModHook, exe); err == nil {
		t.Fatal("不同角色必须独立校验，未授权角色应拒绝")
	}
}

// 换了路径 → 拒绝并要求重新授权（不会因为同名文件而放行）。
func TestVerifyPathChangedFails(t *testing.T) {
	s, dir := tmpStore(t)
	a := makeFile(t, filepath.Join(dir, "a", "hook.dll"), "dll-a")
	b := makeFile(t, filepath.Join(dir, "b", "hook.dll"), "dll-b")

	_ = s.Authorize(Record{GameID: "hsr", Role: RoleNetworkHook, Path: a, HashBound: true})

	if err := s.Verify("hsr", RoleNetworkHook, b); err == nil {
		t.Fatal("路径改变后应拒绝")
	}
	if !strings.Contains(err0(s.Verify("hsr", RoleNetworkHook, b)), "路径已改变") &&
		!strings.Contains(err0(s.Verify("hsr", RoleNetworkHook, b)), "没有授权") {
		t.Log("错误信息应当可读")
	}
}

// 绑哈希的路径：内容变了就不可信。
func TestVerifyHashMismatchFails(t *testing.T) {
	s, dir := tmpStore(t)
	dll := makeFile(t, filepath.Join(dir, "hook.dll"), "original")

	_ = s.Authorize(Record{GameID: "hsr", Role: RoleNetworkHook, Path: dll, HashBound: true})
	if err := s.Verify("hsr", RoleNetworkHook, dll); err != nil {
		t.Fatalf("未改动时应通过: %v", err)
	}

	// 替换内容但保持路径
	if err := os.WriteFile(dll, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify("hsr", RoleNetworkHook, dll); err == nil {
		t.Fatal("内容被替换后应拒绝")
	}
}

// 不绑哈希的路径（游戏主程序）：内容变化不应直接拒绝，否则游戏更新就把用户锁在门外。
func TestVerifyUnboundHashToleratesContentChange(t *testing.T) {
	s, dir := tmpStore(t)
	exe := makeFile(t, filepath.Join(dir, "StarRail.exe"), "v1")

	_ = s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable, Path: exe, HashBound: false})

	// 模拟客户端更新
	if err := os.WriteFile(exe, []byte("v2 with new content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify("hsr", RoleGameExecutable, exe); err != nil {
		t.Fatalf("游戏更新不应导致路径失信任: %v", err)
	}
}

// 清单被篡改 → ErrCorrupt，且**不得自动重建**。
func TestTamperedStoreIsCorruptAndNotRecreated(t *testing.T) {
	s, dir := tmpStore(t)
	exe := makeFile(t, filepath.Join(dir, "StarRail.exe"), "MZ")
	_ = s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable, Path: exe})

	// 篡改密文
	data, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 0xFF
	if err := os.WriteFile(s.Path(), data, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Load(); err == nil {
		t.Fatal("被篡改的清单应返回错误")
	}

	// 校验必须失败（fail-closed）
	if err := s.Verify("hsr", RoleGameExecutable, exe); err == nil {
		t.Fatal("清单损坏时校验必须失败")
	}

	// 写入必须被拒绝，而不是顺手覆盖掉损坏的清单
	err = s.Authorize(Record{GameID: "hsr", Role: RoleModHook, Path: exe})
	if err == nil {
		t.Fatal("清单损坏时应拒绝对其写入")
	}

	// 文件仍是被篡改的内容（没有被静默重建）
	after, _ := os.ReadFile(s.Path())
	if len(after) != len(data) {
		t.Fatal("损坏的清单不应被自动重建")
	}
}

// 删除清单 → 所有路径回到未授权，不重建。
func TestDeletedStoreMeansNoTrust(t *testing.T) {
	s, dir := tmpStore(t)
	exe := makeFile(t, filepath.Join(dir, "StarRail.exe"), "MZ")
	_ = s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable, Path: exe})

	if err := os.Remove(s.Path()); err != nil {
		t.Fatal(err)
	}

	if err := s.Verify("hsr", RoleGameExecutable, exe); err == nil {
		t.Fatal("清单删除后应视为未授权")
	}
	if s.Exists() {
		t.Fatal("不应自动重建清单")
	}
}

// 同一 (game, role) 重复授权是替换，不是追加。
func TestAuthorizeReplacesSameRole(t *testing.T) {
	s, dir := tmpStore(t)
	a := makeFile(t, filepath.Join(dir, "a.dll"), "a")
	b := makeFile(t, filepath.Join(dir, "b.dll"), "b")

	_ = s.Authorize(Record{GameID: "hsr", Role: RoleNetworkHook, Path: a})
	_ = s.Authorize(Record{GameID: "hsr", Role: RoleNetworkHook, Path: b})

	recs, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("应只有 1 条记录，实际 %d", len(recs))
	}
	if recs[0].Path != b {
		t.Fatalf("记录应是新路径，实际 %s", recs[0].Path)
	}
}

// 不同游戏各自独立。
func TestPerGameIsolation(t *testing.T) {
	s, dir := tmpStore(t)
	exe := makeFile(t, filepath.Join(dir, "StarRail.exe"), "MZ")

	_ = s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable, Path: exe})

	if err := s.Verify("other-game", RoleGameExecutable, exe); err == nil {
		t.Fatal("不同游戏之间不得互相继承信任")
	}
}

func TestRevoke(t *testing.T) {
	s, dir := tmpStore(t)
	exe := makeFile(t, filepath.Join(dir, "StarRail.exe"), "MZ")
	_ = s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable, Path: exe})

	if err := s.Revoke("hsr", RoleGameExecutable); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify("hsr", RoleGameExecutable, exe); err == nil {
		t.Fatal("撤销后应拒绝")
	}
	// 再撤销一次 → 未找到
	if err := s.Revoke("hsr", RoleGameExecutable); err == nil {
		t.Fatal("重复撤销应报未找到")
	}
}

func TestAuthorizeRejectsBadInput(t *testing.T) {
	s, dir := tmpStore(t)
	exe := makeFile(t, filepath.Join(dir, "x.exe"), "MZ")

	if err := s.Authorize(Record{GameID: "hsr", Role: Role("bogus"), Path: exe}); err == nil {
		t.Error("未知角色应拒绝")
	}
	if err := s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable, Path: "  "}); err == nil {
		t.Error("空路径应拒绝")
	}
	if err := s.Authorize(Record{Role: RoleGameExecutable, Path: exe}); err == nil {
		t.Error("缺 gameId 应拒绝")
	}
	if err := s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable,
		Path: filepath.Join(dir, "nope.exe")}); err == nil {
		t.Error("不存在的文件应拒绝")
	}
}

// 加密文件内容不得是明文 JSON（证明 DPAPI 真的生效了）。
func TestStoreIsEncrypted(t *testing.T) {
	s, dir := tmpStore(t)
	exe := makeFile(t, filepath.Join(dir, "StarRail.exe"), "MZ")
	_ = s.Authorize(Record{GameID: "hsr", Role: RoleGameExecutable, Path: exe})

	raw, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "gameId") || strings.Contains(string(raw), "hsr") {
		t.Fatal("清单里出现了明文，DPAPI 未生效")
	}
}

// 并发授权不应产生损坏文件（原子替换）。
func TestConcurrentAuthorize(t *testing.T) {
	s, dir := tmpStore(t)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		p := makeFile(t, filepath.Join(dir, "f"+string(rune('a'+i))+".dll"), "x")
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			_ = s.Authorize(Record{GameID: "hsr", Role: RoleModHook, Path: path})
		}(p)
	}
	wg.Wait()

	// 不管最后留下哪一条，文件必须仍可解析
	if _, err := s.Load(); err != nil {
		t.Fatalf("并发写入后清单应仍可读: %v", err)
	}
}

func err0(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
