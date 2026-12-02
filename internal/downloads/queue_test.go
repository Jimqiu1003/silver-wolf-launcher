package downloads

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"silver-wolf-launcher/internal/store"
)

// ── 测试脚手架 ────────────────────────────────────────
//
// 全部使用临时目录 + httptest：不发真实网络请求（任务书的硬性要求）。

func newTestQueue(t *testing.T, opt Options) (*Queue, *store.Repository, string) {
	t.Helper()
	// 先建临时目录：t.TempDir 的清理在 LIFO 里最后跑，
	// 于是它总在"关闭队列与数据库"之后执行，Windows 上不会被占用卡住。
	dir := t.TempDir()
	repo, err := store.OpenAt(filepath.Join(dir, "db", "launcher.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	q, err := Open(repo, filepath.Join(dir, "downloads"), opt)
	if err != nil {
		_ = repo.DB().Close()
		t.Fatalf("打开下载队列失败: %v", err)
	}
	t.Cleanup(func() {
		q.Close()
		_ = repo.DB().Close()
	})
	return q, repo, dir
}

func payload(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*31 + 7)
	}
	return b
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// fileServer 是一个支持 Range 的本地文件服务，并记录每次请求的 Range / If-Range 头。
type fileServer struct {
	srv *httptest.Server

	mu       sync.Mutex
	requests int
	ranges   []string
	ifRanges []string
}

const fileModTime = 1733000000 // 固定 modtime，让 Last-Modified/If-Range 可复现

func newFileServer(t *testing.T, body []byte) *fileServer {
	t.Helper()
	fs := &fileServer{}
	fs.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fs.mu.Lock()
		fs.requests++
		fs.ranges = append(fs.ranges, r.Header.Get("Range"))
		fs.ifRanges = append(fs.ifRanges, r.Header.Get("If-Range"))
		fs.mu.Unlock()
		http.ServeContent(w, r, "asset.bin", time.Unix(fileModTime, 0), bytes.NewReader(body))
	}))
	t.Cleanup(fs.srv.Close)
	return fs
}

func (f *fileServer) url() string { return f.srv.URL + "/asset.bin" }

func (f *fileServer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests
}

func (f *fileServer) lastRange() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.ranges) == 0 {
		return ""
	}
	return f.ranges[len(f.ranges)-1]
}

func (f *fileServer) lastIfRange() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.ifRanges) == 0 {
		return ""
	}
	return f.ifRanges[len(f.ifRanges)-1]
}

// slowServer 每 chunk 字节写一块并等 delay，用于在下载中途观察中间态、
// 制造"暂停/取消/退出"的时机。支持 Range，因此续传路径也能测。
func newSlowServer(t *testing.T, body []byte, chunk int, delay time.Duration) *fileServer {
	t.Helper()
	fs := &fileServer{}
	fs.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fs.mu.Lock()
		fs.requests++
		fs.ranges = append(fs.ranges, r.Header.Get("Range"))
		fs.ifRanges = append(fs.ifRanges, r.Header.Get("If-Range"))
		fs.mu.Unlock()

		start := int64(0)
		if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
			raw := strings.TrimSuffix(strings.TrimPrefix(rng, "bytes="), "-")
			if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
				start = v
			}
		}
		total := int64(len(body))
		if start >= total {
			w.Header().Set("Content-Length", "0")
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}

		w.Header().Set("Content-Length", strconv.FormatInt(total-start, 10))
		// 给出 Last-Modified：续传时客户端据此发 If-Range，断言才有依据。
		w.Header().Set("Last-Modified", time.Unix(fileModTime, 0).UTC().Format(http.TimeFormat))
		if start > 0 {
			w.Header().Set("Content-Range",
				fmt.Sprintf("bytes %d-%d/%d", start, total-1, total))
			w.WriteHeader(http.StatusPartialContent)
		} else {
			w.WriteHeader(http.StatusOK)
		}
		flusher, _ := w.(http.Flusher)
		for off := start; off < total; {
			end := off + int64(chunk)
			if end > total {
				end = total
			}
			if _, err := w.Write(body[off:end]); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			off = end
			select {
			case <-r.Context().Done():
				return
			case <-time.After(delay):
			}
		}
	}))
	t.Cleanup(fs.srv.Close)
	return fs
}

