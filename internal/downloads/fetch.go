package downloads

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"silver-wolf-launcher/internal/store"
)

// 一次下载请求的结果分类。
//
// 区分"能重试"与"不能重试"是重试策略的全部内容：
// 网络抖动、5xx、超时重试有用；404、校验不符、超限重试只是浪费用户时间。
type tempError struct{ err error }

func (e *tempError) Error() string { return e.err.Error() }
func (e *tempError) Unwrap() error { return e.err }

// errRangeRejected 表示服务端不接受这次续传范围。
//
// 它不是失败：服务端不支持 Range（回 200）、内容已变（回 200）、
// 或范围超出当前资源（回 416）时都必须"从头来"，那正是要求的行为。
var errRangeRejected = errors.New("服务端拒绝了续传范围")

func temporary(err error) error {
	if err == nil {
		return nil
	}
	return &tempError{err: err}
}

func permanent(err error) error { return err }

func retryable(err error) bool {
	var t *tempError
	return errors.As(err, &t)
}

// userAgent 带上自己的身份。上游镜像站会按 UA 区分限流策略。
const userAgentPrefix = "silver-wolf-launcher/downloads"

// run 执行一次完整任务：占并发位 → 下载（含重试）→ 校验 → 放到最终位置。
func (q *Queue) run(t *taskState) {
	q.mu.Lock()
	if State(t.row.State) != StateQueued {
		// 排队期间被暂停/取消：让出并发位，不下载任何字节
		q.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(q.ctx)
	t.cancel = cancel
	t.pause, t.abort, t.shutdown = false, false, false
	// 断点以磁盘为准：数据库里的 received_bytes 只是展示值。
	t.row.ReceivedBytes = fileSizeOrZero(q.partPath(t.row))
	q.mu.Unlock()

	defer func() {
		cancel()
		q.mu.Lock()
		t.cancel = nil
		q.mu.Unlock()
	}()

	q.transition(t, StateRunning, "")

	var lastErr error
	for try := 1; try <= q.opt.MaxAttempts; try++ {
		q.bumpAttempt(t)
		lastErr = q.fetch(ctx, t)
		if lastErr == nil {
			break
		}
		if ctx.Err() != nil {
			break // 暂停或取消，不是失败
		}
		if !retryable(lastErr) || try == q.opt.MaxAttempts {
			break
		}
		if err := sleepCtx(ctx, q.opt.Backoff(try)); err != nil {
			lastErr = err
			break
		}
	}

	if ctx.Err() != nil {
		q.finishInterrupted(t)
		return
	}
	if lastErr != nil {
		q.transition(t, StateFailed, lastErr.Error())
		q.emitProgress(t)
		return
	}
	if err := q.verifyAndPublish(ctx, t); err != nil {
		if ctx.Err() != nil {
			q.finishInterrupted(t)
			return
		}
		q.transition(t, StateFailed, err.Error())
		q.emitProgress(t)
		return
	}
	q.transition(t, StateDone, "")
	// 收尾必须补一次进度回调：进度回调是节流的，下载很快时可能一次都没发过，
	// 界面就会停在"刚入队"的样子，直到下一次轮询。
	q.emitProgress(t)
}

// emitProgress 绕过节流发一次进度快照，用于终态收尾。
func (q *Queue) emitProgress(t *taskState) {
	if q.opt.OnProgress == nil {
		return
	}
	q.mu.Lock()
	snap := q.taskFrom(t)
	q.mu.Unlock()
	q.opt.OnProgress(snap)
}

// bumpAttempt 记一次尝试。次数用于界面解释"为什么重试了这么多次"。
func (q *Queue) bumpAttempt(t *taskState) {
	q.mu.Lock()
	t.row.Attempts++
	attempts := t.row.Attempts
	id := t.row.ID
	t.row.UpdatedAt = q.now().UTC().Format(time.RFC3339)
	q.mu.Unlock()
	_ = q.repo.SetDownloadState(id, string(StateRunning), "", attempts)
}

// finishInterrupted 处理被中断的运行：暂停、取消、或应用退出。
func (q *Queue) finishInterrupted(t *taskState) {
	q.mu.Lock()
	paused, aborted, shutdown := t.pause, t.abort, t.shutdown
	id := t.row.ID
	q.mu.Unlock()

	switch {
	case aborted:
		q.finishCancel(t)
	case paused:
		n := fileSizeOrZero(q.partPath(t.row))
		q.mu.Lock()
		t.row.ReceivedBytes = n
		q.mu.Unlock()
		_ = q.repo.UpdateDownloadProgress(id, n)
		q.transition(t, StatePaused, "")
	case shutdown:
		// 应用正在退出，不是用户的暂停：下次启动应当接着下。
		n := fileSizeOrZero(q.partPath(t.row))
		q.mu.Lock()
		t.row.ReceivedBytes = n
		q.mu.Unlock()
		_ = q.repo.UpdateDownloadProgress(id, n)
		q.transition(t, StateQueued, "")
	default:
		// 没有明确原因的中断（例如上层 unexported 的取消），
		// 按暂停处理：保留字节，让用户决定下一步。
		n := fileSizeOrZero(q.partPath(t.row))
		q.mu.Lock()
		t.row.ReceivedBytes = n
		q.mu.Unlock()
		_ = q.repo.UpdateDownloadProgress(id, n)
		q.transition(t, StatePaused, "")
	}
}

// finishCancel 结束一个任务并清掉全部中间产物。
func (q *Queue) finishCancel(t *taskState) {
	id := t.row.ID
	_ = os.RemoveAll(q.taskDir(id))
	q.mu.Lock()
	t.row.ReceivedBytes = 0
	t.row.VerifyState = verifyNone
	q.mu.Unlock()
	_ = q.repo.UpdateDownloadProgress(id, 0)
	_ = q.repo.SetDownloadVerify(id, verifyNone)
	q.transition(t, StateCancelled, "")
}

// fetch 从断点继续下载，必要时从头重来。
func (q *Queue) fetch(ctx context.Context, t *taskState) error {
	part := q.partPath(t.row)
	if err := os.MkdirAll(filepath.Dir(part), 0o700); err != nil {
		return permanent(fmt.Errorf("创建下载暂存目录失败: %w", err))
	}
	offset := fileSizeOrZero(part)
	if offset > q.maxAsset() {
		_ = os.Remove(part)
		offset = 0
	}

	// 最多两次：第一次可能被服务端拒绝续传（200/416），第二次从零请求。
	for attempt := 1; attempt <= 2; attempt++ {
		err := q.fetchOnce(ctx, t, part, &offset)
		if errors.Is(err, errRangeRejected) {
			_ = os.Remove(part)
			offset = 0
			q.setProgress(t, 0, 0)
			continue
		}
		return err
	}
	return permanent(fmt.Errorf("服务端连续拒绝续传请求"))
}

// fetchOnce 发一次请求并把响应体写进暂存文件。
//
// offset 既是输入也是输出：服务端忽略 Range 时它会被归零，
// 调用方据此知道"这次写的是整份内容"。
func (q *Queue) fetchOnce(ctx context.Context, t *taskState, part string, offset *int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.row.URL, nil)
	if err != nil {
		return permanent(err)
	}
	req.Header.Set("User-Agent", userAgentPrefix)
	if *offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", *offset))
		// If-Range 声明"我这份前缀属于哪个版本"。服务端换了内容就回 200 整份，
		// 避免把两个版本拼成一个文件——那样只能靠 SHA256 事后发现。
		if v := ifRange(t.row); v != "" {
			req.Header.Set("If-Range", v)
		}
	}

	resp, err := q.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		return temporary(fmt.Errorf("请求失败: %w", err))
	}
	defer resp.Body.Close()

	var total int64
	appendMode := false
	switch {
	case resp.StatusCode == http.StatusPartialContent:
		start, tot, perr := parseContentRange(resp.Header.Get("Content-Range"))
		if perr != nil {
			return permanent(perr)
		}
		if start != *offset {
			// 服务端给的范围不是我们要的起点，拼起来就是错的内容
			return errRangeRejected
		}
		appendMode, total = true, tot
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		return errRangeRejected
	case resp.StatusCode == http.StatusOK:
		// 服务端不支持 Range，或内容已变：整份重来（不是错误）
		*offset = 0
		total = resp.ContentLength
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return temporary(fmt.Errorf("服务端返回 HTTP %d", resp.StatusCode))
	default:
		return permanent(fmt.Errorf("下载失败：HTTP %d", resp.StatusCode))
	}

	if total > q.maxAsset() {
		return permanent(fmt.Errorf(
			"资产声明大小 %d 字节，超过上限 %d 字节，拒绝下载", total, q.maxAsset()))
	}

	// 续传元数据在**响应头到达时**就落库，不等下载完。
	// 这两项描述的是服务端当前内容，与本次是否下完无关；等到复制结束再写，
	// 一次中途暂停/退出就会把它们丢掉，下次续传只能盲发 Range——
	// 服务端换了包就会拼出两个版本的混合体。
	etag := resp.Header.Get("ETag")
	lastMod := resp.Header.Get("Last-Modified")
	_ = q.repo.SetDownloadRemote(t.row.ID, total, etag, lastMod)
	q.mu.Lock()
	if etag != "" {
		t.row.ETag = etag
	}
	if lastMod != "" {
		t.row.LastModified = lastMod
	}
	if total > t.row.SizeBytes {
		t.row.SizeBytes = total
	}
	q.mu.Unlock()

	flag := os.O_CREATE | os.O_WRONLY
	if appendMode {
		flag |= os.O_APPEND
	} else {
		flag |= os.O_TRUNC
	}
	f, err := os.OpenFile(part, flag, 0o600)
	if err != nil {
		return permanent(fmt.Errorf("打开暂存文件失败: %w", err))
	}
	defer f.Close()

	written := int64(0)
	if appendMode {
		written = *offset
	}
	limit := q.maxAsset() - written
	if limit < 0 {
		return permanent(fmt.Errorf("暂存文件已超过大小上限"))
	}

	pw := &progressWriter{q: q, t: t, total: total, written: written}
	// 多读 1 字节：服务端不声明大小时，只有这样才能发现超限。
	if _, err := io.Copy(io.MultiWriter(f, pw), io.LimitReader(resp.Body, limit+1)); err != nil {
		if ctx.Err() != nil {
			return err
		}
		return temporary(fmt.Errorf("下载中断: %w", err))
	}
	got := pw.written

	if got > q.maxAsset() {
		_ = os.Remove(part)
		return permanent(fmt.Errorf("资产超过 %d 字节上限，已丢弃", q.maxAsset()))
	}
	if total > 0 && got != total {
		return temporary(fmt.Errorf("下载不完整：声明 %d 字节，实际 %d 字节", total, got))
	}
	if err := f.Sync(); err != nil {
		return permanent(fmt.Errorf("写入暂存文件失败: %w", err))
	}

	// 续传元数据已经在响应头到达时写过（见上面），这里不再重复写。

	*offset = got
	q.setProgress(t, got, total)
	return nil
}

