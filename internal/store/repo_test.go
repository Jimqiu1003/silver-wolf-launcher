package store

import (
	"errors"
	"testing"
)

func newRepo(t *testing.T) *Repository {
	t.Helper()
	db := openAndMigrate(t)
	return NewRepository(db)
}

func seedGame(t *testing.T, r *Repository, id string) {
	t.Helper()
	if err := r.UpsertGame(Game{ID: id, Name: id, AdapterID: id}); err != nil {
		t.Fatalf("登记游戏失败: %v", err)
	}
}

func TestGamesUpsertAndList(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")

	// 重复登记应更新而不是插入新行
	if err := r.UpsertGame(Game{ID: "hsr", Name: "崩坏：星穹铁道", AdapterID: "hsr"}); err != nil {
		t.Fatal(err)
	}
	games, err := r.ListGames()
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1 {
		t.Fatalf("应只有 1 个游戏，实际 %d", len(games))
	}
	if games[0].Name != "崩坏：星穹铁道" {
		t.Fatalf("名称未更新: %+v", games[0])
	}
}

func TestGameRequiresIDs(t *testing.T) {
	r := newRepo(t)
	if err := r.UpsertGame(Game{ID: "", AdapterID: "x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("空 ID 应返回 ErrInvalid，实际 %v", err)
	}
	if _, err := r.GetGame("ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("不存在的游戏应返回 ErrNotFound，实际 %v", err)
	}
}

// 同一目录重复登记安装不产生重复行（每次启动都会探测）。
func TestInstallationUpsertIsIdempotent(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")

	in := Installation{
		GameID: "hsr", Root: `D:\Game\Star Rail Game`,
		Executable: `D:\Game\Star Rail Game\StarRail.exe`, Version: "4.6.0", IsValid: true,
	}
	for i := 0; i < 3; i++ {
		if err := r.UpsertInstallation(in); err != nil {
			t.Fatal(err)
		}
	}
	list, err := r.ListInstallations("hsr")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("重复登记应只有 1 条，实际 %d", len(list))
	}

	// 版本变化应更新同一行
	in.Version = "4.7.0"
	if err := r.UpsertInstallation(in); err != nil {
		t.Fatal(err)
	}
	list, _ = r.ListInstallations("hsr")
	if len(list) != 1 || list[0].Version != "4.7.0" {
		t.Fatalf("版本未更新: %+v", list)
	}
	if !list[0].IsValid {
		t.Fatal("有效性丢失")
	}
}

// 安装的 game_id 必须是已登记的游戏（外键）。
func TestInstallationRequiresExistingGame(t *testing.T) {
	r := newRepo(t)
	err := r.UpsertInstallation(Installation{GameID: "ghost", Root: `D:\x`})
	if err == nil {
		t.Fatal("未登记的游戏不应能写入安装")
	}
}

func TestProfileLifecycle(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")

	if err := r.CreateProfile(Profile{GameID: "hsr", Name: "默认"}); err != nil {
		t.Fatal(err)
	}
	if err := r.CreateProfile(Profile{GameID: "hsr", Name: "实验"}); err != nil {
		t.Fatal(err)
	}

	list, err := r.ListProfiles("hsr")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("应有 2 个 Profile，实际 %d", len(list))
	}
	for _, p := range list {
		if p.IsActive {
			t.Fatalf("新建的 Profile 不应自动激活: %+v", p)
		}
	}
}

// 切换激活必须原子：切换后恰好一个激活，旧的不再激活。
func TestActivateProfileIsExclusive(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")
	_ = r.CreateProfile(Profile{GameID: "hsr", Name: "A"})
	_ = r.CreateProfile(Profile{GameID: "hsr", Name: "B"})

	list, _ := r.ListProfiles("hsr")
	idA, idB := list[0].ID, list[1].ID

	if err := r.ActivateProfile("hsr", idA); err != nil {
		t.Fatal(err)
	}
	if err := r.ActivateProfile("hsr", idB); err != nil {
		t.Fatal(err)
	}

	list, _ = r.ListProfiles("hsr")
	active := 0
	for _, p := range list {
		if p.IsActive {
			active++
			if p.ID != idB {
				t.Fatalf("激活的是 %s，期望 %s", p.ID, idB)
			}
		}
	}
	if active != 1 {
		t.Fatalf("应恰好 1 个激活，实际 %d", active)
	}

	got, err := r.ActiveProfile("hsr")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != idB {
		t.Fatalf("ActiveProfile 返回 %s", got.ID)
	}
}

// 不能激活别的游戏的 Profile。
func TestActivateProfileWrongGame(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")
	seedGame(t, r, "other")
	_ = r.CreateProfile(Profile{GameID: "other", Name: "X"})

	list, _ := r.ListProfiles("other")
	err := r.ActivateProfile("hsr", list[0].ID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("跨游戏激活应返回 ErrNotFound，实际 %v", err)
	}
}