func waitState(t *testing.T, q *Queue, id string, want State, timeout time.Duration) Task {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last Task
	for time.Now().Before(deadline) {
		task, err := q.Get(id)
		if err != nil {
			t.Fatalf("读取任务失败: %v", err)
		}
		last = task
		if task.State == want {
			return task
		}
		if want != StateFailed && task.State == StateFailed {
			t.Fatalf("任务提前失败: %s", task.LastError)
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("等待状态 %s 超时，当前 %s（错误 %q）", want, last.State, last.LastError)
	return last
}

func waitUntil(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("等待 %s 超时", what)
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return b
}

// ── 主路径 ────────────────────────────────────────────

func TestDownloadCompletesAndVerifies(t *testing.T) {
	body := payload(64 << 10)
	srv := newFileServer(t, body)
	q, repo, dir := newTestQueue(t, Options{})

	dest := filepath.Join(dir, "out")
	id, err := q.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: dest})
	if err != nil {
		t.Fatalf("入队失败: %v", err)
	}

	task := waitState(t, q, id, StateDone, 10*time.Second)
	if task.VerifyState != verifyOK {
		t.Fatalf("完成的任务必须校验通过，实际 %q", task.VerifyState)
	}
	if task.ReceivedBytes != int64(len(body)) || task.SizeBytes != int64(len(body)) {
		t.Fatalf("字节数不符: received=%d total=%d", task.ReceivedBytes, task.SizeBytes)
	}

	final := filepath.Join(dest, "asset.bin")
	if !bytes.Equal(readFile(t, final), body) {
		t.Fatal("落盘内容与源内容不一致")
	}
	// 不留半成品：暂存目录与 .part 都应消失
	if _, err := os.Stat(filepath.Join(dir, "downloads", id)); !os.IsNotExist(err) {
		t.Fatal("任务完成后暂存目录应被清掉")
	}

	row, err := repo.GetDownload(id)
	if err != nil {
		t.Fatal(err)
	}
	if row.State != "done" || row.VerifyState != store.VerifyOK {
		t.Fatalf("数据库状态不符: %+v", row)
	}
	if row.ReceivedBytes != int64(len(body)) {
		t.Fatalf("数据库进度不符: %d", row.ReceivedBytes)
	}
}

// 没有摘要就不允许开始：这是 store 的 NOT NULL 约束，也是产品约束。
func TestEnqueueRejectsMissingOrBadSHA256(t *testing.T) {
	q, _, dir := newTestQueue(t, Options{})
	srv := newFileServer(t, payload(16))

	cases := map[string]string{
		"空":     "",
		"太短":    "abc",
		"非十六进制": "zz86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
	}
	for name, sum := range cases {
		_, err := q.Enqueue(Spec{URL: srv.url(), AssetName: "a.zip",
			SHA256: sum, DestDir: filepath.Join(dir, "out")})
		if err == nil {
			t.Fatalf("%s 摘要应被拒绝", name)
		}
	}
}

// 资产名是外部输入（上游清单里的文件名），不能带路径分隔符。
func TestEnqueueRejectsPathTraversal(t *testing.T) {
	q, _, dir := newTestQueue(t, Options{})
	srv := newFileServer(t, payload(16))
	good := hashOf(payload(16))

	for _, name := range []string{"..\\evil.zip", "../evil.zip", "a/b.zip", `C:\evil.zip`, ".", "..", ""} {
		_, err := q.Enqueue(Spec{URL: srv.url(), AssetName: name, SHA256: good,
			DestDir: filepath.Join(dir, "out")})
		if err == nil {
			t.Errorf("资产名 %q 应被拒绝", name)
		}
	}
}

func TestEnqueueRejectsNonHTTPScheme(t *testing.T) {
	q, _, dir := newTestQueue(t, Options{})
	good := hashOf([]byte("x"))
	for _, u := range []string{"file:///C:/x.zip", "ftp://host/x.zip", "not-a-url", ""} {
		if _, err := q.Enqueue(Spec{URL: u, AssetName: "a.zip", SHA256: good,
			DestDir: filepath.Join(dir, "out")}); err == nil {
			t.Errorf("地址 %q 应被拒绝", u)
		}
	}
}

