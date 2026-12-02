package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/downloads"
	"silver-wolf-launcher/internal/store"
	"silver-wolf-launcher/internal/uiview"
)

func newTestRepo(t *testing.T) *store.Repository {
	t.Helper()
	dir := t.TempDir()
	repo, err := store.OpenAt(filepath.Join(dir, "db", "launcher.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = repo.DB().Close() })
	return repo
}

// 下载任务的开始/完成/失败必须各留一条历史：这是 operations 表第一次被真正写入。
func TestRecordDownloadEventWritesHistory(t *testing.T) {
	repo := newTestRepo(t)
	l := &Launcher{}

	base := downloads.Task{
		ID: "d1", AssetName: "srmi.zip", URL: "https://example.test/srmi.zip", GameID: "hsr",
	}
	start := base
	start.State = downloads.StateRunning
	l.recordDownloadEvent(repo, downloads.Event{
		TaskID: "d1", From: downloads.StateQueued, To: downloads.StateRunning, Task: start})

	done := base
	done.State = downloads.StateDone
	done.ReceivedBytes = 2048
	l.recordDownloadEvent(repo, downloads.Event{
		TaskID: "d1", From: downloads.StateVerifying, To: downloads.StateDone, Task: done})

	failed := base
	failed.State = downloads.StateFailed
	failed.LastError = "连接被重置"
	failed.Attempts = 3
	l.recordDownloadEvent(repo, downloads.Event{
		TaskID: "d1", From: downloads.StateRunning, To: downloads.StateFailed, Task: failed})

	ops, err := repo.ListOperations(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 3 {
		t.Fatalf("应有 3 条历史，实际 %d", len(ops))
	}
	// 倒序：最新的是失败
	if ops[0].Kind != store.OperationKindDownloadFail || ops[0].Result != store.OperationFailed {
		t.Fatalf("失败记录不符: %+v", ops[0])
	}
	if ops[2].Kind != store.OperationKindDownloadStart || ops[2].Result != store.OperationOK {
		t.Fatalf("开始记录不符: %+v", ops[2])
	}
	if ops[1].Kind != store.OperationKindDownloadDone {
		t.Fatalf("完成记录不符: %+v", ops[1])
	}
	if ops[0].GameID != "hsr" {
		t.Fatalf("game_id 应透传: %+v", ops[0])
	}
	if ops[0].Detail == "" || ops[2].Detail == "" {
		t.Fatal("detail 不能为空，否则历史无法复查")
	}
}

// 暂停/取消不是里程碑，不写历史（否则真正要复查的三件事会被淹掉）。
func TestRecordDownloadEventIgnoresOtherStates(t *testing.T) {
	repo := newTestRepo(t)
	l := &Launcher{}
	for _, state := range []downloads.State{
		downloads.StatePaused, downloads.StateQueued, downloads.StateCancelled, downloads.StateVerifying,
	} {
		l.recordDownloadEvent(repo, downloads.Event{
			TaskID: "d1", To: state, Task: downloads.Task{ID: "d1", AssetName: "a.zip"},
		})
	}
	ops, err := repo.ListOperations(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 0 {
		t.Fatalf("这些状态不应写历史，实际 %d 条", len(ops))
	}
}

// 并发上限来自 settings，缺省/非法时回到默认值，超出硬顶时截断。
func TestDownloadConcurrencyFromSettings(t *testing.T) {
	repo := newTestRepo(t)

	if got := downloadConcurrency(repo); got != downloads.DefaultConcurrency {
		t.Fatalf("缺省应为 %d，实际 %d", downloads.DefaultConcurrency, got)
	}
	if err := repo.SetSetting(settingDownloadConcurrency, "4"); err != nil {
		t.Fatal(err)
	}
	if got := downloadConcurrency(repo); got != 4 {
		t.Fatalf("应读到 4，实际 %d", got)
	}
	if err := repo.SetSetting(settingDownloadConcurrency, "abc"); err != nil {
		t.Fatal(err)
	}
	if got := downloadConcurrency(repo); got != downloads.DefaultConcurrency {
		t.Fatalf("非法值应回到默认值，实际 %d", got)
	}
	if err := repo.SetSetting(settingDownloadConcurrency, "999"); err != nil {
		t.Fatal(err)
	}
	if got := downloadConcurrency(repo); got != downloads.MaxConcurrency {
		t.Fatalf("超硬顶应截断为 %d，实际 %d", downloads.MaxConcurrency, got)
	}
	if err := repo.SetSetting(settingDownloadConcurrency, "0"); err != nil {
		t.Fatal(err)
	}
	if got := downloadConcurrency(repo); got != downloads.DefaultConcurrency {
		t.Fatalf("0 应回到默认值，实际 %d", got)
	}
}

// 界面真正会调的入口：EnqueueDownload → Downloads() → Activity()。
//
// 这条测试走的是 Wails 绑定的那套方法（不是队列的内部 API），
// 证明"后端能被界面直接调用、且视图带四态"这一条成立。
func TestLauncherDownloadLifecycleEndToEnd(t *testing.T) {
	dir := t.TempDir()
	repo, err := store.OpenAt(filepath.Join(dir, "db", "launcher.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = repo.DB().Close() })

	// 把两个注入点指到临时目录，不碰用户真实的 %AppData%
	openDownloadsStore = func() (*store.Repository, error) { return repo, nil }
	launcherDataDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() {
		openDownloadsStore = store.OpenDefault
		launcherDataDir = config.Dir
	})

	body := []byte("silver-wolf-download-fixture")
	sum := sha256.Sum256(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "fixture.bin", time.Unix(1733000000, 0), bytes.NewReader(body))
	}))
	t.Cleanup(srv.Close)

	l := &Launcher{}
	t.Cleanup(func() { _ = l.ServiceShutdown() })

	// 空队列：Unavailable 并说明原因，不是"空列表"
	empty := l.Downloads()
	if empty.State != uiview.Unavailable {
		t.Fatalf("没有任务时应为 Unavailable，实际 %s（%s）", empty.State, empty.Message)
	}

	dest := filepath.Join(dir, "out")
	id, err := l.EnqueueDownload(srv.URL+"/fixture.bin", "fixture.bin",
		hex.EncodeToString(sum[:]), dest)
	if err != nil {
		t.Fatalf("EnqueueDownload 失败: %v", err)
	}
	if id == "" {
		t.Fatal("应返回任务 ID")
	}

	// 等视图里出现已完成的任务
	deadline := time.Now().Add(10 * time.Second)
	var view uiview.DownloadsView
	for time.Now().Before(deadline) {
		view = l.Downloads()
		if view.IsUsable() && len(view.Value.Tasks) == 1 &&
			view.Value.Tasks[0].State == string(downloads.StateDone) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !view.IsUsable() {
		t.Fatalf("下载视图不可用: %s", view.Message)
	}
	task := view.Value.Tasks[0]
	if task.ID != id || task.StateLabel != "已完成" {
		t.Fatalf("任务视图不符: %+v", task)
	}
	if p := task.Percent; p.State != uiview.OK || p.Value != 100 {
		t.Fatalf("完成任务的进度应为 100，实际 %+v", p)
	}
	if v := task.Verify; v.State != uiview.OK {
		t.Fatalf("完成任务的校验状态应为 ok，实际 %+v", v)
	}
	if view.Value.Concurrency != downloads.DefaultConcurrency {
		t.Fatalf("视图应带并发上限 %d，实际 %d", downloads.DefaultConcurrency, view.Value.Concurrency)
	}
	if _, err := os.Stat(filepath.Join(dest, "fixture.bin")); err != nil {
		t.Fatalf("文件未落盘: %v", err)
	}

	// 操作历史里应有开始与完成两条
	act := l.Activity()
	if !act.IsUsable() {
		t.Fatalf("操作历史不可用: %s", act.Message)
	}
	var kinds []string
	for _, e := range act.Value {
		kinds = append(kinds, e.Kind)
	}
	if !containsString(kinds, store.OperationKindDownloadStart) ||
		!containsString(kinds, store.OperationKindDownloadDone) {
		t.Fatalf("历史里应同时有开始与完成，实际 %v", kinds)
	}
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