func TestActiveProfileMissing(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")
	if _, err := r.ActiveProfile("hsr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("无激活 Profile 应返回 ErrNotFound，实际 %v", err)
	}
}

// 删除游戏时 Profile 一并消失（级联）。
func TestDeleteGameCascadesProfiles(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")
	_ = r.CreateProfile(Profile{GameID: "hsr", Name: "A"})

	if _, err := r.DB().Exec(`DELETE FROM games WHERE id='hsr'`); err != nil {
		t.Fatal(err)
	}
	list, _ := r.ListProfiles("hsr")
	if len(list) != 0 {
		t.Fatalf("级联删除失败，仍有 %d 个 Profile", len(list))
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	r := newRepo(t)

	if _, ok, err := r.GetSetting("missing"); err != nil || ok {
		t.Fatalf("不存在的键应 ok=false, err=nil；实际 ok=%v err=%v", ok, err)
	}
	if err := r.SetSetting("update.channel", "release"); err != nil {
		t.Fatal(err)
	}
	v, ok, err := r.GetSetting("update.channel")
	if err != nil || !ok || v != "release" {
		t.Fatalf("读回失败: v=%q ok=%v err=%v", v, ok, err)
	}
	// 覆盖
	if err := r.SetSetting("update.channel", "tag"); err != nil {
		t.Fatal(err)
	}
	all, err := r.AllSettings()
	if err != nil {
		t.Fatal(err)
	}
	if all["update.channel"] != "tag" {
		t.Fatalf("覆盖失败: %v", all)
	}
}

// 全局组件与游戏组件互不干扰，且能各自 upsert。
func TestComponentsScopedByGame(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")

	if err := r.UpsertComponent(Component{Key: "launcher", Name: "自身", Kind: "self"}); err != nil {
		t.Fatal(err)
	}
	if err := r.UpsertComponent(Component{GameID: "hsr", Key: "srmi", Name: "SRMI", Kind: "external"}); err != nil {
		t.Fatal(err)
	}

	global, err := r.ListComponents("")
	if err != nil {
		t.Fatal(err)
	}
	if len(global) != 1 || global[0].Key != "launcher" {
		t.Fatalf("全局组件不符: %+v", global)
	}

	scoped, err := r.ListComponents("hsr")
	if err != nil {
		t.Fatal(err)
	}
	if len(scoped) != 1 || scoped[0].Key != "srmi" {
		t.Fatalf("游戏组件不符: %+v", scoped)
	}

	// upsert 不重复
	if err := r.UpsertComponent(Component{GameID: "hsr", Key: "srmi", Name: "SRMI 2", Kind: "external"}); err != nil {
		t.Fatal(err)
	}
	scoped, _ = r.ListComponents("hsr")
	if len(scoped) != 1 || scoped[0].Name != "SRMI 2" {
		t.Fatalf("upsert 失败: %+v", scoped)
	}
}

// 包版本三态：latest / skipped / deployed。
func TestPackageThreeStates(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")

	if _, ok, _ := r.GetPackage("hsr", "srmi"); ok {
		t.Fatal("未写入时应 ok=false")
	}

	p := PackageVersion{GameID: "hsr", Key: "srmi", Latest: "2.4.4", Deployed: "2.4.3"}
	if err := r.SetPackageVersions(p); err != nil {
		t.Fatal(err)
	}
	got, ok, err := r.GetPackage("hsr", "srmi")
	if err != nil || !ok {
		t.Fatalf("读取失败: ok=%v err=%v", ok, err)
	}
	if got.Latest != "2.4.4" || got.Deployed != "2.4.3" || got.Skipped != "" {
		t.Fatalf("三态不符: %+v", got)
	}

	// 标记跳过
	p.Skipped = "2.4.4"
	if err := r.SetPackageVersions(p); err != nil {
		t.Fatal(err)
	}
	got, _, _ = r.GetPackage("hsr", "srmi")
	if got.Skipped != "2.4.4" {
		t.Fatalf("跳过版本未写入: %+v", got)
	}

	// 清除跳过（空字符串应写成 NULL）
	p.Skipped = ""
	if err := r.SetPackageVersions(p); err != nil {
		t.Fatal(err)
	}
	got, _, _ = r.GetPackage("hsr", "srmi")
	if got.Skipped != "" {
		t.Fatalf("跳过版本未清除: %+v", got)
	}
}

// 重复 Profile 名称应被唯一约束拒绝，并映射成 ErrDuplicate。
func TestDuplicateProfileName(t *testing.T) {
	r := newRepo(t)
	seedGame(t, r, "hsr")
	_ = r.CreateProfile(Profile{GameID: "hsr", Name: "同名"})
	err := r.CreateProfile(Profile{GameID: "hsr", Name: "同名"})
	if !errors.Is(err, ErrDuplicate) {
		t.Fatalf("重名应返回 ErrDuplicate，实际 %v", err)
	}
}
