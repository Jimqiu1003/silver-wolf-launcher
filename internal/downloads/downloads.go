// Package downloads 是下载队列：并发上限、断点续传、暂停/恢复/取消/重试、
// 进度与速度、SHA256 校验，以及应用重启后的状态恢复。
//
// # 边界（全部照抄既有约定，不自己发明）
//
//   - 出网一律直连：client 来自 netenv.Direct()，Proxy 为 nil（ADR-011）
//   - 暂存目录 %AppData%\SilverWolfLauncher\downloads\<taskID>\（ADR-008）
//   - 单资产 256 MiB、解压后 512 MiB，与 internal/update 同口径
//   - expected_sha256 是 NOT NULL：没有摘要不允许开始（沿用 R6）
//   - 未校验完成的文件永远不会出现在最终路径上：先叫 <名字>.part，
//     校验通过后才改名放到 dest
//
// # 不做的事
//
// 解压、安装、替换可执行文件属于安装事务（U5-3），不在本包。
package downloads

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"net/http"

	"silver-wolf-launcher/internal/netenv"
	"silver-wolf-launcher/internal/store"
)

// 产品常量。
//
// 两个上限与 internal/update 保持同一口径：那边的常量不导出，
// 所以这里各写一份并在测试里断言数值相同（TestSizeLimitsMatchUpdate）。
// 口径一旦分叉，就会出现"更新包能下、组件包不能下"这种说不清的行为。
const (
	// MaxAssetBytes 是单个资产的大小上限。
	MaxAssetBytes = 256 << 20 // 256 MiB
	// MaxExtractedBytes 是解压后的大小上限。
	// 本包不解压；常量在此导出是为了让安装事务与下载共用同一个数字。
	MaxExtractedBytes = 512 << 20 // 512 MiB

	// DefaultConcurrency 是默认并发上限。
	DefaultConcurrency = 2
	// MaxConcurrency 是并发上限的硬顶。
	// 再高只会把带宽切成更多份，进度反而更难读，且让"取消"变慢。
	MaxConcurrency = 8

	// DefaultMaxAttempts 是单次运行的自动重试上限（不含用户手动重试）。
	DefaultMaxAttempts = 3
)

// 内部节奏。进度回调给界面，落库给重启恢复：两者需要的频率不同，
// 每收 32 KiB 一块就写一次数据库会让 WAL 疯狂增长。
const (
	sampleInterval   = 500 * time.Millisecond // 速度采样窗口
	callbackInterval = 200 * time.Millisecond // 进度回调最小间隔
	persistInterval  = 1 * time.Second        // 进度落库最小间隔
	verifyChunk      = 64 << 10
)

// 领域错误。调用方用 errors.Is 判定，不要比对字符串。
var (
	ErrNotFound = errors.New("下载任务不存在")
	ErrInvalid  = errors.New("下载参数不合法")
	ErrState    = errors.New("当前状态不允许这个操作")
)

// 校验状态的取值，与 store 包常量逐字一致。
//
// 不在这里重新定义字符串：两处字面量一旦分叉，
// 界面读到的 verify_state 就会与恢复逻辑的判断对不上。
const (
	verifyNone     = store.VerifyNone
	verifyPending  = store.VerifyPending
	verifyOK       = store.VerifyOK
	verifyMismatch = store.VerifyMismatch
)

// State 是下载任务的状态。
//
// 与 schema 注释里的 queued/running/paused/verifying/done/failed 一致，
// 另外多一个 cancelled：取消与失败是两件事——失败要重试，取消是用户结束它。
type State string

const (
	StateQueued    State = "queued"
	StateRunning   State = "running"
	StatePaused    State = "paused"
	StateVerifying State = "verifying"
	StateDone      State = "done"
	StateFailed    State = "failed"
	StateCancelled State = "cancelled"
)

// Terminal 报告该状态是否已经结束（不会再自己动）。
func (s State) Terminal() bool {
	return s == StateDone || s == StateFailed || s == StateCancelled
}

// Valid 报告该状态是否是本包认识的状态。
func (s State) Valid() bool {
	switch s {
	case StateQueued, StateRunning, StatePaused, StateVerifying,
		StateDone, StateFailed, StateCancelled:
		return true
	}
	return false
}

