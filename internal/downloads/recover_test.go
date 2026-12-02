package downloads

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"silver-wolf-launcher/internal/store"
)

// 断点续传与重启恢复的证据都在这个文件里。
//
// 做法统一为：直接在数据库里写入"上次进程留下的状态" + 在暂存目录里放好
// 上次留下的字节，然后交给 Recover() 处理——这正是真实重启时发生的事，
// 而不是在同一个进程里伪造一个中间态。

func seedPartial(t *testing.T, q *Queue, repo *store.Repository, row store.Download, prefix []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(q.Root(), row.ID), 0o700); err != nil {
		t.Fatalf("创建任务目录失败: %v", err)
	}
	if len(prefix) > 0 {
		path := filepath.Join(q.Root(), row.ID, row.AssetName+".part")
		if err := os.WriteFile(path, prefix, 0o600); err != nil {
			t.Fatalf("写入暂存文件失败: %v", err)
		}
	}
	if err := repo.InsertDownload(row); err != nil {
		t.Fatalf("写入下载记录失败: %v", err)
	}
}

func manualRow(dir, url string, body []byte, state string) store.Download {
	return store.Download{
		ID:             "dl-manual",
		URL:            url,
		AssetName:      "asset.bin",
		DestPath:       filepath.Join(dir, "out", "asset.bin"),
		ExpectedSHA256: hashOf(body),
		State:          state,
		SizeBytes:      int64(len(body)),
	}
}

// 断点续传：暂存文件里已有前半段时，必须带 Range 只取后半段，并拼出正确内容。
func TestResumeUsesRangeFromPartial(t *testing.T) {
	body := payload(64 << 10)
	srv := newFileServer(t, body)
	q, repo, dir := newTestQueue(t, Options{})

	half := len(body) / 2
	row := manualRow(dir, srv.url(), body, "running")
	row.ReceivedBytes = int64(half)
	seedPartial(t, q, repo, row, body[:half])

	rec, err := q.Recover()
	if err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	if len(rec.Resumed) != 1 || rec.Resumed[0] != row.ID {
		t.Fatalf("应把已有前缀的任务判为继续，实际 %+v", rec)
	}

	task := waitState(t, q, row.ID, StateDone, 15*time.Second)
	if task.VerifyState != verifyOK {
		t.Fatalf("拼出来的文件必须校验通过，实际 %q（%s）", task.VerifyState, task.LastError)
	}
	want := fmt.Sprintf("bytes=%d-", half)
	if got := srv.lastRange(); got != want {
		t.Fatalf("续传请求应带 %q，实际 %q", want, got)
	}
	if srv.count() != 1 {
		t.Fatalf("续传只该发一次请求，实际 %d 次", srv.count())
	}
	if !bytes.Equal(readFile(t, row.DestPath), body) {
		t.Fatal("续传拼出的内容与源内容不一致")
	}
}

// 服务端不支持 Range（或内容已变）时回 200 整份：必须从头写，不能把新内容接在旧前缀后面。
func TestServerIgnoringRangeRestartsFromZero(t *testing.T) {
	body := payload(32 << 10)
	var requests int32
	var sawRange int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		if r.Header.Get("Range") != "" {
			atomic.AddInt32(&sawRange, 1)
		}
		// 故意忽略 Range：整个内容从头返回
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	q, repo, dir := newTestQueue(t, Options{})
	row := manualRow(dir, srv.URL+"/asset.bin", body, "running")
	// 放一段**不是**正确前缀的垃圾，证明它不会被拼进去
	garbage := bytes.Repeat([]byte{0xAA}, 4096)
	seedPartial(t, q, repo, row, garbage)

	if _, err := q.Recover(); err != nil {
		t.Fatal(err)
	}
	waitState(t, q, row.ID, StateDone, 15*time.Second)

	if atomic.LoadInt32(&sawRange) == 0 {
		t.Fatal("应尝试过带 Range 的续传请求")
	}
	if !bytes.Equal(readFile(t, row.DestPath), body) {
		t.Fatal("服务端忽略 Range 时必须整份重下，不能拼旧前缀")
	}
}