// 校验不符：丢弃全部内容，最终路径上不出现任何文件。
func TestChecksumMismatchDiscardsContent(t *testing.T) {
	body := payload(32 << 10)
	srv := newFileServer(t, body)
	q, repo, dir := newTestQueue(t, Options{})

	wrong := hashOf([]byte("这不是这份内容的摘要"))
	dest := filepath.Join(dir, "out")
	id, err := q.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: wrong, DestDir: dest})
	if err != nil {
		t.Fatal(err)
	}

	task := waitState(t, q, id, StateFailed, 10*time.Second)
	if !strings.Contains(task.LastError, "SHA256") {
		t.Fatalf("失败原因应指明校验不符，实际 %q", task.LastError)
	}
	if task.VerifyState != verifyMismatch {
		t.Fatalf("校验状态应为 mismatch，实际 %q", task.VerifyState)
	}
	if _, err := os.Stat(filepath.Join(dest, "asset.bin")); !os.IsNotExist(err) {
		t.Fatal("校验失败的内容不得出现在最终路径上")
	}
	if _, err := os.Stat(filepath.Join(dir, "downloads", id, "asset.bin.part")); !os.IsNotExist(err) {
		t.Fatal("校验失败的暂存文件应被删除")
	}

	row, _ := repo.GetDownload(id)
	if row.ReceivedBytes != 0 {
		t.Fatalf("校验失败后进度应归零，实际 %d", row.ReceivedBytes)
	}
}

// 超过单资产上限：拒绝，且不写进最终路径。
func TestOversizeAssetRejected(t *testing.T) {
	body := payload(8 << 10)
	srv := newFileServer(t, body)
	q, _, dir := newTestQueue(t, Options{MaxAssetBytes: 2 << 10})

	dest := filepath.Join(dir, "out")
	id, err := q.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: dest})
	if err != nil {
		t.Fatal(err)
	}
	task := waitState(t, q, id, StateFailed, 10*time.Second)
	if !strings.Contains(task.LastError, "超过上限") {
		t.Fatalf("失败原因应说明超限，实际 %q", task.LastError)
	}
	if _, err := os.Stat(filepath.Join(dest, "asset.bin")); !os.IsNotExist(err) {
		t.Fatal("超限的资产不得落盘")
	}
}

// 并发上限：同时进行的请求数不得超过配置值。
func TestConcurrencyLimit(t *testing.T) {
	const total = 3
	var inFlight, maxInFlight int32
	body := payload(16 << 10)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt32(&inFlight, 1)
		for {
			old := atomic.LoadInt32(&maxInFlight)
			if cur <= old || atomic.CompareAndSwapInt32(&maxInFlight, old, cur) {
				break
			}
		}
		time.Sleep(80 * time.Millisecond)
		defer atomic.AddInt32(&inFlight, -1)
		http.ServeContent(w, r, "asset.bin", time.Unix(fileModTime, 0), bytes.NewReader(body))
	}))
	t.Cleanup(srv.Close)

	q, _, dir := newTestQueue(t, Options{Concurrency: 2})
	ids := make([]string, 0, total)
	for i := 0; i < total; i++ {
		id, err := q.Enqueue(Spec{
			URL:       srv.URL + "/asset.bin",
			AssetName: fmt.Sprintf("asset-%d.bin", i),
			SHA256:    hashOf(body),
			DestDir:   filepath.Join(dir, "out"),
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		waitState(t, q, id, StateDone, 15*time.Second)
	}
	if got := atomic.LoadInt32(&maxInFlight); got > 2 {
		t.Fatalf("并发上限是 2，实测同时 %d 个请求", got)
	}
}

// 进度回调必须带"已下载/总大小"，且在完成时到达全量。
func TestProgressCallbackReportsBytes(t *testing.T) {
	body := payload(48 << 10)
	srv := newFileServer(t, body)

	var mu sync.Mutex
	var samples []Task
	q, _, dir := newTestQueue(t, Options{
		OnProgress: func(t Task) {
			mu.Lock()
			samples = append(samples, t)
			mu.Unlock()
		},
	})

	id, err := q.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, q, id, StateDone, 10*time.Second)

	// 收尾的那次回调发在状态变化之后，等它到达再断言。
	waitUntil(t, "最后一次进度回调", 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(samples) > 0 && samples[len(samples)-1].ReceivedBytes == int64(len(body))
	})

	mu.Lock()
	defer mu.Unlock()
	if len(samples) == 0 {
		t.Fatal("应至少收到一次进度回调")
	}
	last := samples[len(samples)-1]
	if last.ReceivedBytes != int64(len(body)) {
		t.Fatalf("最后一次回调的已下载字节应为 %d，实际 %d", len(body), last.ReceivedBytes)
	}
	if last.SizeBytes != int64(len(body)) {
		t.Fatalf("总大小应为 %d，实际 %d", len(body), last.SizeBytes)
	}
	// 单调不减（进度不能倒退）
	for i := 1; i < len(samples); i++ {
		if samples[i].ReceivedBytes < samples[i-1].ReceivedBytes {
			t.Fatalf("进度倒退了: %d → %d", samples[i-1].ReceivedBytes, samples[i].ReceivedBytes)
		}
	}
}