// Spec 是一次入队请求。
type Spec struct {
	URL       string
	AssetName string // 落盘文件名，不能带路径分隔符
	SHA256    string // 64 位十六进制，必填
	DestDir   string // 空 = 下载根目录
	GameID    string // 可选，仅用于归因
}

// Task 是任务的只读快照。界面读它，不读数据库。
type Task struct {
	ID             string
	GameID         string
	URL            string
	AssetName      string
	DestPath       string
	ExpectedSHA256 string
	State          State
	SizeBytes      int64 // 0 = 服务端未声明
	ReceivedBytes  int64
	SpeedBps       int64 // 仅 running 时有意义
	Attempts       int
	LastError      string
	VerifyState    string // "" / pending / ok / mismatch
	CreatedAt      string
	UpdatedAt      string
}

// Event 是一次状态迁移。应用层用它写操作历史，界面用它做增量提示。
type Event struct {
	TaskID string
	From   State
	To     State
	Task   Task
}

// Options 是队列的可调参数。零值即生产默认。
type Options struct {
	// Concurrency 并发上限，默认 2，夹在 1..MaxConcurrency。
	Concurrency int
	// MaxAttempts 单次运行的自动重试次数，默认 3。
	MaxAttempts int
	// MaxAssetBytes 单个资产上限，默认 MaxAssetBytes。
	MaxAssetBytes int64
	// Client 出网 client。为空时用 netenv.Direct()（ADR-011）。
	Client *http.Client
	// Backoff 第 n 次重试前的等待，n 从 1 开始。
	Backoff func(attempt int) time.Duration
	// ProgressInterval 进度回调最小间隔，默认 200ms。
	ProgressInterval time.Duration
	// OnProgress 进度回调。必须在返回前返回——它在下载协程里同步调用。
	OnProgress func(Task)
	// OnEvent 状态迁移回调。同样同步调用，且**不会**在持有队列锁时调用。
	OnEvent func(Event)
	// Now 便于测试注入时钟，默认 time.Now。
	Now func() time.Time
}

// Queue 是下载队列。并发安全，可被界面多路调用。
type Queue struct {
	repo *store.Repository
	root string
	opt  Options

	client *http.Client
	sem    chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu     sync.Mutex
	tasks  map[string]*taskState
	seq    int64
	closed bool
}

// taskState 是一个任务的运行态，全部字段由 Queue.mu 保护。
type taskState struct {
	row store.Download

	// seq 是本进程内的入队序号，只用于排序。
	// 数据库时间戳是秒级精度，同一秒内入队的任务靠它才能稳定排序。
	seq int64

	cancel   context.CancelFunc // 当前这次运行的取消函数
	pause    bool               // 用户点了暂停
	abort    bool               // 用户点了取消
	shutdown bool               // 本次取消来自 Close（下次启动要继续）

	speed           int64
	lastSample      time.Time
	lastSampleBytes int64
	lastCallback    time.Time
	lastPersist     time.Time
}