// 上一次已经放好成品、只是没来得及写状态：恢复时直接标完成，不重复下载。
func TestRecoverMarksDoneWhenFileAlreadyInPlace(t *testing.T) {
	body := payload(16 << 10)
	srv := newFileServer(t, body)
	q, repo, dir := newTestQueue(t, Options{})

	row := manualRow(dir, srv.url(), body, "running")
	if err := os.MkdirAll(filepath.Dir(row.DestPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(row.DestPath, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := repo.InsertDownload(row); err != nil {
		t.Fatal(err)
	}

	rec, err := q.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Finished) != 1 {
		t.Fatalf("应识别出成品已在位，实际 %+v", rec)
	}
	task, err := q.Get(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.State != StateDone || task.VerifyState != verifyOK {
		t.Fatalf("应直接标为完成且校验通过，实际 %+v", task)
	}
	if srv.count() != 0 {
		t.Fatalf("成品已在位时不应再发请求，实际 %d 次", srv.count())
	}
}

// 暂存文件比记录的总大小还大：它不可能是这次任务的前缀，丢弃重来。
func TestRecoverDiscardsOversizedPartial(t *testing.T) {
	body := payload(8 << 10)
	srv := newFileServer(t, body)
	q, repo, dir := newTestQueue(t, Options{})

	row := manualRow(dir, srv.url(), body, "running")
	oversized := bytes.Repeat([]byte{0x11}, len(body)+512)
	seedPartial(t, q, repo, row, oversized)

	rec, err := q.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Restarted) != 1 {
		t.Fatalf("超长前缀应判为重来，实际 %+v", rec)
	}
	waitState(t, q, row.ID, StateDone, 15*time.Second)
	if got := srv.lastRange(); strings.HasPrefix(got, "bytes=") {
		t.Fatalf("重来应从零请求，实际 %q", got)
	}
	if !bytes.Equal(readFile(t, row.DestPath), body) {
		t.Fatal("重来后内容不一致")
	}
}

// 用户暂停的任务恢复后仍然是暂停：只校正已下载字节，不自动开跑。
func TestRecoverKeepsPausedTaskPaused(t *testing.T) {
	body := payload(16 << 10)
	srv := newFileServer(t, body)
	q, repo, dir := newTestQueue(t, Options{})

	row := manualRow(dir, srv.url(), body, "paused")
	row.ReceivedBytes = 4096
	seedPartial(t, q, repo, row, body[:4096])

	rec, err := q.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Paused) != 1 {
		t.Fatalf("暂停的任务应保持暂停，实际 %+v", rec)
	}
	task, err := q.Get(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.State != StatePaused {
		t.Fatalf("状态应为 paused，实际 %s", task.State)
	}
	if task.ReceivedBytes != 4096 {
		t.Fatalf("已下载字节应校正为磁盘实际值 4096，实际 %d", task.ReceivedBytes)
	}
	time.Sleep(50 * time.Millisecond)
	if srv.count() != 0 {
		t.Fatalf("暂停的任务恢复时不应发请求，实际 %d 次", srv.count())
	}
}

// 记录里的资产名不可用时，任务要如实失败，而不能拿它去拼路径。
func TestRecoverRejectsBrokenAssetName(t *testing.T) {
	q, repo, dir := newTestQueue(t, Options{})
	row := store.Download{
		ID:             "dl-broken",
		URL:            "http://127.0.0.1:1/never",
		AssetName:      `..\evil.zip`,
		DestPath:       filepath.Join(dir, "out", "evil.zip"),
		ExpectedSHA256: hashOf([]byte("x")),
		State:          "queued",
	}
	if err := repo.InsertDownload(row); err != nil {
		t.Fatal(err)
	}

	rec, err := q.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Broken) != 1 {
		t.Fatalf("应判为不可用，实际 %+v", rec)
	}
	task, err := q.Get(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.State != StateFailed {
		t.Fatalf("状态应为 failed，实际 %s", task.State)
	}
}

// 暂停：保留已下载字节，恢复后从断点继续。
func TestPauseKeepsPartialAndResumeContinues(t *testing.T) {
	body := payload(256 << 10)
	srv := newSlowServer(t, body, 4<<10, 10*time.Millisecond)
	q, _, dir := newTestQueue(t, Options{})

	id, err := q.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "下载开始", 10*time.Second, func() bool {
		task, err := q.Get(id)
		return err == nil && task.ReceivedBytes >= 8<<10
	})
	if err := q.Pause(id); err != nil {
		t.Fatalf("暂停失败: %v", err)
	}
	task := waitState(t, q, id, StatePaused, 10*time.Second)

	part := filepath.Join(dir, "downloads", id, "asset.bin.part")
	st, err := os.Stat(part)
	if err != nil {
		t.Fatalf("暂停必须保留暂存文件: %v", err)
	}
	if st.Size() == 0 || st.Size() >= int64(len(body)) {
		t.Fatalf("暂存文件大小不合理: %d", st.Size())
	}
	if task.ReceivedBytes != st.Size() {
		t.Fatalf("暂停时已下载字节应等于暂存文件大小：记录 %d，磁盘 %d",
			task.ReceivedBytes, st.Size())
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "asset.bin")); !os.IsNotExist(err) {
		t.Fatal("未完成的任务不得出现在最终路径上")
	}

	if err := q.Resume(id); err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	task = waitState(t, q, id, StateDone, 20*time.Second)
	if task.VerifyState != verifyOK {
		t.Fatalf("续传后必须校验通过，实际 %q（%s）", task.VerifyState, task.LastError)
	}
	if !bytes.Equal(readFile(t, filepath.Join(dir, "out", "asset.bin")), body) {
		t.Fatal("续传后内容不一致")
	}
	if got := srv.lastRange(); !strings.HasPrefix(got, "bytes=") {
		t.Fatalf("恢复应从断点续传，实际 Range=%q", got)
	}
}

