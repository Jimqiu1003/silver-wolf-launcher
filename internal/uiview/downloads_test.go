package uiview

import (
	"strings"
	"testing"
)

// 「下载与任务」的四态契约：布尔表达不了的东西必须在这里显式表达。
// 这三条正是本项目栽过两次的地方（会话状态、私钥 ACL）。

func TestBuildDownloadsEmptyIsUnavailable(t *testing.T) {
	v := BuildDownloads(nil)
	if v.State != Unavailable {
		t.Fatalf("没有任务应为 Unavailable，实际 %s", v.State)
	}
	if v.Message == "" {
		t.Fatal("必须说明原因")
	}
}

// 总大小未知时进度是 Unknown，不是 0——
// 0% 会让用户以为下载没动，而真相是服务端没给 Content-Length。
func TestDownloadPercentUnknownWhenTotalMissing(t *testing.T) {
	v := BuildDownloads([]DownloadInput{{
		ID: "d1", AssetName: "a.zip", State: "running", ReceivedBytes: 4096,
	}})
	if !v.IsUsable() {
		t.Fatal(v.Message)
	}
	task := v.Value.Tasks[0]
	if task.Percent.State != Unknown {
		t.Fatalf("总大小未知时进度应为 Unknown，实际 %s", task.Percent.State)
	}
	if task.Percent.IsUsable() {
		t.Fatal("Unknown 进度不应可用")
	}
	if task.Percent.Message == "" {
		t.Fatal("Unknown 必须带原因")
	}
}

func TestDownloadPercentComputes(t *testing.T) {
	v := BuildDownloads([]DownloadInput{{
		ID: "d1", State: "running", ReceivedBytes: 25, TotalBytes: 100,
	}})
	p := v.Value.Tasks[0].Percent
	if p.State != OK || p.Value != 25 {
		t.Fatalf("进度应为 25%%，实际 %+v", p)
	}

	// 已完成固定 100，不靠字节数算
	done := BuildDownloads([]DownloadInput{{
		ID: "d2", State: "done", ReceivedBytes: 10, TotalBytes: 10,
	}})
	if got := done.Value.Tasks[0].Percent; got.State != OK || got.Value != 100 {
		t.Fatalf("完成任务进度应为 100，实际 %+v", got)
	}
}

// 超过 100%（服务端换包 / Range 拼错）截断但要说出来。
func TestDownloadPercentOverflowIsReported(t *testing.T) {
	v := BuildDownloads([]DownloadInput{{
		ID: "d1", State: "running", ReceivedBytes: 120, TotalBytes: 100,
	}})
	p := v.Value.Tasks[0].Percent
	if p.State != OK || p.Value != 100 {
		t.Fatalf("应截断为 100，实际 %+v", p)
	}
	if p.Message == "" {
		t.Fatal("截断必须带说明")
	}
}

// 速度只在运行中有值；其余状态是 Unavailable 并给出原因。
func TestDownloadSpeedStates(t *testing.T) {
	v := BuildDownloads([]DownloadInput{
		{ID: "run", State: "running", SpeedBps: 2 << 20},
		{ID: "idle", State: "paused", SpeedBps: 2 << 20},
		{ID: "warm", State: "running"},
	})
	byID := map[string]DownloadView{}
	for _, task := range v.Value.Tasks {
		byID[task.ID] = task
	}
	if s := byID["run"].Speed; s.State != OK || s.Value != 2<<20 {
		t.Fatalf("运行中应有速度，实际 %+v", s)
	}
	if !strings.Contains(byID["run"].SpeedLabel, "MiB/s") {
		t.Fatalf("速度文案不对: %q", byID["run"].SpeedLabel)
	}
	if s := byID["idle"].Speed; s.State != Unavailable {
		t.Fatalf("暂停的任务速度应为 Unavailable，实际 %s", s.State)
	}
	if s := byID["warm"].Speed; s.State != Unknown {
		t.Fatalf("刚开跑、还没样本时速度应为 Unknown，实际 %s", s.State)
	}
}

