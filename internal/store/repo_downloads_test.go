package store

import (
	"errors"
	"strings"
	"testing"
)

const testSHA = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func newDownload(id string) Download {
	return Download{
		ID:             id,
		URL:            "https://example.test/asset.zip",
		AssetName:      "asset.zip",
		DestPath:       `D:\Downloads\asset.zip`,
		ExpectedSHA256: testSHA,
		State:          "queued",
	}
}

// 一轮完整的写入/更新/读回：状态、进度、续传元数据、校验状态。
func TestDownloadRoundTrip(t *testing.T) {
	r := newRepo(t)

	if err := r.InsertDownload(newDownload("d1")); err != nil {
		t.Fatalf("插入下载任务失败: %v", err)
	}
	got, err := r.GetDownload("d1")
	if err != nil {
		t.Fatalf("读取下载任务失败: %v", err)
	}
	if got.State != "queued" || got.ReceivedBytes != 0 || got.Attempts != 0 {
		t.Fatalf("初始状态不符: %+v", got)
	}
	if got.VerifyState != "" {
		t.Fatalf("新任务不应带校验状态，实际 %q", got.VerifyState)
	}
	if got.GameID != "" {
		t.Fatalf("全局任务的 game_id 应为空，实际 %q", got.GameID)
	}

	if err := r.UpdateDownloadProgress("d1", 4096); err != nil {
		t.Fatal(err)
	}
	if err := r.SetDownloadRemote("d1", 8192, `W/"v1"`, "Mon, 01 Dec 2025 10:00:00 GMT"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetDownloadVerify("d1", VerifyPending); err != nil {
		t.Fatal(err)
	}
	if err := r.SetDownloadState("d1", "failed", "连接被重置", 3); err != nil {
		t.Fatal(err)
	}

	got, err = r.GetDownload("d1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ReceivedBytes != 4096 {
		t.Fatalf("已下载字节未写入: %d", got.ReceivedBytes)
	}
	if got.SizeBytes != 8192 {
		t.Fatalf("资产大小未写入: %d", got.SizeBytes)
	}
	if got.ETag != `W/"v1"` || got.LastModified == "" {
		t.Fatalf("续传元数据未写入: etag=%q last_mod=%q", got.ETag, got.LastModified)
	}
	if got.VerifyState != VerifyPending {
		t.Fatalf("校验状态未写入: %q", got.VerifyState)
	}
	if got.State != "failed" || got.LastError != "连接被重置" || got.Attempts != 3 {
		t.Fatalf("状态/错误/次数未写入: %+v", got)
	}
}

// expected_sha256 是 NOT NULL：没有摘要的任务不允许存在。
func TestInsertDownloadRequiresSHA256(t *testing.T) {
	r := newRepo(t)
	d := newDownload("d1")
	d.ExpectedSHA256 = ""
	if err := r.InsertDownload(d); !errors.Is(err, ErrInvalid) {
		t.Fatalf("缺 SHA256 应返回 ErrInvalid，实际 %v", err)
	}
	if _, err := r.GetDownload("d1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("被拒绝的任务不应落库，实际 %v", err)
	}
}

// URL / state / 资产名缺失同样是调用方 bug，不能写半行。
func TestInsertDownloadValidatesRequiredFields(t *testing.T) {
	r := newRepo(t)
	cases := map[string]func(*Download){
		"空 ID":  func(d *Download) { d.ID = "" },
		"空 URL": func(d *Download) { d.URL = "" },
		"空状态":   func(d *Download) { d.State = "" },
		"空资产名":  func(d *Download) { d.AssetName = "" },
	}
	for name, mutate := range cases {
		d := newDownload("d-" + name)
		mutate(&d)
		if err := r.InsertDownload(d); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s 应返回 ErrInvalid，实际 %v", name, err)
		}
	}
}