// setProgress 更新内存进度、按节流落库，并在节流窗口外回调界面。
func (q *Queue) setProgress(t *taskState, received, total int64) {
	now := q.now()

	q.mu.Lock()
	t.row.ReceivedBytes = received
	if total > 0 && total > t.row.SizeBytes {
		t.row.SizeBytes = total
	}
	if t.lastSample.IsZero() {
		t.lastSample, t.lastSampleBytes = now, received
	} else if dt := now.Sub(t.lastSample); dt >= sampleInterval {
		if delta := received - t.lastSampleBytes; delta >= 0 {
			t.speed = int64(float64(delta) / dt.Seconds())
		}
		t.lastSample, t.lastSampleBytes = now, received
	}

	tooSoon := !t.lastCallback.IsZero() && now.Sub(t.lastCallback) < q.opt.ProgressInterval
	if !tooSoon {
		t.lastCallback = now
	}
	needPersist := t.lastPersist.IsZero() || now.Sub(t.lastPersist) >= persistInterval
	if needPersist {
		t.lastPersist = now
	}
	id := t.row.ID
	snap := q.taskFrom(t)
	q.mu.Unlock()

	if needPersist {
		_ = q.repo.UpdateDownloadProgress(id, received)
	}
	if !tooSoon && q.opt.OnProgress != nil {
		q.opt.OnProgress(snap)
	}
}

