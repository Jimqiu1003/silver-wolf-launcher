package uiview

import (
	"fmt"
	"strings"
)

// 「下载与任务」与「操作历史」的只读视图（U5 / 0.9.5 界面契约）。
//
// 这里坚持 Field[T] 四态的理由，与 field.go 开头写的完全一样：
// 「已下载 0 字节」和「不知道已下载多少」在布尔世界里长得一样，
// 但在界面上是两句完全不同的话。速度、进度、校验状态三者都必须是四态，
// 否则断网、服务端不给 Content-Length、刚入队这三种情况会被渲染成同一个 0。

// DownloadsView 是「下载与任务」区块的视图。
type DownloadsView struct {
	Field[DownloadsData]
}

// DownloadsData 是整个下载中心的聚合数据。
type DownloadsData struct {
	Concurrency int `json:"concurrency"`
	Active      int `json:"active"` // 正在下载
	Queued      int `json:"queued"`
	Paused      int `json:"paused"`
	Failed      int `json:"failed"`
	Done        int `json:"done"`
	// TotalSpeedBps 是所有运行中任务的合计速度（字节/秒）。
	TotalSpeedBps int64          `json:"totalSpeedBps"`
	Tasks         []DownloadView `json:"tasks"`
}

// DownloadView 是单个下载任务的可见状态。
type DownloadView struct {
	ID        string `json:"id"`
	GameID    string `json:"gameId"`
	AssetName string `json:"assetName"`
	URL       string `json:"url"`
	DestPath  string `json:"destPath"`

	// State 是后端状态原值；StateLabel 是可直接展示的中文。
	State      string `json:"state"`
	StateLabel string `json:"stateLabel"`

	ReceivedBytes int64 `json:"receivedBytes"`
	TotalBytes    int64 `json:"totalBytes"`

	// Percent 在总大小未知时是 Unknown，不是 0。
	Percent Field[int] `json:"percent"`
	// Speed 只在运行中有意义；其余状态是 Unavailable。
	Speed      Field[int64] `json:"speed"`
	SpeedLabel string       `json:"speedLabel"`
	// Verify 是校验状态的四态：ok / pending / mismatch / unknown。
	Verify      Field[string] `json:"verify"`
	VerifyLabel string        `json:"verifyLabel"`

	Attempts  int    `json:"attempts"`
	Error     string `json:"error"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// DownloadInput 是构造视图的输入（由 app 层从 downloads.Task 转换）。
type DownloadInput struct {
	ID            string `json:"id"`
	GameID        string `json:"gameId"`
	AssetName     string `json:"assetName"`
	URL           string `json:"url"`
	DestPath      string `json:"destPath"`
	State         string `json:"state"`
	VerifyState   string `json:"verifyState"`
	ReceivedBytes int64  `json:"receivedBytes"`
	TotalBytes    int64  `json:"totalBytes"`
	SpeedBps      int64  `json:"speedBps"`
	Attempts      int    `json:"attempts"`
	Error         string `json:"error"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// BuildDownloads 把任务快照转成视图。
//
// 无任务时返回 Unavailable 而不是"空的 OK"：界面要能区分
// 「一个新下载都没有」和「队列读不出来」。
func BuildDownloads(inputs []DownloadInput) DownloadsView {
	if len(inputs) == 0 {
		return DownloadsView{Field: NewUnavailable[DownloadsData](
			"还没有下载任务；从「组件与包」里开始一次下载")}
	}

	data := DownloadsData{Tasks: make([]DownloadView, 0, len(inputs))}
	for _, in := range inputs {
		v := DownloadView{
			ID:            in.ID,
			GameID:        in.GameID,
			AssetName:     in.AssetName,
			URL:           in.URL,
			DestPath:      in.DestPath,
			State:         in.State,
			StateLabel:    DownloadStateLabel(in.State),
			ReceivedBytes: in.ReceivedBytes,
			TotalBytes:    in.TotalBytes,
			Percent:       downloadPercent(in),
			Speed:         downloadSpeed(in),
			Verify:        downloadVerify(in),
			Attempts:      in.Attempts,
			Error:         in.Error,
			CreatedAt:     in.CreatedAt,
			UpdatedAt:     in.UpdatedAt,
		}
		v.SpeedLabel = speedLabel(v.Speed)
		v.VerifyLabel = v.Verify.Message
		if v.Verify.State == OK {
			v.VerifyLabel = "SHA256 校验通过"
		}

		switch in.State {
		case "running", "verifying":
			data.Active++
		case "queued":
			data.Queued++
		case "paused":
			data.Paused++
		case "failed":
			data.Failed++
		case "done":
			data.Done++
		}
		if in.State == "running" && in.SpeedBps > 0 {
			data.TotalSpeedBps += in.SpeedBps
		}
		data.Tasks = append(data.Tasks, v)
	}
	return DownloadsView{Field: NewOK(data)}
}

// DownloadStateLabel 把后端状态翻成界面文案。
//
// 未知状态原样带出，不折叠成"未知"两字：出现没见过的状态说明
// 版本不一致（旧界面连新后端，或数据库被手改），保留原文才能排查。
func DownloadStateLabel(state string) string {
	switch state {
	case "queued":
		return "排队中"
	case "running":
		return "下载中"
	case "paused":
		return "已暂停"
	case "verifying":
		return "校验中"
	case "done":
		return "已完成"
	case "failed":
		return "失败"
	case "cancelled":
		return "已取消"
	case "":
		return "状态未知"
	default:
		return "未知状态（" + state + "）"
	}
}

func downloadPercent(in DownloadInput) Field[int] {
	switch {
	case in.State == "done":
		return NewOK(100)
	case in.TotalBytes <= 0:
		return NewUnknown[int]("服务端未声明大小，无法计算进度")
	case in.ReceivedBytes < 0:
		return NewError[int]("已下载字节为负，记录已损坏")
	}
	pct := int(in.ReceivedBytes * 100 / in.TotalBytes)
	if pct > 100 {
		// 服务端改了内容或 Range 拼错时会超过 100，如实截断但要说出来
		return Field[int]{State: OK, Value: 100,
			Message: fmt.Sprintf("已收到 %d 字节，超过声明的 %d 字节", in.ReceivedBytes, in.TotalBytes)}
	}
	return NewOK(pct)
}

func downloadSpeed(in DownloadInput) Field[int64] {
	switch in.State {
	case "running":
		if in.SpeedBps <= 0 {
			return NewUnknown[int64]("刚开始下载，还没有足够样本计算速度")
		}
		return NewOK(in.SpeedBps)
	case "verifying":
		return NewUnavailable[int64]("正在校验，不再下载")
	case "queued", "paused", "done", "failed", "cancelled":
		return NewUnavailable[int64]("任务未在下载")
	default:
		return NewUnknown[int64]("状态未知，无法给出速度")
	}
}

func downloadVerify(in DownloadInput) Field[string] {
	switch in.VerifyState {
	case "ok":
		return NewOK("ok")
	case "mismatch":
		msg := "SHA256 与期望不符"
		if in.Error != "" {
			msg = in.Error
		}
		return NewError[string](msg)
	case "pending":
		return NewUnknown[string]("正在校验")
	case "":
		if in.State == "done" {
			// 记录里没有校验状态却已完成：老数据或外部写入，不能当成已校验
			return NewUnknown[string]("完成记录里没有校验状态，无法确认完整性")
		}
		return NewUnknown[string]("尚未校验（下载完成后才会校验）")
	default:
		return NewUnknown[string]("校验状态无法识别: " + in.VerifyState)
	}
}

func speedLabel(f Field[int64]) string {
	if !f.IsUsable() {
		return f.Message
	}
	return formatBps(f.Value)
}

func formatBps(bps int64) string {
	switch {
	case bps >= 1<<20:
		return fmt.Sprintf("%.1f MiB/s", float64(bps)/(1<<20))
	case bps >= 1<<10:
		return fmt.Sprintf("%.1f KiB/s", float64(bps)/(1<<10))
	default:
		return fmt.Sprintf("%d B/s", bps)
	}
}

// ── 操作历史 ──────────────────────────────────────────

// ActivityView 是操作历史区块的视图。
type ActivityView struct {
	Field[[]ActivityEntry]
}

// ActivityEntry 是一条可展示的历史。
type ActivityEntry struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// KindLabel 是给人看的类型名。
	KindLabel string `json:"kindLabel"`
	GameID    string `json:"gameId"`
	Detail    string `json:"detail"`
	Result    string `json:"result"`
	// ResultLabel 是"成功/失败"这类可直接展示的结论。
	ResultLabel string `json:"resultLabel"`
	CreatedAt   string `json:"createdAt"`
}

