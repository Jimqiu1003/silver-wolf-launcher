package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/store"
	"silver-wolf-launcher/internal/uiview"
)

// useTempStore 把 app 层指向一个临时数据库，并在用例结束后关闭连接。
//
// 必须关闭：Windows 上仍被 SQLite 打开的库文件无法删除，
// t.TempDir 的清理会因此报错（表现出来的是一条与本用例无关的失败）。
func useTempStore(t *testing.T) *store.Repository {
	t.Helper()

	t.Setenv("APPDATA", t.TempDir())
	if err := (config.Config{HTTPPort: 21000, GamePort: 23301}).Save(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "launcher.db")

	prevOpen := openLauncherStore
	openLauncherStore = func() (*store.Repository, error) { return store.OpenAt(path) }

	storeMu.Lock()
	sharedStore = nil
	storeMu.Unlock()

	t.Cleanup(func() {
		storeMu.Lock()
		if sharedStore != nil {
			_ = sharedStore.Close()
			sharedStore = nil
		}
		storeMu.Unlock()
		openLauncherStore = prevOpen
	})

	r, err := launcherStore()
	if err != nil {
		t.Fatalf("构造临时数据库失败: %v", err)
	}
	return r
}

// 全新数据库：列表可用、零条、激活项 Unavailable。
func TestProfilesEmptyDatabase(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	v := l.Profiles()

	if !v.IsUsable() {
		t.Fatalf("空库也应可用: %s", v.Message)
	}
	if len(v.Value.Profiles) != 0 {
		t.Fatalf("不应有 Profile: %+v", v.Value.Profiles)
	}
	if v.Value.Active.State != uiview.Unavailable {
		t.Fatalf("激活项应为 Unavailable，实际 %s", v.Value.Active.State)
	}
}

// 创建后回读：ID 非空、名称一致、默认未激活。
func TestCreateProfileReturnsID(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	id, err := l.CreateProfile("  日常  ")
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if id == "" {
		t.Fatal("应返回 Profile ID（界面要用它激活）")
	}

	v := l.Profiles()
	if !v.IsUsable() {
		t.Fatalf("列表应可用: %s", v.Message)
	}
	if len(v.Value.Profiles) != 1 {
		t.Fatalf("应有 1 条，实际 %+v", v.Value.Profiles)
	}
	got := v.Value.Profiles[0]
	if got.ID != id {
		t.Fatalf("回读 ID 不符: %q vs %q", got.ID, id)
	}
	if got.Name != "日常" {
		t.Fatalf("名称应去掉首尾空白，实际 %q", got.Name)
	}
	if got.IsActive {
		t.Fatal("新建的 Profile 不应自动激活")
	}
}

func TestCreateProfileRejectsBlankName(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	if _, err := l.CreateProfile("   "); err == nil {
		t.Fatal("空名称应被拒绝")
	}
}

// 同名重复：数据库唯一约束要变成一句能看懂的话，不是裸 SQLite 报错。
func TestCreateProfileDuplicateName(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	if _, err := l.CreateProfile("日常"); err != nil {
		t.Fatal(err)
	}
	_, err := l.CreateProfile("日常")
	if err == nil {
		t.Fatal("同名应被拒绝")
	}
	if !strings.Contains(err.Error(), "同名") {
		t.Fatalf("错误应说明同名: %v", err)
	}
}

// 激活后列表的 Active 必须指向它。
func TestActivateProfile(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	idA, err := l.CreateProfile("A")
	if err != nil {
		t.Fatal(err)
	}
	idB, err := l.CreateProfile("B")
	if err != nil {
		t.Fatal(err)
	}

	msg, err := l.ActivateProfile(idB)
	if err != nil {
		t.Fatalf("激活失败: %v", err)
	}
	if !strings.Contains(msg, "B") {
		t.Fatalf("消息应指明激活了哪个: %q", msg)
	}

	v := l.Profiles()
	if !v.Value.Active.IsUsable() {
		t.Fatalf("应有激活项: %s", v.Value.Active.Message)
	}
	if v.Value.Active.Value.ID != idB {
		t.Fatalf("激活项不符: %+v", v.Value.Active.Value)
	}

	// 切换后只应有一个激活项（数据库部分唯一索引保证，这里从视图侧确认）
	activeCount := 0
	for _, p := range v.Value.Profiles {
		if p.IsActive {
			activeCount++
		}
	}
	if activeCount != 1 {
		t.Fatalf("应恰好 1 个激活项，实际 %d: %+v", activeCount, v.Value.Profiles)
	}

	// 再切回 A
	if _, err := l.ActivateProfile(idA); err != nil {
		t.Fatalf("切回失败: %v", err)
	}
	if got := l.Profiles().Value.Active.Value.ID; got != idA {
		t.Fatalf("切回后激活项不符: %s", got)
	}
}

