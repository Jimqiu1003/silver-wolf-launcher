package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	hsradapter "silver-wolf-launcher/internal/adapters/hsr"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/proc"
	"silver-wolf-launcher/internal/session"
	"silver-wolf-launcher/internal/store"
	"silver-wolf-launcher/internal/uiview"
)

// allActivityKinds 是所有应用层写入点用到的 kind。
//
// 新增写入点时必须加进来：它同时被 TestActivityKindsHaveLabels 用来检查
// 界面是否有对应的中文标签，漏一个就红。
var allActivityKinds = []string{
	OpKindSessionStartOfficial,
	OpKindSessionStartPrivate,
	OpKindServerTest, OpKindServerUpdate, OpKindGameClose,
	OpKindServerStop,
	OpKindServerSwitch,
	OpKindComponentsCheck,
	OpKindProfileCreate,
	OpKindProfileActivate,
	OpKindProfileDelete,
	OpKindModEnable,
	OpKindModDisable,
}

// 每次调用的 kind 在界面里都要有中文标签，否则 Activity 页会直接显示 "mod.enable"。
func TestActivityKindsHaveLabels(t *testing.T) {
	inputs := make([]uiview.ActivityInput, 0, len(allActivityKinds))
	for _, k := range allActivityKinds {
		inputs = append(inputs, uiview.ActivityInput{Kind: k, Result: store.OperationOK})
	}
	v := uiview.BuildActivity(inputs)
	if !v.IsUsable() {
		t.Fatalf("历史视图应可用: %s", v.Message)
	}
	for _, e := range v.Value {
		if e.KindLabel == e.Kind {
			t.Errorf("kind %q 没有中文标签，界面会显示原始字符串", e.Kind)
		}
		if e.ResultLabel == "" {
			t.Errorf("kind %q 缺少结果文案", e.Kind)
		}
	}
}