// 取消：中断并删掉暂存文件，不留半成品。
func TestCancelRemovesPartial(t *testing.T) {
	body := payload(256 << 10)
	srv := newSlowServer(t, body, 4<<10, 10*time.Millisecond)
	q, _, dir := newTestQueue(t, Options{})

	id, err := q.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "下载开始", 10*time.Second, func() bool {
		task, err := q.Get(id)
		return err == nil && task.ReceivedBytes >= 8<<10
	})
	if err := q.Cancel(id); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	task := waitState(t, q, id, StateCancelled, 10*time.Second)
	if _, err := os.Stat(filepath.Join(dir, "downloads", id)); !os.IsNotExist(err) {
		t.Fatal("取消后暂存目录应被删除")
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "asset.bin")); !os.IsNotExist(err) {
		t.Fatal("取消后不得留下最终文件")
	}
	if task.ReceivedBytes != 0 {
		t.Fatalf("取消后进度应归零，实际 %d", task.ReceivedBytes)
	}
}

// 重试：可恢复的失败自动重试，次数如实记录。
func TestRetryAfterTransientFailure(t *testing.T) {
	body := payload(16 << 10)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 前两次返回 5xx，模拟上游短暂不可用
		if atomic.AddInt32(&hits, 1) <= 2 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		http.ServeContent(w, r, "asset.bin", time.Unix(fileModTime, 0), bytes.NewReader(body))
	}))
	t.Cleanup(srv.Close)

	q, _, dir := newTestQueue(t, Options{
		Backoff: func(int) time.Duration { return time.Millisecond },
	})
	id, err := q.Enqueue(Spec{URL: srv.URL + "/asset.bin", AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	task := waitState(t, q, id, StateDone, 15*time.Second)
	if task.Attempts < 3 {
		t.Fatalf("应在第 3 次尝试时成功，实际尝试 %d 次", task.Attempts)
	}
	if atomic.LoadInt32(&hits) != 3 {
		t.Fatalf("应发出 3 次请求，实际 %d 次", hits)
	}
}

// 4xx 不重试：重试 404 只是浪费用户时间。
func TestPermanentFailureIsNotRetried(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	q, _, dir := newTestQueue(t, Options{
		Backoff: func(int) time.Duration { return time.Millisecond },
	})
	id, err := q.Enqueue(Spec{URL: srv.URL + "/missing.bin", AssetName: "asset.bin",
		SHA256: hashOf([]byte("x")), DestDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	task := waitState(t, q, id, StateFailed, 10*time.Second)
	if !strings.Contains(task.LastError, "404") {
		t.Fatalf("失败原因应带状态码，实际 %q", task.LastError)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("404 不应重试，实际请求 %d 次", got)
	}
}

// 应用退出（Close）→ 重新打开 → 自动接着下。
//
// 这是"重启后恢复"的端到端证据：两个独立的 Queue 实例，共享库与磁盘，
// 中间没有任何内存状态传递。
func TestCloseLeavesTaskResumable(t *testing.T) {
	body := payload(256 << 10)
	srv := newSlowServer(t, body, 4<<10, 10*time.Millisecond)

	q1, repo, dir := newTestQueue(t, Options{})
	dest := filepath.Join(dir, "out")
	id, err := q1.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: dest})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "下载开始", 10*time.Second, func() bool {
		task, err := q1.Get(id)
		return err == nil && task.ReceivedBytes >= 8<<10
	})

	q1.Close()

	row, err := repo.GetDownload(id)
	if err != nil {
		t.Fatal(err)
	}
	if row.State != string(StateQueued) {
		t.Fatalf("退出时应把进行中的任务标为 queued（下次继续），实际 %s", row.State)
	}
	if row.ReceivedBytes <= 0 || row.ReceivedBytes >= int64(len(body)) {
		t.Fatalf("退出时进度应在中途，实际 %d", row.ReceivedBytes)
	}
	if _, err := os.Stat(filepath.Join(dest, "asset.bin")); !os.IsNotExist(err) {
		t.Fatal("没下完的文件不得出现在最终路径上")
	}

	// 模拟下次启动
	q2, err := Open(repo, filepath.Join(dir, "downloads"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q2.Close)

	rec, err := q2.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Resumed) != 1 {
		t.Fatalf("重启后应接手这个任务，实际 %+v", rec)
	}
	task := waitState(t, q2, id, StateDone, 20*time.Second)
	if task.VerifyState != verifyOK {
		t.Fatalf("重启续传后必须校验通过，实际 %q（%s）", task.VerifyState, task.LastError)
	}
	if !bytes.Equal(readFile(t, filepath.Join(dest, "asset.bin")), body) {
		t.Fatal("重启续传后内容不一致")
	}
	if got := srv.lastRange(); !strings.HasPrefix(got, "bytes=") {
		t.Fatalf("重启后应带 Range 续传，实际 %q", got)
	}
	// 第二次运行时库里已经记下上次响应的 Last-Modified，续传必须带 If-Range：
	// 它是"我这份前缀属于哪个版本"的声明，缺了就只能靠 SHA256 事后发现拼错。
	if got := srv.lastIfRange(); got == "" {
		t.Fatal("续传请求必须带 If-Range（记录里有 Last-Modified）")
	}
}