// 校验状态四态：ok / pending / mismatch / 未校验。
func TestDownloadVerifyStates(t *testing.T) {
	v := BuildDownloads([]DownloadInput{
		{ID: "ok", State: "done", VerifyState: "ok"},
		{ID: "pending", State: "verifying", VerifyState: "pending"},
		{ID: "bad", State: "failed", VerifyState: "mismatch", Error: "SHA256 校验失败"},
		{ID: "none", State: "running"},
	})
	byID := map[string]DownloadView{}
	for _, task := range v.Value.Tasks {
		byID[task.ID] = task
	}
	if got := byID["ok"].Verify; got.State != OK || got.Value != "ok" {
		t.Fatalf("已校验应为 OK，实际 %+v", got)
	}
	if got := byID["bad"].Verify; got.State != Error || !strings.Contains(got.Message, "SHA256") {
		t.Fatalf("校验不符应为 Error 并带原因，实际 %+v", got)
	}
	if got := byID["none"].Verify; got.State != Unknown {
		t.Fatalf("未校验应为 Unknown，实际 %+v", got)
	}
	if got := byID["pending"].Verify; got.State != Unknown {
		t.Fatalf("校验中应为 Unknown，实际 %+v", got)
	}
}

// 完成却缺校验状态：不能当成"已校验"，只能说不知道。
func TestDownloadDoneWithoutVerifyStateIsUnknown(t *testing.T) {
	v := BuildDownloads([]DownloadInput{{ID: "d1", State: "done"}})
	if got := v.Value.Tasks[0].Verify; got.State != Unknown {
		t.Fatalf("缺校验状态应为 Unknown，实际 %+v", got)
	}
}

// 状态计数与未知状态的原文保留。
func TestDownloadsCountsAndUnknownState(t *testing.T) {
	v := BuildDownloads([]DownloadInput{
		{ID: "a", State: "running"},
		{ID: "b", State: "queued"},
		{ID: "c", State: "paused"},
		{ID: "d", State: "failed"},
		{ID: "e", State: "done"},
		{ID: "f", State: "weird"},
	})
	if !v.IsUsable() {
		t.Fatal(v.Message)
	}
	data := v.Value
	if data.Active != 1 || data.Queued != 1 || data.Paused != 1 || data.Failed != 1 || data.Done != 1 {
		t.Fatalf("计数不符: %+v", data)
	}
	last := data.Tasks[len(data.Tasks)-1]
	if last.StateLabel == "" || !strings.Contains(last.StateLabel, "weird") {
		t.Fatalf("未知状态应保留原文，实际 %q", last.StateLabel)
	}
}

func TestDownloadStateLabels(t *testing.T) {
	want := map[string]string{
		"queued": "排队中", "running": "下载中", "paused": "已暂停",
		"verifying": "校验中", "done": "已完成", "failed": "失败",
		"cancelled": "已取消", "": "状态未知",
	}
	for state, label := range want {
		if got := DownloadStateLabel(state); got != label {
			t.Errorf("状态 %q 的文案应为 %q，实际 %q", state, label, got)
		}
	}
}

// 操作历史：空历史是"还没发生"，不是错误。
func TestBuildActivityEmpty(t *testing.T) {
	v := BuildActivity(nil)
	if v.State != Unavailable {
		t.Fatalf("空历史应为 Unavailable，实际 %s", v.State)
	}
}

func TestBuildActivityLabels(t *testing.T) {
	v := BuildActivity([]ActivityInput{
		{ID: "1", Kind: "download.start", Result: "ok", Detail: "开始下载 a.zip"},
		{ID: "2", Kind: "download.failed", Result: "failed", Detail: "HTTP 500"},
	})
	if !v.IsUsable() {
		t.Fatal(v.Message)
	}
	if v.Value[0].KindLabel != "开始下载" || v.Value[0].ResultLabel != "成功" {
		t.Fatalf("标签不符: %+v", v.Value[0])
	}
	if v.Value[1].ResultLabel != "失败" {
		t.Fatalf("失败标签不符: %+v", v.Value[1])
	}
}