// verifyAndPublish 全量重读暂存文件做 SHA256，通过后才放到最终路径。
//
// **全量重读而不是边下边算**：断点续传跨进程时，前半段的哈希值不在本进程里，
// 只有重新读一遍才能覆盖整份文件。代价是一次磁盘读，换来"任何入口拿到的
// 已完成文件都是校验过的"。
func (q *Queue) verifyAndPublish(ctx context.Context, t *taskState) error {
	id := t.row.ID
	part := q.partPath(t.row)

	q.transition(t, StateVerifying, "")
	_ = q.repo.SetDownloadVerify(id, verifyPending)
	q.mu.Lock()
	t.row.VerifyState = verifyPending
	q.mu.Unlock()

	sum, err := hashFile(ctx, part)
	if err != nil {
		return fmt.Errorf("读取下载内容失败: %w", err)
	}

	want := strings.ToLower(t.row.ExpectedSHA256)
	if !strings.EqualFold(sum, want) {
		// 丢弃：校验失败的内容不留在任何路径上，连 .part 也不留，
		// 否则下次续传会拿一段错的内容去拼。
		_ = os.Remove(part)
		_ = q.repo.SetDownloadVerify(id, verifyMismatch)
		_ = q.repo.UpdateDownloadProgress(id, 0)
		q.mu.Lock()
		t.row.VerifyState = verifyMismatch
		t.row.ReceivedBytes = 0
		q.mu.Unlock()
		return fmt.Errorf("SHA256 校验失败：期望 %s，实际 %s；已丢弃下载内容", want, sum)
	}

	_ = q.repo.SetDownloadVerify(id, verifyOK)
	q.mu.Lock()
	t.row.VerifyState = verifyOK
	q.mu.Unlock()

	// 校验通过后把最终字节数落库：进度写入是节流的，短任务可能一次都没写过，
	// 不补这一笔就会出现"状态 done、进度却停在中途"的记录。
	received := fileSizeOrZero(part)
	_ = q.repo.UpdateDownloadProgress(id, received)
	q.mu.Lock()
	t.row.ReceivedBytes = received
	if received > t.row.SizeBytes {
		t.row.SizeBytes = received
	}
	q.mu.Unlock()

	if err := publishFile(part, t.row.DestPath); err != nil {
		return fmt.Errorf("放到目标位置失败: %w", err)
	}
	// 只剩空壳了，删掉整个任务目录，避免 downloads\ 越积越多。
	_ = os.RemoveAll(q.taskDir(id))
	return nil
}

