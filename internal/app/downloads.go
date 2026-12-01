package app

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/downloads"
	"silver-wolf-launcher/internal/store"
	"silver-wolf-launcher/internal/uiview"
)

// 「下载与任务」中心的后端入口（U5）。
//
// 这一层只做三件事：把队列的 Task 翻成 uiview 的四态视图、把用户的点击
// 转成队列调用、把任务状态变化写进操作历史。真正的下载逻辑在 internal/downloads。
//
// 数据库连接在这里第一次打开：0.9.0 之前 U2 的迁移入口只在 CLI 用过，
// 界面进程从不碰 launcher.db。下载队列要求"重启后恢复"，所以它必须接上。
// 打开失败不阻止界面启动——视图会如实显示"下载队列不可用"与原因，
// 而不是让整个程序起不来（拿不到下载能力 ≠ 拿不到启动器）。

// settingDownloadConcurrency 是并发上限的配置键。
//
// 放 settings 表而不是 silverwolf.json：并发上限是运行时参数，
// 改它不需要重启，也不该和游戏路径这类"配置"混在一份 JSON 里。
const settingDownloadConcurrency = "downloads.concurrency"

// activityLimit 是界面一次读取的操作历史条数。
const activityLimit = 200

// 两个注入点，只给测试把数据库与数据目录指到临时目录用。
//
// 生产路径没有开关、没有环境变量：这两个变量的默认值就是唯一实现，
// 测试里替换它们是为了不碰用户真实的 %AppData%。
var (
	openDownloadsStore = store.OpenDefault
	launcherDataDir    = config.Dir
)

// ServiceStartup 在窗口出现之前打开下载队列并恢复上次的任务。
//
// 返回 nil 永远是正确选择：这里的失败（数据库打不开、目录不可写）
// 只影响下载功能，不应把整个启动器变成启动失败。
// Wails 会把非 nil 的返回值当成启动中止。
func (l *Launcher) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	if _, err := l.downloadsQueue(); err != nil {
		log.Printf("下载队列不可用（界面会显示原因）: %v", err)
	}
	return nil
}

// ServiceShutdown 在退出时停止队列。
//
// 正在下载的任务会被标成 queued 并保留已下载字节，下次启动由 Recover 接着下；
// 用户手动暂停的任务保持 paused。
func (l *Launcher) ServiceShutdown() error {
	l.dlMu.Lock()
	q := l.dl
	l.dlMu.Unlock()
	if q != nil {
		q.Close()
	}
	return nil
}

// Downloads 返回下载队列的视图。
func (l *Launcher) Downloads() uiview.DownloadsView {
	q, err := l.downloadsQueue()
	if err != nil {
		return uiview.DownloadsView{Field: uiview.NewError[uiview.DownloadsData](
			"下载队列不可用: " + err.Error())}
	}

	tasks := q.Tasks()
	inputs := make([]uiview.DownloadInput, 0, len(tasks))
	for _, t := range tasks {
		inputs = append(inputs, uiview.DownloadInput{
			ID:            t.ID,
			GameID:        t.GameID,
			AssetName:     t.AssetName,
			URL:           t.URL,
			DestPath:      t.DestPath,
			State:         string(t.State),
			VerifyState:   t.VerifyState,
			ReceivedBytes: t.ReceivedBytes,
			TotalBytes:    t.SizeBytes,
			SpeedBps:      t.SpeedBps,
			Attempts:      t.Attempts,
			Error:         t.LastError,
			CreatedAt:     t.CreatedAt,
			UpdatedAt:     t.UpdatedAt,
		})
	}

	view := uiview.BuildDownloads(inputs)
	if view.State == uiview.OK {
		view.Value.Concurrency = q.Concurrency()
	}
	return view
}

// EnqueueDownload 入队一次下载，返回任务 ID。
//
// sha256 必填且必须是 64 位十六进制：没有摘要的下载在完成时无法判断对错，
// 那是"看起来成功了"的失败。这条约束在 store 层也有（NOT NULL）。
func (l *Launcher) EnqueueDownload(url, assetName, sha256, destDir string) (string, error) {
	q, err := l.downloadsQueue()
	if err != nil {
		return "", fmt.Errorf("下载队列不可用: %w", err)
	}
	return q.Enqueue(downloads.Spec{
		URL:       url,
		AssetName: assetName,
		SHA256:    sha256,
		DestDir:   strings.TrimSpace(destDir),
	})
}

// PauseDownload 暂停一个任务。
func (l *Launcher) PauseDownload(id string) error {
	q, err := l.downloadsQueue()
	if err != nil {
		return fmt.Errorf("下载队列不可用: %w", err)
	}
	return q.Pause(id)
}

// ResumeDownload 从断点继续一个已暂停的任务。
func (l *Launcher) ResumeDownload(id string) error {
	q, err := l.downloadsQueue()
	if err != nil {
		return fmt.Errorf("下载队列不可用: %w", err)
	}
	return q.Resume(id)
}

// CancelDownload 取消一个任务并删除暂存文件。
func (l *Launcher) CancelDownload(id string) error {
	q, err := l.downloadsQueue()
	if err != nil {
		return fmt.Errorf("下载队列不可用: %w", err)
	}
	return q.Cancel(id)
}

// RetryDownload 重试一个失败或已取消的任务（从零开始）。
func (l *Launcher) RetryDownload(id string) error {
	q, err := l.downloadsQueue()
	if err != nil {
		return fmt.Errorf("下载队列不可用: %w", err)
	}
	return q.Retry(id)
}

