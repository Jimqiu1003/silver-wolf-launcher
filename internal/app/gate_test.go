package app

import (
	"errors"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/session"
)

// 有活动会话时必须拒绝替换/回滚。
func TestDecideUpdateGateBlocksActiveSession(t *testing.T) {
	st := session.Status{Mode: "private", Phase: "running", PID: 4242}
	err := decideUpdateGate(session.StateActive, st, nil)
	if err == nil {
		t.Fatal("活动会话期间应拒绝")
	}
	if !strings.Contains(err.Error(), "正在运行") {
		t.Fatalf("错误信息应说明有会话在跑，实际: %v", err)
	}
}

// 状态未知时保守拒绝——不能把「读不出来」当成「没有会话」。
func TestDecideUpdateGateBlocksUnknownState(t *testing.T) {
	err := decideUpdateGate(session.StateUnknown, session.Status{}, errors.New("状态文件损坏"))
	if err == nil {
		t.Fatal("状态未知应拒绝")
	}
	if !strings.Contains(err.Error(), "无法确定") {
		t.Fatalf("错误信息应说明无法确定状态，实际: %v", err)
	}
}

func TestDecideUpdateGateAllowsIdle(t *testing.T) {
	if err := decideUpdateGate(session.StateIdle, session.Status{}, nil); err != nil {
		t.Fatalf("空闲时应放行: %v", err)
	}
}
