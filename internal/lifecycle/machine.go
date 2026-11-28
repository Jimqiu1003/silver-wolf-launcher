// Package lifecycle 实现启动会话的状态机。
//
// 它只负责状态与合法转换，不执行任何系统操作；具体动作由调用方完成后
// 通知状态机推进。这样可以单测全部转换路径。
package lifecycle

import (
	"fmt"
	"sync"
)

// Mode 是本次会话的启动模式。
type Mode string

const (
	ModeOfficial Mode = "official"
	ModePrivate  Mode = "private"
)

// State 是会话所处阶段。
type State string

const (
	StateIdle      State = "idle"
	StatePreflight State = "preflight"
	StateStarting  State = "starting"
	StateRunning   State = "running"
	StateCleaning  State = "cleaning"
	StateFailed    State = "failed"
)

var allowed = map[State][]State{
	StateIdle:      {StatePreflight},
	StatePreflight: {StateStarting, StateFailed, StateIdle},
	StateStarting:  {StateRunning, StateCleaning, StateFailed},
	StateRunning:   {StateCleaning, StateFailed},
	StateCleaning:  {StateIdle, StateFailed},
	StateFailed:    {StateIdle, StateCleaning},
}

// Machine 是会话状态机。
type Machine struct {
	mu    sync.Mutex
	mode  Mode
	state State
	steps []string
}

// New 返回一个处于 idle 的状态机。
func New() *Machine {
	return &Machine{state: StateIdle}
}

// State 返回当前状态。
func (m *Machine) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Mode 返回本次会话模式。
func (m *Machine) Mode() Mode {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mode
}

// Steps 返回已经记录的步骤快照。
func (m *Machine) Steps() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.steps))
	copy(out, m.steps)
	return out
}

// Begin 进入 preflight 并锁定模式。
func (m *Machine) Begin(mode Mode) error {
	if mode != ModeOfficial && mode != ModePrivate {
		return fmt.Errorf("未知模式: %s", mode)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := check(m.state, StatePreflight); err != nil {
		return err
	}
	m.mode = mode
	m.state = StatePreflight
	m.steps = nil
	return nil
}

// To 推进到目标状态，非法转换返回错误。
func (m *Machine) To(next State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := check(m.state, next); err != nil {
		return err
	}
	m.state = next
	return nil
}

// Record 记录一个已完成的具体动作，供状态报告使用。
func (m *Machine) Record(step string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.steps = append(m.steps, step)
}

func check(from, to State) error {
	for _, ok := range allowed[from] {
		if ok == to {
			return nil
		}
	}
	return fmt.Errorf("非法状态转换: %s -> %s", from, to)
}

// CleanupHint 描述失败或中断后需要清理的动作。
// P1 只涉及服务端与进程，代理与证书在 P2 接入后追加。
func CleanupHint(mode Mode) []string {
	switch mode {
	case ModePrivate:
		return []string{"停止 March7thHoney（优雅退出，避免丢失存档）"}
	default:
		return nil
	}
}
