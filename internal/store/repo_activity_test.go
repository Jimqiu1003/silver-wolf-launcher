package store

import (
	"errors"
	"testing"
)

// 操作历史是追加写的：写入后能按时间倒序读回。
func TestRecordOperationAndList(t *testing.T) {
	r := newRepo(t)

	if err := r.RecordOperation(OperationKindDownloadStart, "hsr",
		"开始下载 srmi-2.4.4.zip", OperationOK); err != nil {
		t.Fatal(err)
	}
	if err := r.RecordOperation(OperationKindDownloadFail, "hsr",
		"下载失败：连接被重置", OperationFailed); err != nil {
		t.Fatal(err)
	}
	if err := r.RecordOperation(OperationKindDownloadDone, "",
		"下载完成", OperationOK); err != nil {
		t.Fatal(err)
	}

	ops, err := r.ListOperations(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 3 {
		t.Fatalf("应有 3 条，实际 %d", len(ops))
	}
	// 同秒内按插入倒序，最新一条在最前
	if ops[0].Kind != OperationKindDownloadDone {
		t.Fatalf("应按时间倒序，首条实际 %s", ops[0].Kind)
	}
	if ops[0].Detail != "下载完成" || ops[0].Result != OperationOK {
		t.Fatalf("字段未原样保存: %+v", ops[0])
	}
	if ops[0].GameID != "" {
		t.Fatalf("全局操作不应带 game_id: %q", ops[0].GameID)
	}
	if ops[0].ID == "" || ops[0].CreatedAt == "" {
		t.Fatalf("ID 与时间必须自动补全: %+v", ops[0])
	}
}

// limit 的边界：默认值、上限截断、负数。
func TestListOperationsLimit(t *testing.T) {
	r := newRepo(t)
	for i := 0; i < 5; i++ {
		if err := r.RecordOperation("probe", "", "x", OperationOK); err != nil {
			t.Fatal(err)
		}
	}
	if ops, err := r.ListOperations(2); err != nil || len(ops) != 2 {
		t.Fatalf("limit=2 应返回 2 条，实际 %d（err=%v）", len(ops), err)
	}
	if ops, err := r.ListOperations(0); err != nil || len(ops) != 5 {
		t.Fatalf("limit=0 应按默认值返回全部 5 条，实际 %d（err=%v）", len(ops), err)
	}
	if ops, err := r.ListOperations(-3); err != nil || len(ops) != 5 {
		t.Fatalf("负 limit 应按默认值处理，实际 %d（err=%v）", len(ops), err)
	}
	// 上限截断而不是报错
	if ops, err := r.ListOperations(9999); err != nil || len(ops) != 5 {
		t.Fatalf("超上限应按上限截断，实际 %d（err=%v）", len(ops), err)
	}
}

// 没有类型的记录在列表里无法分组，等于噪音：拒绝。
func TestRecordOperationRequiresKind(t *testing.T) {
	r := newRepo(t)
	if err := r.RecordOperation("", "", "x", OperationOK); !errors.Is(err, ErrInvalid) {
		t.Fatalf("空 kind 应返回 ErrInvalid，实际 %v", err)
	}
	if err := r.RecordOperation("   ", "", "x", OperationOK); !errors.Is(err, ErrInvalid) {
		t.Fatalf("空白 kind 应返回 ErrInvalid，实际 %v", err)
	}
}

// result 缺省时补 ok，而不是留空——空结果在界面上是"未知"，
// 而调用方既然没写结论，说明它认为操作成功了。
func TestRecordOperationDefaultsResult(t *testing.T) {
	r := newRepo(t)
	if err := r.RecordOperation("probe", "", "", ""); err != nil {
		t.Fatal(err)
	}
	ops, err := r.ListOperations(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Result != OperationOK {
		t.Fatalf("result 应默认 ok，实际 %+v", ops)
	}
}

// 空库读历史不是错误（刚装好程序的正常状态）。
func TestListOperationsEmpty(t *testing.T) {
	r := newRepo(t)
	ops, err := r.ListOperations(10)
	if err != nil {
		t.Fatalf("空库不应报错: %v", err)
	}
	if len(ops) != 0 {
		t.Fatalf("空库应返回 0 条，实际 %d", len(ops))
	}
}