// Open 打开队列。root 是暂存根目录（%AppData%\SilverWolfLauncher\downloads）。
//
// 只做目录与参数准备，不碰数据库里的任务：恢复是显式的 Recover()，
// 这样调用方能在"恢复之前"决定要不要恢复（例如 CLI 只读场景）。
func Open(repo *store.Repository, root string, opt Options) (*Queue, error) {
	if repo == nil {
		return nil, fmt.Errorf("%w: 下载队列需要数据库仓储", ErrInvalid)
	}
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("%w: 下载根目录不能为空", ErrInvalid)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("下载根目录无效: %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("创建下载目录失败: %w", err)
	}

	if opt.Concurrency <= 0 {
		opt.Concurrency = DefaultConcurrency
	}
	if opt.Concurrency > MaxConcurrency {
		opt.Concurrency = MaxConcurrency
	}
	if opt.MaxAttempts <= 0 {
		opt.MaxAttempts = DefaultMaxAttempts
	}
	if opt.MaxAssetBytes <= 0 {
		opt.MaxAssetBytes = MaxAssetBytes
	}
	if opt.ProgressInterval <= 0 {
		opt.ProgressInterval = callbackInterval
	}
	if opt.Backoff == nil {
		opt.Backoff = defaultBackoff
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	client := opt.Client
	if client == nil {
		client = defaultClient()
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &Queue{
		repo:   repo,
		root:   abs,
		opt:    opt,
		client: client,
		sem:    make(chan struct{}, opt.Concurrency),
		ctx:    ctx,
		cancel: cancel,
		tasks:  map[string]*taskState{},
	}, nil
}

// defaultClient 返回下载专用的直连 client。
//
// Transport 仍然来自 netenv.Direct()——仓库里只有那一个构造点（ADR-011）。
// 但下载**不能有总超时**：30 秒的总超时会截断调用方给的长上下文，
// 于是任何稍大的包必然失败（R6-05 的原始缺陷）。Direct() 每次返回新对象，
// 因此把 Timeout 归零是安全的，且不产生第二份 Transport。
func defaultClient() *http.Client {
	c := netenv.Direct()
	c.Timeout = 0
	return c
}

// defaultBackoff 是指数退避：1s、2s、4s，封顶 8s。
func defaultBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := time.Second << uint(attempt-1)
	if d > 8*time.Second {
		d = 8 * time.Second
	}
	return d
}

// Concurrency 返回生效的并发上限。
func (q *Queue) Concurrency() int { return q.opt.Concurrency }

// Root 返回暂存根目录。
func (q *Queue) Root() string { return q.root }

// Enqueue 入队一个新任务，返回任务 ID。
//
// 参数在写库之前全部校验：没有 SHA256 的任务不允许存在，
// 因为"下完了却无法判断对不对"比"下不了"更糟。
func (q *Queue) Enqueue(spec Spec) (string, error) {
	if err := spec.validate(); err != nil {
		return "", err
	}
	q.mu.Lock()
	closed := q.closed
	q.mu.Unlock()
	if closed {
		return "", fmt.Errorf("%w: 队列已关闭", ErrState)
	}

	destDir := spec.DestDir
	if strings.TrimSpace(destDir) == "" {
		destDir = q.root
	}
	destDir, err := filepath.Abs(destDir)
	if err != nil {
		return "", fmt.Errorf("%w: 目标目录无效: %v", ErrInvalid, err)
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return "", fmt.Errorf("创建目标目录失败: %w", err)
	}

	id := newID()
	now := q.now().UTC().Format(time.RFC3339)
	row := store.Download{
		ID:             id,
		GameID:         spec.GameID,
		URL:            spec.URL,
		AssetName:      spec.AssetName,
		DestPath:       filepath.Join(destDir, spec.AssetName),
		ExpectedSHA256: strings.ToLower(spec.SHA256),
		State:          string(StateQueued),
		VerifyState:    store.VerifyNone,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	// 先建任务目录再写库：反过来的话，写库成功但建目录失败会留下
	// 一条永远无法执行的任务，而恢复时它会被当成"该继续的"。
	if err := os.MkdirAll(q.taskDir(id), 0o700); err != nil {
		return "", fmt.Errorf("创建下载暂存目录失败: %w", err)
	}
	if err := q.repo.InsertDownload(row); err != nil {
		_ = os.RemoveAll(q.taskDir(id))
		return "", err
	}

	t := &taskState{row: row}
	q.mu.Lock()
	q.seq++
	t.seq = q.seq
	q.tasks[id] = t
	q.mu.Unlock()
	q.launch(t)
	return id, nil
}

// Get 返回单个任务快照。
func (q *Queue) Get(id string) (Task, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	t, ok := q.tasks[id]
	if !ok {
		return Task{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return q.taskFrom(t), nil
}

// Tasks 返回全部任务快照，按创建时间正序（先入队的在前，与队列直觉一致）。
func (q *Queue) Tasks() []Task {
	q.mu.Lock()
	states := make([]*taskState, 0, len(q.tasks))
	for _, t := range q.tasks {
		states = append(states, t)
	}
	sort.Slice(states, func(i, j int) bool {
		if states[i].row.CreatedAt != states[j].row.CreatedAt {
			return states[i].row.CreatedAt < states[j].row.CreatedAt
		}
		return states[i].seq < states[j].seq
	})
	out := make([]Task, 0, len(states))
	for _, t := range states {
		out = append(out, q.taskFrom(t))
	}
	q.mu.Unlock()
	return out
}

// Pause 暂停任务：排队中直接置暂停，下载中则中断并保留已下载字节。
func (q *Queue) Pause(id string) error {
	q.mu.Lock()
	t, ok := q.tasks[id]
	if !ok {
		q.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	switch State(t.row.State) {
	case StateRunning:
		t.pause = true
		if t.cancel != nil {
			t.cancel()
		}
		q.mu.Unlock()
		return nil
	case StateQueued:
		q.mu.Unlock()
		q.transition(t, StatePaused, "")
		return nil
	case StatePaused:
		q.mu.Unlock()
		return nil // 幂等：重复点暂停不是错误
	default:
		st := t.row.State
		q.mu.Unlock()
		return fmt.Errorf("%w: 任务处于 %s，不能暂停", ErrState, st)
	}
}

// Resume 恢复一个已暂停的任务。已下载的字节保留，从断点继续。
func (q *Queue) Resume(id string) error {
	q.mu.Lock()
	t, ok := q.tasks[id]
	if !ok {
		q.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	state := State(t.row.State)
	if state != StatePaused {
		q.mu.Unlock()
		return fmt.Errorf("%w: 任务处于 %s，不能恢复", ErrState, state)
	}
	q.mu.Unlock()

	q.transition(t, StateQueued, "")
	q.launch(t)
	return nil
}

// Cancel 取消任务：中断下载并删除暂存文件，不留半成品。
func (q *Queue) Cancel(id string) error {
	q.mu.Lock()
	t, ok := q.tasks[id]
	if !ok {
		q.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	switch State(t.row.State) {
	case StateRunning, StateVerifying:
		t.abort = true
		if t.cancel != nil {
			t.cancel()
		}
		q.mu.Unlock()
		return nil
	case StateQueued, StatePaused, StateFailed:
		q.mu.Unlock()
		q.finishCancel(t)
		return nil
	case StateCancelled:
		q.mu.Unlock()
		return nil
	default:
		st := t.row.State
		q.mu.Unlock()
		return fmt.Errorf("%w: 任务处于 %s，不能取消", ErrState, st)
	}
}

// Retry 重试一个失败或已取消的任务：丢弃残留，从零开始。
func (q *Queue) Retry(id string) error {
	q.mu.Lock()
	t, ok := q.tasks[id]
	if !ok {
		q.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	state := State(t.row.State)
	if state != StateFailed && state != StateCancelled {
		q.mu.Unlock()
		return fmt.Errorf("%w: 任务处于 %s，不能重试", ErrState, state)
	}
	q.mu.Unlock()

	// 重试是"再来一次"，不是"接着下"：残留的字节可能是上次失败时写坏的。
	_ = os.RemoveAll(q.taskDir(id))
	if err := os.MkdirAll(q.taskDir(id), 0o700); err != nil {
		return fmt.Errorf("重建下载暂存目录失败: %w", err)
	}
	q.mu.Lock()
	t.row.ReceivedBytes = 0
	t.row.Attempts = 0
	t.row.VerifyState = store.VerifyNone
	t.speed = 0
	q.mu.Unlock()
	_ = q.repo.UpdateDownloadProgress(id, 0)
	_ = q.repo.SetDownloadVerify(id, store.VerifyNone)

	q.transition(t, StateQueued, "")
	q.launch(t)
	return nil
}

// Close 停止队列并等待在跑的下载协程退出。
//
// 正在下载的任务会被标成 queued（而不是 paused）：它们的"暂停"不是用户点的，
// 下次启动应当自动接着下。用户手动暂停的任务保持 paused 不变。
func (q *Queue) Close() {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.closed = true
	for _, t := range q.tasks {
		if st := State(t.row.State); st == StateRunning || st == StateVerifying {
			t.shutdown = true
			if t.cancel != nil {
				t.cancel()
			}
		}
	}
	q.mu.Unlock()

	q.cancel()
	q.wg.Wait()
}

// Recovery 描述一次重启恢复的结果，供日志与界面说明。
type Recovery struct {
	// Resumed 保留断点、将继续的任务。
	Resumed []string
	// Restarted 磁盘状态不可信、需要从零重来的任务。
	Restarted []string
	// Finished 磁盘上已有校验通过的成品、直接标记完成的任务。
	Finished []string
	// Paused 用户暂停过的任务（只校正了已下载字节）。
	Paused []string
	// Broken 记录本身不可用的任务（例如资产名被改坏）。
	Broken []string
}

// Recover 读取数据库里未完成的任务，核对磁盘实际文件后决定「继续」还是「重来」。
//
// 三条判据（ADR-008 的验收项：未完成文件不得当成可用）：
//
//  1. 最终路径上已有文件且 SHA256 与记录一致 → 上次是"复制完成但没来得及标完成"，
//     直接标完成，不重复下载。
//  2. 暂存文件存在 → 以**磁盘实际大小**为断点。数据库里的 received_bytes
//     只是展示值；崩溃可能发生在"写完但还没落库"之间。
//     若暂存文件比记录的总大小还大，说明它不是这次任务的内容，丢弃重来。
//  3. 什么都没有 → 从零开始。
//
// 只有校验通过的成品才会出现在 DestPath 上，因此这里不存在
// "把下了一半的文件当成可用"的路径。
func (q *Queue) Recover() (Recovery, error) {
	rows, err := q.repo.ListResumableDownloads()
	if err != nil {
		return Recovery{}, err
	}

	var rec Recovery
	// 行是按 created_at 倒序来的（最新的在前），序号要反过来给，
	// 这样恢复后的任务顺序与用户上次看到的队列顺序一致。
	for i, row := range rows {
		t := &taskState{row: row, seq: int64(len(rows) - i)}
		q.mu.Lock()
		q.tasks[row.ID] = t
		q.mu.Unlock()

		if err := validAssetName(row.AssetName); err != nil {
			rec.Broken = append(rec.Broken, row.ID)
			q.transition(t, StateFailed, "记录里的资产名无法使用: "+err.Error())
			continue
		}

		// 1. 成品已经在位（上次崩在"放好文件"与"写状态"之间）。
		if ok, err := fileMatches(row.DestPath, row.ExpectedSHA256); err == nil && ok {
			received := fileSizeOrZero(row.DestPath)
			q.mu.Lock()
			t.row.ReceivedBytes = received
			if row.SizeBytes == 0 {
				t.row.SizeBytes = received
			}
			t.row.VerifyState = store.VerifyOK
			q.mu.Unlock()
			_ = q.repo.UpdateDownloadProgress(row.ID, received)
			_ = q.repo.SetDownloadVerify(row.ID, store.VerifyOK)
			q.transition(t, StateDone, "")
			_ = os.RemoveAll(q.taskDir(row.ID))
			rec.Finished = append(rec.Finished, row.ID)
			continue
		}

		// 2. 暂存文件：以磁盘实际大小为准。
		part := q.partPath(row)
		n := fileSizeOrZero(part)
		restart := false
		if row.SizeBytes > 0 && n > row.SizeBytes {
			// 比声明的总大小还大，不可能是这次任务的前缀
			restart = true
		}
		if n == 0 {
			// 空文件或不存在都当作"从零开始"，顺手把零字节残骸清掉
			_ = os.Remove(part)
		}
		if restart {
			_ = os.Remove(part)
			n = 0
		}
		q.mu.Lock()
		t.row.ReceivedBytes = n
		t.row.VerifyState = store.VerifyNone
		q.mu.Unlock()
		_ = q.repo.UpdateDownloadProgress(row.ID, n)
		_ = q.repo.SetDownloadVerify(row.ID, store.VerifyNone)

		switch State(row.State) {
		case StatePaused:
			// 用户暂停的任务不自动开始；断点已经校正到磁盘实际值。
			rec.Paused = append(rec.Paused, row.ID)
		default:
			// 「记录说下过、磁盘却没有字节」与「本来就没开始」必须分开报：
			// 前者是异常（文件被人删了/换了盘），后者是正常的排队。
			fromZero := restart || (row.ReceivedBytes > 0 && n == 0)
			if fromZero {
				rec.Restarted = append(rec.Restarted, row.ID)
			} else {
				rec.Resumed = append(rec.Resumed, row.ID)
			}
			q.transition(t, StateQueued, "")
			q.launch(t)
		}
	}
	q.mu.Lock()
	q.seq = int64(len(rows))
	q.mu.Unlock()
	return rec, nil
}

// ---------------------------------------------------------------- 内部

func (q *Queue) now() time.Time { return q.opt.Now() }

func (q *Queue) maxAsset() int64 { return q.opt.MaxAssetBytes }

func (q *Queue) taskDir(id string) string { return filepath.Join(q.root, id) }

// partPath 是暂存文件路径。
//
// 名字里带 .part 后缀且位于任务独立目录内：既不会与最终文件同名，
// 也不会被别的任务覆盖。重启后它就是断点的唯一依据。
func (q *Queue) partPath(row store.Download) string {
	return filepath.Join(q.root, row.ID, filepath.Base(row.AssetName)+".part")
}

func (q *Queue) taskFrom(t *taskState) Task {
	return Task{
		ID:             t.row.ID,
		GameID:         t.row.GameID,
		URL:            t.row.URL,
		AssetName:      t.row.AssetName,
		DestPath:       t.row.DestPath,
		ExpectedSHA256: t.row.ExpectedSHA256,
		State:          State(t.row.State),
		SizeBytes:      t.row.SizeBytes,
		ReceivedBytes:  t.row.ReceivedBytes,
		SpeedBps:       t.speed,
		Attempts:       t.row.Attempts,
		LastError:      t.row.LastError,
		VerifyState:    t.row.VerifyState,
		CreatedAt:      t.row.CreatedAt,
		UpdatedAt:      t.row.UpdatedAt,
	}
}

// transition 落地一次状态迁移：先改内存、再写库、最后回调。
//
// 回调在锁外调用：OnEvent 会去写操作历史（另一次数据库写入），
// 在锁内做那件事会把下载协程和无害的界面读取串成一条链。
func (q *Queue) transition(t *taskState, to State, lastErr string) {
	q.mu.Lock()
	from := State(t.row.State)
	if from == to && t.row.LastError == lastErr {
		q.mu.Unlock()
		return
	}
	t.row.State = string(to)
	t.row.LastError = lastErr
	t.row.UpdatedAt = q.now().UTC().Format(time.RFC3339)
	if to != StateRunning {
		t.speed = 0
	}
	id := t.row.ID
	attempts := t.row.Attempts
	snap := q.taskFrom(t)
	q.mu.Unlock()

	_ = q.repo.SetDownloadState(id, string(to), lastErr, attempts)
	if q.opt.OnEvent != nil && from != to {
		q.opt.OnEvent(Event{TaskID: id, From: from, To: to, Task: snap})
	}
}

func (q *Queue) launch(t *taskState) {
	// 关闭之后不再启动新的协程：wg.Add 与 Close 里的 wg.Wait 并发是
	// WaitGroup 的经典误用（计数从 0 开始加会直接 panic）。closed 与 Add
	// 在同一把锁里判定，因此 Close 置位之后不可能再有 Add。
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.wg.Add(1)
	q.mu.Unlock()

	go func() {
		defer q.wg.Done()
		select {
		case q.sem <- struct{}{}:
		case <-q.ctx.Done():
			return
		}
		defer func() { <-q.sem }()
		q.run(t)
	}()
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("dl-%d", time.Now().UnixNano())
	}
	return "dl-" + hex.EncodeToString(b[:])
}

func (s Spec) validate() error {
	if err := validURL(s.URL); err != nil {
		return err
	}
	if err := validAssetName(s.AssetName); err != nil {
		return err
	}
	if err := validSHA256(s.SHA256); err != nil {
		return err
	}
	return nil
}

func validURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("%w: 地址无法解析: %v", ErrInvalid, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%w: 只支持 http/https，收到 %q", ErrInvalid, u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("%w: 地址缺少主机名", ErrInvalid)
	}
	return nil
}

// validAssetName 拒绝任何能逃出任务目录的名字。
//
// 资产名来自上游清单（GitHub release 的文件名），属于外部输入；
// 直接用它拼路径就会出现 ..\..\ 之类的越界写。
func validAssetName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: 资产名不能为空", ErrInvalid)
	}
	if name != filepath.Base(name) || strings.ContainsAny(name, `/\:`) {
		return fmt.Errorf("%w: 资产名不能包含路径分隔符: %q", ErrInvalid, name)
	}
	if name == "." || name == ".." {
		return fmt.Errorf("%w: 资产名不能是 %q", ErrInvalid, name)
	}
	return nil
}

func validSHA256(sum string) error {
	sum = strings.TrimSpace(sum)
	if len(sum) != 64 {
		return fmt.Errorf("%w: SHA256 应为 64 位十六进制，收到 %d 位", ErrInvalid, len(sum))
	}
	if _, err := hex.DecodeString(sum); err != nil {
		return fmt.Errorf("%w: SHA256 不是合法十六进制", ErrInvalid)
	}
	return nil
}