// 续传元数据只允许被"信息更多"的响应覆盖。
//
// 分块传输没有 Content-Length、服务端也可能不给 ETag；
// 那种响应不能把上一次记下的元数据抹掉，否则下次续传失去依据。
func TestSetDownloadRemoteDoesNotEraseKnownFields(t *testing.T) {
	r := newRepo(t)
	if err := r.InsertDownload(newDownload("d1")); err != nil {
		t.Fatal(err)
	}
	if err := r.SetDownloadRemote("d1", 1024, `W/"v1"`, "Mon, 01 Dec 2025 10:00:00 GMT"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetDownloadRemote("d1", 0, "", ""); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetDownload("d1")
	if err != nil {
		t.Fatal(err)
	}
	if got.SizeBytes != 1024 {
		t.Fatalf("大小被抹掉了: %d", got.SizeBytes)
	}
	if got.ETag == "" || got.LastModified == "" {
		t.Fatalf("版本标识被抹掉了: etag=%q last_mod=%q", got.ETag, got.LastModified)
	}
}

// 按状态筛选 + 倒序：恢复只认 queued/running/paused。
func TestListDownloadsFiltersAndOrders(t *testing.T) {
	r := newRepo(t)
	for i, state := range []string{"queued", "running", "paused", "done", "failed"} {
		d := newDownload("d" + string(rune('0'+i)))
		d.State = state
		if err := r.InsertDownload(d); err != nil {
			t.Fatal(err)
		}
	}

	all, err := r.ListDownloads()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 5 {
		t.Fatalf("应有 5 条，实际 %d", len(all))
	}
	// 后插入的在前（同秒内靠 rowid 兜底）
	if all[0].State != "failed" {
		t.Fatalf("应按插入倒序，首条实际 %s", all[0].State)
	}

	resumable, err := r.ListResumableDownloads()
	if err != nil {
		t.Fatal(err)
	}
	if len(resumable) != 3 {
		t.Fatalf("可恢复的应有 3 条（queued/running/paused），实际 %d", len(resumable))
	}
	for _, d := range resumable {
		switch d.State {
		case "queued", "running", "paused":
		default:
			t.Fatalf("混入了不该恢复的状态: %s", d.State)
		}
	}
}

// 更新不存在的任务必须报 ErrNotFound，而不是静默成功。
func TestDownloadUpdatesRequireExistingRow(t *testing.T) {
	r := newRepo(t)
	if err := r.UpdateDownloadProgress("ghost", 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateDownloadProgress 应返回 ErrNotFound，实际 %v", err)
	}
	if err := r.SetDownloadState("ghost", "done", "", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SetDownloadState 应返回 ErrNotFound，实际 %v", err)
	}
	if err := r.SetDownloadVerify("ghost", VerifyOK); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SetDownloadVerify 应返回 ErrNotFound，实际 %v", err)
	}
	if err := r.SetDownloadRemote("ghost", 1, "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SetDownloadRemote 应返回 ErrNotFound，实际 %v", err)
	}
	if _, err := r.GetDownload("ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetDownload 应返回 ErrNotFound，实际 %v", err)
	}
}

// 负的已下载字节属于数据损坏，不允许写进去。
func TestUpdateDownloadProgressRejectsNegative(t *testing.T) {
	r := newRepo(t)
	if err := r.InsertDownload(newDownload("d1")); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateDownloadProgress("d1", -1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("负数应返回 ErrInvalid，实际 %v", err)
	}
}

// 0002 迁移加的三列必须真的存在，否则恢复流程读不到续传依据。
func TestDownloadsResumeColumnsExist(t *testing.T) {
	db := openAndMigrate(t)
	for _, col := range []string{"etag", "last_modified", "verify_state"} {
		if !columnExists(t, db, "downloads", col) {
			t.Errorf("downloads 缺少列 %s（迁移 0002）", col)
		}
	}
	v, err := SchemaVersion(db)
	if err != nil {
		t.Fatal(err)
	}
	if v < 2 {
		t.Fatalf("schema 版本应 >= 2，实际 %d", v)
	}
}

// 下载记录里的 URL 含引号/分号也必须原样存取（参数化查询的回归测试）。
func TestDownloadURLIsParameterized(t *testing.T) {
	r := newRepo(t)
	d := newDownload("d1")
	d.URL = `https://example.test/a.zip?x=1'; DROP TABLE downloads; --`
	if err := r.InsertDownload(d); err != nil {
		t.Fatalf("可疑 URL 应被当成普通字符串写入: %v", err)
	}
	got, err := r.GetDownload("d1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.URL, "DROP TABLE") {
		t.Fatalf("URL 未原样保存: %q", got.URL)
	}
	var n int
	if err := r.DB().QueryRow(`SELECT COUNT(*) FROM downloads`).Scan(&n); err != nil {
		t.Fatalf("表结构被破坏: %v", err)
	}
}