// Activity 返回最近的操作历史（按时间倒序）。
func (l *Launcher) Activity() uiview.ActivityView {
	repo, err := l.database()
	if err != nil {
		return uiview.ActivityView{Field: uiview.NewError[[]uiview.ActivityEntry](
			"读取操作历史失败: " + err.Error())}
	}
	ops, err := repo.ListOperations(activityLimit)
	if err != nil {
		return uiview.ActivityView{Field: uiview.NewError[[]uiview.ActivityEntry](
			"读取操作历史失败: " + err.Error())}
	}
	inputs := make([]uiview.ActivityInput, 0, len(ops))
	for _, o := range ops {
		inputs = append(inputs, uiview.ActivityInput{
			ID:        o.ID,
			Kind:      o.Kind,
			GameID:    o.GameID,
			Detail:    o.Detail,
			Result:    o.Result,
			CreatedAt: o.CreatedAt,
		})
	}
	return uiview.BuildActivity(inputs)
}

// ---------------------------------------------------------------- 内部

// database 返回仓储，顺带保证下载队列（以及数据库）已经初始化。
func (l *Launcher) database() (*store.Repository, error) {
	if _, err := l.downloadsQueue(); err != nil {
		return nil, err
	}
	l.dlMu.Lock()
	repo := l.repo
	l.dlMu.Unlock()
	if repo == nil {
		return nil, fmt.Errorf("数据库尚未打开")
	}
	return repo, nil
}

// downloadsQueue 返回下载队列，首次调用时打开数据库并恢复上次未完成的任务。
//
// 初始化失败不缓存为永久状态：下一次调用会重试（例如数据库被另一个进程
// 短暂占用）。真正的并发保护由 dlMu 提供，重复初始化不会发生。
func (l *Launcher) downloadsQueue() (*downloads.Queue, error) {
	l.dlMu.Lock()
	defer l.dlMu.Unlock()
	if l.dl != nil {
		return l.dl, nil
	}

	repo, err := openDownloadsStore()
	if err != nil {
		l.dlErr = err
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	dir, err := launcherDataDir()
	if err != nil {
		l.dlErr = err
		return nil, fmt.Errorf("定位数据目录失败: %w", err)
	}

	q, err := downloads.Open(repo, filepath.Join(dir, "downloads"), downloads.Options{
		Concurrency: downloadConcurrency(repo),
		OnEvent: func(ev downloads.Event) {
			l.recordDownloadEvent(repo, ev)
		},
	})
	if err != nil {
		l.dlErr = err
		return nil, err
	}

	// 恢复：只接手 queued/running/paused。核对磁盘实际文件后决定继续还是重来，
	// 未校验完成的文件不会被当成可用（见 downloads.Queue.Recover 的注释）。
	if rec, rerr := q.Recover(); rerr != nil {
		// 恢复失败不影响新任务：已有记录原样留在库里，下次启动再试。
		log.Printf("恢复下载任务失败: %v", rerr)
	} else if n := len(rec.Resumed) + len(rec.Restarted) + len(rec.Finished) + len(rec.Paused) + len(rec.Broken); n > 0 {
		log.Printf("下载恢复：继续 %d、重来 %d、已完成 %d、暂停 %d、不可用 %d",
			len(rec.Resumed), len(rec.Restarted), len(rec.Finished), len(rec.Paused), len(rec.Broken))
	}

	l.repo, l.dl, l.dlErr = repo, q, nil
	return q, nil
}

// downloadConcurrency 从 settings 读并发上限，缺省或非法时用默认值。
func downloadConcurrency(repo *store.Repository) int {
	raw, ok, err := repo.GetSetting(settingDownloadConcurrency)
	if err != nil || !ok {
		return downloads.DefaultConcurrency
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return downloads.DefaultConcurrency
	}
	if n > downloads.MaxConcurrency {
		return downloads.MaxConcurrency
	}
	return n
}

// recordDownloadEvent 把任务状态变化写进操作历史。
//
// 只记三个点：开始、完成、失败。暂停/取消是用户动作，界面上已经看得见，
// 写进历史只会把真正需要复查的三件事淹掉。
//
// 写历史失败只记日志：历史是旁路，不能让它把下载搞失败。
func (l *Launcher) recordDownloadEvent(repo *store.Repository, ev downloads.Event) {
	var kind string
	switch ev.To {
	case downloads.StateRunning:
		kind = store.OperationKindDownloadStart
	case downloads.StateDone:
		kind = store.OperationKindDownloadDone
	case downloads.StateFailed:
		kind = store.OperationKindDownloadFail
	default:
		return
	}

	detail := fmt.Sprintf("%s（%s）", ev.Task.AssetName, ev.Task.URL)
	result := store.OperationOK
	switch ev.To {
	case downloads.StateDone:
		detail += fmt.Sprintf("；%d 字节，SHA256 校验通过", ev.Task.ReceivedBytes)
	case downloads.StateFailed:
		result = store.OperationFailed
		detail += "；" + ev.Task.LastError
		if attempt := ev.Task.Attempts; attempt > 1 {
			detail += fmt.Sprintf("（共尝试 %d 次）", attempt)
		}
	}

	if err := repo.RecordOperation(kind, ev.Task.GameID, detail, result); err != nil {
		log.Printf("写操作历史失败（不影响下载）: %v", err)
	}
}