// 基础契约：写入一条历史，kind / game_id / detail / result 都要落库。
func TestRecordOperationWritesRow(t *testing.T) {
	repo := useTempStore(t)
	l := &Launcher{}

	l.recordOperation(OpKindServerStop, hsradapter.GameID, "停止服务端 PID 4242（D:/srv）")

	ops, err := repo.ListOperations(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 {
		t.Fatalf("应有 1 条历史，实际 %d", len(ops))
	}
	got := ops[0]
	if got.Kind != OpKindServerStop {
		t.Fatalf("kind 不符: %q", got.Kind)
	}
	if got.GameID != hsradapter.GameID {
		t.Fatalf("game_id 应透传: %q", got.GameID)
	}
	if got.Result != store.OperationOK {
		t.Fatalf("成功动作的 result 应为 ok，实际 %q", got.Result)
	}
	// 路径要留在 detail 里：排障时"停的是哪个服务端"是第一个问题
	if !strings.Contains(got.Detail, "4242") || !strings.Contains(got.Detail, "D:/srv") {
		t.Fatalf("detail 应含关键参数: %q", got.Detail)
	}
}

// 数据库打不开时必须静默跳过：不能把主操作一起拖下水。
func TestRecordOperationToleratesMissingDatabase(t *testing.T) {
	prevOpen := openLauncherStore
	openLauncherStore = func() (*store.Repository, error) {
		return nil, errors.New("磁盘只读")
	}

	storeMu.Lock()
	prevShared := sharedStore
	sharedStore = nil
	storeMu.Unlock()

	t.Cleanup(func() {
		openLauncherStore = prevOpen
		storeMu.Lock()
		sharedStore = prevShared
		storeMu.Unlock()
	})

	l := &Launcher{}
	// 不 panic、不返回错误——调用方不该为历史存在与否分叉逻辑
	l.recordOperation(OpKindProfileCreate, hsradapter.GameID, "新建 Profile「测试」")
}

// 写历史失败也要吞掉：调用方拿到的是成功的动作结果。
func TestRecordOperationSwallowsWriteFailure(t *testing.T) {
	repo := useTempStore(t)
	if err := repo.DB().Close(); err != nil {
		t.Fatalf("关闭测试数据库失败: %v", err)
	}

	l := &Launcher{}
	l.recordOperation(OpKindModEnable, hsradapter.GameID, "启用 MOD「SkinA」")
}

// Profile 三个动作都要留痕；失败的那次不留。
func TestProfileActionsRecordActivity(t *testing.T) {
	repo := useTempStore(t)
	l := &Launcher{}

	idKeep, err := l.CreateProfile("保留")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.ActivateProfile(idKeep); err != nil {
		t.Fatal(err)
	}
	idDrop, err := l.CreateProfile("删掉")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.DeleteProfile(idDrop); err != nil {
		t.Fatal(err)
	}

	before := len(mustOps(t, repo, 50))

	// 失败路径：同名重复、删激活项、空名称
	if _, err := l.CreateProfile("保留"); err == nil {
		t.Fatal("同名应被拒绝")
	}
	if _, err := l.DeleteProfile(idKeep); err == nil {
		t.Fatal("激活中的 Profile 应拒绝删除")
	}
	if _, err := l.CreateProfile("  "); err == nil {
		t.Fatal("空名称应被拒绝")
	}
	if after := len(mustOps(t, repo, 50)); after != before {
		t.Fatalf("失败的动作不应写历史：之前 %d 条，之后 %d 条", before, after)
	}

	ops := mustOps(t, repo, 50)
	if len(ops) != 4 {
		t.Fatalf("应有 4 条历史（两个创建 + 激活 + 删除），实际 %d: %+v", len(ops), ops)
	}
	// 倒序：删除 → 创建删掉 → 激活保留 → 创建保留
	want := []struct{ kind, name string }{
		{OpKindProfileDelete, "删掉"},
		{OpKindProfileCreate, "删掉"},
		{OpKindProfileActivate, "保留"},
		{OpKindProfileCreate, "保留"},
	}
	for i, w := range want {
		got := ops[i]
		if got.Kind != w.kind {
			t.Errorf("第 %d 条 kind 应为 %q，实际 %q", i, w.kind, got.Kind)
		}
		if !strings.Contains(got.Detail, w.name) {
			t.Errorf("第 %d 条 detail 应含 Profile 名 %q，实际 %q", i, w.name, got.Detail)
		}
		if got.GameID != hsradapter.GameID {
			t.Errorf("第 %d 条 game_id 不符: %q", i, got.GameID)
		}
		if got.Result != store.OperationOK {
			t.Errorf("第 %d 条 result 应为 ok，实际 %q", i, got.Result)
		}
	}
}

// MOD 启停要留痕；路径逃逸这类失败不留。
func TestToggleModRecordsActivity(t *testing.T) {
	repo := useTempStore(t)
	modsDir := modsScenario(t)
	if err := os.MkdirAll(filepath.Join(modsDir, "SkinA"), 0o755); err != nil {
		t.Fatal(err)
	}

	l := &Launcher{}
	if _, err := l.ToggleMod("SkinA", false); err != nil {
		t.Fatalf("禁用失败: %v", err)
	}
	if _, err := l.ToggleMod("DISABLEDSkinA", true); err != nil {
		t.Fatalf("启用失败: %v", err)
	}

	before := len(mustOps(t, repo, 50))
	if _, err := l.ToggleMod("../Windows", false); err == nil {
		t.Fatal("路径逃逸应被拒绝")
	}
	if after := len(mustOps(t, repo, 50)); after != before {
		t.Fatalf("失败的动作不应写历史：之前 %d 条，之后 %d 条", before, after)
	}

	ops := mustOps(t, repo, 50)
	if len(ops) != 2 {
		t.Fatalf("应有 2 条历史，实际 %d: %+v", len(ops), ops)
	}
	// 倒序：最新的是启用
	if ops[0].Kind != OpKindModEnable || !strings.Contains(ops[0].Detail, "SkinA") {
		t.Fatalf("启用记录不符: %+v", ops[0])
	}
	if ops[1].Kind != OpKindModDisable || !strings.Contains(ops[1].Detail, "SkinA") {
		t.Fatalf("禁用记录不符: %+v", ops[1])
	}
}

// 切换服务端版本要留痕，且 detail 里带上目标目录与端口（排查"切错版本"的第一手信息）。
func TestServerUseRecordsActivity(t *testing.T) {
	// 闸门依赖真实机器状态：真有游戏/服务端/会话在跑时，动作会被正当拒绝。
	if g, _ := proc.FindByName("StarRail"); len(g) > 0 {
		t.Skip("本机有 StarRail.exe 在运行，切换版本会被闸门拒绝")
	}
	if _, _, running := session.RunningServer(); running {
		t.Skip("本机有服务端在运行，切换版本会被闸门拒绝")
	}
	if _, ok := session.Active(); ok {
		t.Skip("本机有会话在运行，切换版本会被闸门拒绝")
	}

	root := t.TempDir()
	t.Setenv("AppData", root)

	repo := useTempStore(t)

	sandbox := filepath.Join(root, "servers")
	mkServer := func(name string) string {
		dir := filepath.Join(sandbox, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		// FindServers 只要求同名 exe 存在；版本从目录名推导
		if err := os.WriteFile(filepath.Join(dir, "March7thHoney.exe"), []byte("stub"), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	current := mkServer("March7thHoney-4.7.0")
	target := mkServer("March7thHoney-4.6.0")

	cfg := config.Default()
	cfg.ServerPath = current
	cfg.HTTPPort = config.DefaultHTTPPort
	cfg.GamePort = config.DefaultGamePort
	if err := cfg.Save(); err != nil {
		t.Fatalf("写测试配置失败: %v", err)
	}

	l := &Launcher{}
	if _, err := l.ServerUse("4.6.0"); err != nil {
		t.Fatalf("切换服务端失败: %v", err)
	}

	// 配置真的改了（不只看历史）
	got, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(got.ServerPath) != filepath.Clean(target) {
		t.Fatalf("配置未指向目标服务端: %s", got.ServerPath)
	}

	ops := mustOps(t, repo, 10)
	if len(ops) != 1 {
		t.Fatalf("应有 1 条历史，实际 %d: %+v", len(ops), ops)
	}
	if ops[0].Kind != OpKindServerSwitch {
		t.Fatalf("kind 不符: %+v", ops[0])
	}
	if !strings.Contains(ops[0].Detail, "4.6.0") {
		t.Fatalf("detail 应含目标版本: %q", ops[0].Detail)
	}
	if !strings.Contains(ops[0].Detail, "23301") {
		t.Fatalf("detail 应含对齐后的端口: %q", ops[0].Detail)
	}
}

// mustOps 读历史，失败直接终止用例。
func mustOps(t *testing.T, repo *store.Repository, limit int) []store.Operation {
	t.Helper()
	ops, err := repo.ListOperations(limit)
	if err != nil {
		t.Fatalf("读取历史失败: %v", err)
	}
	return ops
}