func TestActivateUnknownProfile(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	_, err := l.ActivateProfile("hsr:profile:不存在")
	if err == nil {
		t.Fatal("不存在的 Profile 应报错")
	}
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("应可判定为 ErrNotFound，实际 %v", err)
	}
}

func TestProfileIDRequired(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	if _, err := l.ActivateProfile("  "); err == nil {
		t.Fatal("空 ID 应被拒绝")
	}
	if _, err := l.DeleteProfile(""); err == nil {
		t.Fatal("空 ID 应被拒绝")
	}
}

// 产品规则：激活中的 Profile 拒绝删除，并且要说明原因。
func TestDeleteActiveProfileRefused(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	id, err := l.CreateProfile("正在用")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.ActivateProfile(id); err != nil {
		t.Fatal(err)
	}

	msg, err := l.DeleteProfile(id)
	if err == nil {
		t.Fatal("激活中的 Profile 应拒绝删除")
	}
	if !errors.Is(err, ErrProfileActive) {
		t.Fatalf("应可判定为 ErrProfileActive，实际 %v", err)
	}
	if !strings.Contains(err.Error(), "正在用") {
		t.Fatalf("错误应指出是哪一条: %v", err)
	}
	if msg != "" {
		t.Fatalf("失败时不应返回成功消息: %q", msg)
	}

	// 记录必须还在
	if len(l.Profiles().Value.Profiles) != 1 {
		t.Fatal("拒绝删除后记录应仍然存在")
	}
}

// 未激活的 Profile 可以删除；删除后激活项不受影响。
func TestDeleteInactiveProfile(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	idKeep, err := l.CreateProfile("保留")
	if err != nil {
		t.Fatal(err)
	}
	idDrop, err := l.CreateProfile("删掉")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.ActivateProfile(idKeep); err != nil {
		t.Fatal(err)
	}

	msg, err := l.DeleteProfile(idDrop)
	if err != nil {
		t.Fatalf("删除未激活的 Profile 应成功: %v", err)
	}
	if !strings.Contains(msg, "删掉") {
		t.Fatalf("消息应指明删了哪个: %q", msg)
	}

	v := l.Profiles()
	if len(v.Value.Profiles) != 1 || v.Value.Profiles[0].ID != idKeep {
		t.Fatalf("剩余记录不符: %+v", v.Value.Profiles)
	}
	if v.Value.Active.Value.ID != idKeep {
		t.Fatalf("激活项应不变: %+v", v.Value.Active.Value)
	}
}

func TestDeleteUnknownProfile(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	if _, err := l.DeleteProfile("hsr:profile:不存在"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("应可判定为 ErrNotFound，实际 %v", err)
	}
}

// 数据要落盘：同一个临时库重新打开后记录仍在（证明不是内存态）。
func TestProfilesPersistAcrossReopen(t *testing.T) {
	useTempStore(t)

	l := &Launcher{}
	id, err := l.CreateProfile("持久")
	if err != nil {
		t.Fatal(err)
	}

	storeMu.Lock()
	_ = sharedStore.Close()
	sharedStore = nil
	storeMu.Unlock()

	// 用同一个文件重新打开一次（openLauncherStore 仍指向该临时路径）
	if _, err := launcherStore(); err != nil {
		t.Fatalf("重新打开失败: %v", err)
	}

	v := l.Profiles()
	if len(v.Value.Profiles) != 1 || v.Value.Profiles[0].ID != id {
		t.Fatalf("重开后记录丢失: %+v", v.Value.Profiles)
	}
}