// 暂停过的任务在重启后仍然暂停（用户意图优先于"自动恢复"）。
func TestCloseKeepsUserPausedTaskPaused(t *testing.T) {
	body := payload(128 << 10)
	srv := newSlowServer(t, body, 4<<10, 10*time.Millisecond)

	q1, repo, dir := newTestQueue(t, Options{})
	id, err := q1.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "下载开始", 10*time.Second, func() bool {
		task, err := q1.Get(id)
		return err == nil && task.ReceivedBytes >= 8<<10
	})
	if err := q1.Pause(id); err != nil {
		t.Fatal(err)
	}
	waitState(t, q1, id, StatePaused, 10*time.Second)
	q1.Close()

	q2, err := Open(repo, filepath.Join(dir, "downloads"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q2.Close)
	rec, err := q2.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Paused) != 1 {
		t.Fatalf("用户暂停的任务应保持暂停，实际 %+v", rec)
	}
	task, err := q2.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.State != StatePaused {
		t.Fatalf("状态应为 paused，实际 %s", task.State)
	}
}

// 重试一个已失败的任务：从零开始，且能成功。
func TestRetryFromFailed(t *testing.T) {
	body := payload(16 << 10)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&hits, 1) == 1 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		http.ServeContent(w, r, "asset.bin", time.Unix(fileModTime, 0), bytes.NewReader(body))
	}))
	t.Cleanup(srv.Close)

	q, _, dir := newTestQueue(t, Options{
		MaxAttempts: 1, // 关掉自动重试，让第一次就失败
		Backoff:     func(int) time.Duration { return time.Millisecond },
	})
	dest := filepath.Join(dir, "out")
	id, err := q.Enqueue(Spec{URL: srv.URL + "/asset.bin", AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: dest})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, q, id, StateFailed, 10*time.Second)

	if err := q.Retry(id); err != nil {
		t.Fatalf("重试失败: %v", err)
	}
	task := waitState(t, q, id, StateDone, 15*time.Second)
	if task.VerifyState != verifyOK {
		t.Fatalf("重试成功后应校验通过，实际 %q", task.VerifyState)
	}
	if !bytes.Equal(readFile(t, filepath.Join(dest, "asset.bin")), body) {
		t.Fatal("重试后内容不一致")
	}
}

// 状态机：不允许的操作必须报错，而不是悄悄变成别的状态。
func TestInvalidTransitions(t *testing.T) {
	body := payload(8 << 10)
	srv := newFileServer(t, body)
	q, _, dir := newTestQueue(t, Options{})

	id, err := q.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, q, id, StateDone, 10*time.Second)

	if err := q.Pause(id); err == nil {
		t.Fatal("已完成的任务不应能暂停")
	}
	if err := q.Resume(id); err == nil {
		t.Fatal("已完成的任务不应能恢复")
	}
	if err := q.Retry(id); err == nil {
		t.Fatal("已完成的任务不应能重试")
	}
	if _, err := q.Get("ghost"); err == nil {
		t.Fatal("不存在的任务应报错")
	}
}