// ---------------------------------------------------------------- 辅助

type progressWriter struct {
	q       *Queue
	t       *taskState
	total   int64
	written int64
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.written += int64(len(p))
	w.q.setProgress(w.t, w.written, w.total)
	return len(p), nil
}

// hashFile 计算整个文件的 SHA256，并在读块之间检查 ctx。
func hashFile(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	buf := make([]byte, verifyChunk)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, rerr := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// fileMatches 报告 path 是否是一份与 want 一致的完整文件。
//
// 用于重启恢复：上次可能已经把文件放到位却没来得及写状态。
func fileMatches(path, want string) (bool, error) {
	st, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	if st.IsDir() || st.Size() > MaxAssetBytes {
		return false, nil
	}
	sum, err := hashFile(context.Background(), path)
	if err != nil {
		return false, err
	}
	return strings.EqualFold(sum, want), nil
}

// publishFile 把校验通过的暂存文件放到最终路径。
//
// 最终路径上出现的永远是完整文件：
//   - 同卷：一次改名，原子
//   - 跨卷（AppData 与目标盘不同）：先复制到目标目录的隐藏临时名，再改名
func publishFile(src, dest string) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Rename(src, dest); err == nil {
		return nil
	}
	tmp := filepath.Join(dir,
		"."+filepath.Base(dest)+".incoming-"+strconv.FormatInt(time.Now().UnixNano(), 10))
	if err := copyFile(src, tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Remove(src)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// parseContentRange 解析 "bytes 100-199/12345"。总长为 "*" 时返回 0。
func parseContentRange(h string) (start, total int64, err error) {
	h = strings.TrimSpace(h)
	const prefix = "bytes "
	if !strings.HasPrefix(h, prefix) {
		return 0, 0, fmt.Errorf("服务端 Content-Range 格式不认识: %q", h)
	}
	rest := strings.TrimPrefix(h, prefix)
	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		return 0, 0, fmt.Errorf("服务端 Content-Range 缺少总长: %q", h)
	}
	rangePart, totalPart := rest[:slash], rest[slash+1:]
	dash := strings.IndexByte(rangePart, '-')
	if dash <= 0 {
		return 0, 0, fmt.Errorf("服务端 Content-Range 缺少区间: %q", h)
	}
	start, err = strconv.ParseInt(rangePart[:dash], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("服务端 Content-Range 起点不是数字: %q", h)
	}
	if totalPart == "*" {
		return start, 0, nil
	}
	total, err = strconv.ParseInt(totalPart, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("服务端 Content-Range 总长不是数字: %q", h)
	}
	return start, total, nil
}

// ifRange 给出 If-Range 的取值：优先 ETag，其次 Last-Modified。
func ifRange(row store.Download) string {
	if strings.TrimSpace(row.ETag) != "" {
		return row.ETag
	}
	return strings.TrimSpace(row.LastModified)
}

func fileSizeOrZero(path string) int64 {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return 0
	}
	return st.Size()
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