// ActivityInput 是构造历史视图的输入。
type ActivityInput struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	GameID    string `json:"gameId"`
	Detail    string `json:"detail"`
	Result    string `json:"result"`
	CreatedAt string `json:"createdAt"`
}

// BuildActivity 把操作历史转成视图。
//
// 空历史返回 Unavailable：这里"没有记录"是正常状态（刚装好的程序），
// 不是错误，也不该渲染成空表格让人以为加载失败。
func BuildActivity(inputs []ActivityInput) ActivityView {
	if len(inputs) == 0 {
		return ActivityView{Field: NewUnavailable[[]ActivityEntry]("还没有操作记录")}
	}
	out := make([]ActivityEntry, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, ActivityEntry{
			ID:          in.ID,
			Kind:        in.Kind,
			KindLabel:   activityKindLabel(in.Kind),
			GameID:      in.GameID,
			Detail:      in.Detail,
			Result:      in.Result,
			ResultLabel: activityResultLabel(in.Result),
			CreatedAt:   in.CreatedAt,
		})
	}
	return ActivityView{Field: NewOK(out)}
}

func activityKindLabel(kind string) string {
	switch {
	case kind == "download.start":
		return "开始下载"
	case kind == "download.done":
		return "下载完成"
	case kind == "download.failed":
		return "下载失败"
	case strings.HasPrefix(kind, "download."):
		return "下载：" + strings.TrimPrefix(kind, "download.")
	// 会话 / 服务端 / 组件 / Profile / MOD：0.9.5 补入的写入点。
	// 字面量与 app 包的 OpKind* 常量成对出现，由 app 包的
	// TestActivityKindsHaveLabels 盯着，漏一个就会红。
	case kind == "session.start.official":
		return "启动官方模式"
	case kind == "session.start.private":
		return "请求启动私服"
	case kind == "server.test":
		return "测试服务端"
	case kind == "server.update":
		return "更新服务端"
	case kind == "game.close":
		return "关闭游戏"
	case kind == "server.stop":
		return "停止服务端"
	case kind == "server.switch":
		return "切换服务端版本"
	case kind == "components.check":
		return "检查组件更新"
	case kind == "profile.create":
		return "新建 Profile"
	case kind == "profile.activate":
		return "切换 Profile"
	case kind == "profile.delete":
		return "删除 Profile"
	case kind == "mod.enable":
		return "启用 MOD"
	case kind == "mod.disable":
		return "禁用 MOD"
	case kind == "":
		return "未分类操作"
	default:
		return kind
	}
}

func activityResultLabel(result string) string {
	switch result {
	case "ok":
		return "成功"
	case "failed":
		return "失败"
	case "":
		return "结果未知"
	default:
		return result
	}
}
