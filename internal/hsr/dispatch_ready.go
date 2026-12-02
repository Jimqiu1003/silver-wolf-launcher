//go:build windows

package hsr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// WaitDispatchReady uses the Rust helper bundled alongside the launcher.
// Source-only Go builds use the same local probe when no helper is installed.
func WaitDispatchReady(ctx context.Context, port int, timeout time.Duration) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("无效的本地 Dispatch 端口 %d", port)
	}
	if timeout < time.Millisecond || timeout > 5*time.Minute {
		return fmt.Errorf("无效的 Dispatch 就绪超时 %s", timeout)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	helper := filepath.Join(filepath.Dir(exe), "silverwolf-network.exe")
	if _, err := os.Stat(helper); errors.Is(err, os.ErrNotExist) {
		return waitDispatchGo(ctx, port, timeout)
	} else if err != nil {
		return err
	}
	return runDispatchHelper(ctx, helper, port, timeout)
}

func runDispatchHelper(ctx context.Context, helper string, port int, timeout time.Duration) error {
	probeCtx, cancel := context.WithTimeout(ctx, timeout+time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, helper, "probe-dispatch", strconv.Itoa(port),
		strconv.FormatInt(timeout.Milliseconds(), 10))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if output, err := cmd.CombinedOutput(); err != nil {
		if probeCtx.Err() != nil {
			return probeCtx.Err()
		}
		return fmt.Errorf("本地 Dispatch 探测失败: %w %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func waitDispatchGo(ctx context.Context, port int, timeout time.Duration) error {
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	transport := &http.Transport{Proxy: nil}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		Timeout:   4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/query_dispatch", port)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for probeCtx.Err() == nil {
		req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		if resp, err := client.Do(req); err == nil {
			var n int
			if resp.StatusCode == http.StatusOK {
				var b [1]byte
				n, _ = io.ReadFull(resp.Body, b[:])
			}
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && n == 1 {
				return nil
			}
		}
		select {
		case <-probeCtx.Done():
		case <-ticker.C:
		}
	}
	return fmt.Errorf("等待本地 Dispatch 就绪: %w", probeCtx.Err())
}
