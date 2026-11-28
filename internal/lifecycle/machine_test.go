package lifecycle

import "testing"

func TestBeginRequiresValidMode(t *testing.T) {
	m := New()
	if err := m.Begin("bogus"); err == nil {
		t.Fatal("希望拒绝未知模式")
	}
	if err := m.Begin(ModePrivate); err != nil {
		t.Fatalf("private 应被接受: %v", err)
	}
	if m.State() != StatePreflight || m.Mode() != ModePrivate {
		t.Fatalf("状态/模式不符: %s / %s", m.State(), m.Mode())
	}
}

func TestTransitions(t *testing.T) {
	cases := []struct {
		from, to State
		ok       bool
	}{
		{StateIdle, StatePreflight, true},
		{StateIdle, StateStarting, false},
		{StateIdle, StateRunning, false},
		{StatePreflight, StateStarting, true},
		{StatePreflight, StateFailed, true},
		{StatePreflight, StateRunning, false},
		{StateStarting, StateRunning, true},
		{StateStarting, StateCleaning, true},
		{StateStarting, StatePreflight, false},
		{StateRunning, StateCleaning, true},
		{StateRunning, StateStarting, false},
		{StateCleaning, StateIdle, true},
		{StateCleaning, StateRunning, false},
		{StateFailed, StateIdle, true},
		{StateFailed, StateCleaning, true},
	}
	for _, c := range cases {
		m := &Machine{state: c.from}
		err := m.To(c.to)
		if c.ok && err != nil {
			t.Errorf("%s -> %s 应允许，得到 %v", c.from, c.to, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s -> %s 应拒绝", c.from, c.to)
		}
	}
}

func TestRecordIsCopied(t *testing.T) {
	m := New()
	m.Record("a")
	got := m.Steps()
	got[0] = "mutated"
	if m.Steps()[0] != "a" {
		t.Fatal("Steps 应返回副本，外部修改不能影响内部")
	}
}

func TestCleanupHint(t *testing.T) {
	if len(CleanupHint(ModePrivate)) == 0 {
		t.Fatal("私服模式应有清理提示")
	}
	if len(CleanupHint(ModeOfficial)) != 0 {
		t.Fatal("官方模式不应有清理动作")
	}
}
