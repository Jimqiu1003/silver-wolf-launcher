package gamelab

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"silver-wolf-launcher/internal/proc"
)

func exclusive(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return nil, errors.New("此游戏正在启动、运行或更新，无法重复操作")
	}
	if err != nil {
		return nil, err
	}
	return func() { windows.CloseHandle(h) }, nil
}

type identity struct {
	PID  int   `json:"pid"`
	Born int64 `json:"born"`
}

func identify(pid int) (identity, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return identity{}, err
	}
	defer windows.CloseHandle(h)
	var born, exit, kernel, user windows.Filetime
	if err = windows.GetProcessTimes(h, &born, &exit, &kernel, &user); err != nil {
		return identity{}, err
	}
	return identity{pid, born.Nanoseconds()}, nil
}
func (p identity) alive() bool {
	if p.PID <= 0 {
		return false
	}
	now, err := identify(p.PID)
	return err == nil && p == now && proc.Alive(p.PID)
}

type child struct {
	id   identity
	name string
	done chan struct{}
}

func (c *child) exited() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}
func launchService(plan command, book *logbook) (*child, error) {
	cmd := exec.Command(plan.exe, plan.args...)
	cmd.Dir = plan.dir
	cmd.Env = localEnv(os.Environ())
	// A private console is required for the Zig servers' native SIGINT handler.
	// Never send a console event to the user's terminal.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_CONSOLE}
	out := &lineWriter{book: book, name: plan.name}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动 %s 失败: %w", plan.name, err)
	}
	id, err := identify(cmd.Process.Pid)
	c := &child{id: id, name: plan.name, done: make(chan struct{})}
	go func() {
		err := cmd.Wait()
		if err != nil {
			book.line(plan.name, err.Error())
		}
		close(c.done)
	}()
	if err != nil {
		return c, fmt.Errorf("%s 启动后无法核验进程身份", plan.name)
	}
	return c, nil
}

var (
	kernel        = windows.NewLazySystemDLL("kernel32.dll")
	attach        = kernel.NewProc("AttachConsole")
	detach        = kernel.NewProc("FreeConsole")
	consolePIDs   = kernel.NewProc("GetConsoleProcessList")
	setHandler    = kernel.NewProc("SetConsoleCtrlHandler")
	generateEvent = kernel.NewProc("GenerateConsoleCtrlEvent")
)

// Only called by the detached host, serially, for its own tracked children.
// CTRL_C_EVENT cannot address a process group on Windows. Check the console
// has exactly the child and this host before dispatching it.
func (c *child) interrupt() error {
	if c.exited() {
		return nil
	}
	if !c.id.alive() {
		return errors.New("进程身份已变化，拒绝发送退出信号")
	}
	if ok, _, e := attach.Call(uintptr(c.id.PID)); ok == 0 {
		return fmt.Errorf("无法连接独立控制台: %w", e)
	}
	defer detach.Call()
	var pids [3]uint32
	n, _, _ := consolePIDs.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if n != 2 || !pair(pids[0], pids[1], uint32(os.Getpid()), uint32(c.id.PID)) || !c.id.alive() {
		return errors.New("服务端控制台不是独占的，已取消停止")
	}
	if ok, _, e := setHandler.Call(0, 1); ok == 0 {
		return e
	}
	if ok, _, e := generateEvent.Call(windows.CTRL_C_EVENT, 0); ok == 0 {
		return e
	}
	select {
	case <-c.done:
		return nil
	case <-time.After(25 * time.Second):
		return errors.New("正在等待存档或服务端退出，没有强制结束")
	}
}
func pair(a, b, x, y uint32) bool { return (a == x && b == y) || (a == y && b == x) }

func spawnHost(l Layout, nonce string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(exe, "--lab-host", l.Key, nonce, l.Channel)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
	if err = cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	go cmd.Wait()
	return pid, nil
}