// 事件回调：开始/完成都要出现，供应用层写操作历史。
func TestEventsCoverStartAndDone(t *testing.T) {
	body := payload(8 << 10)
	srv := newFileServer(t, body)

	var mu sync.Mutex
	var events []Event
	q, _, dir := newTestQueue(t, Options{
		OnEvent: func(ev Event) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	})

	id, err := q.Enqueue(Spec{URL: srv.url(), AssetName: "asset.bin",
		SHA256: hashOf(body), DestDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, q, id, StateDone, 10*time.Second)

	// 状态先可见、事件随后到达（转型在锁内改内存，回调在锁外发），
	// 所以要等事件本身，而不是等到状态就断言。
	waitUntil(t, "完成事件", 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, ev := range events {
			if ev.To == StateDone {
				return true
			}
		}
		return false
	})

	mu.Lock()
	defer mu.Unlock()
	var sawStart, sawDone bool
	for _, ev := range events {
		switch {
		case ev.From == StateQueued && ev.To == StateRunning:
			sawStart = true
		case ev.To == StateDone:
			sawDone = true
		}
	}
	if !sawStart || !sawDone {
		t.Fatalf("事件序列不完整: start=%v done=%v，实际 %+v", sawStart, sawDone, events)
	}
}

// ADR-011：下载 client 必须直连，且不得设总超时（R6-05 的原始缺陷）。
func TestDefaultClientIsDirectWithoutTotalTimeout(t *testing.T) {
	q, _, _ := newTestQueue(t, Options{})
	tr, ok := q.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport 类型意外: %T", q.client.Transport)
	}
	if tr.Proxy != nil {
		t.Fatal("下载 client 不得使用代理（Proxy 必须为 nil）")
	}
	if q.client.Timeout != 0 {
		t.Fatalf("下载 client 不得设总超时，实际 %v", q.client.Timeout)
	}
	// 复用 netenv.Direct 的 Transport 参数，而不是另写一份：连接超时必须存在
	if tr.DialContext == nil || tr.TLSHandshakeTimeout == 0 {
		t.Fatal("应复用 netenv.Direct 的 Transport 配置")
	}
}

// 两个大小上限必须与 internal/update 同口径。
//
// 那边的常量不导出，只能读源文件比对；一旦有人只改一处，
// 就会出现"更新包能下、组件包不能下"这种说不清的行为。
func TestSizeLimitsMatchUpdate(t *testing.T) {
	src, err := os.ReadFile("../update/apply.go")
	if err != nil {
		t.Fatalf("读取 internal/update/apply.go 失败: %v", err)
	}
	read := func(name string) int64 {
		re := regexp.MustCompile(name + `\s*=\s*(\d+)\s*<<\s*(\d+)`)
		m := re.FindStringSubmatch(string(src))
		if m == nil {
			t.Fatalf("internal/update/apply.go 里找不到 %s，上限口径已变，请同步本包", name)
		}
		n, _ := strconv.Atoi(m[1])
		shift, _ := strconv.Atoi(m[2])
		return int64(n) << uint(shift)
	}
	if got := read("maxAssetBytes"); got != MaxAssetBytes {
		t.Fatalf("单资产上限不一致：update=%d，downloads=%d", got, MaxAssetBytes)
	}
	if got := read("maxExtractedBytes"); got != MaxExtractedBytes {
		t.Fatalf("解压上限不一致：update=%d，downloads=%d", got, MaxExtractedBytes)
	}
}
