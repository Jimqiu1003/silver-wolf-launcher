//go:build windows

package hsr

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestDispatchReadinessContract(t *testing.T) {
	helper := os.Getenv("SILVERWOLF_TEST_NETWORK_HELPER")
	for _, tc := range []struct {
		name, body string
		status     int
		wantReady  bool
	}{
		{"ready", "dispatch response", http.StatusOK, true},
		{"empty", "", http.StatusOK, false},
		{"initializing", "", http.StatusNotFound, false},
		{"redirect", "", http.StatusTemporaryRedirect, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/query_dispatch" {
					http.Error(w, "unexpected request", http.StatusBadRequest)
					return
				}
				if tc.status == http.StatusTemporaryRedirect {
					w.Header().Set("Location", "/different-route")
				}
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			port := server.Listener.Addr().(*net.TCPAddr).Port
			ctx := context.Background()
			const timeout = 350 * time.Millisecond
			t.Run("Go", func(t *testing.T) {
				if err := WaitDispatchReady(ctx, port, timeout); (err == nil) != tc.wantReady {
					t.Fatalf("ready = %t, want %t, error = %v", err == nil, tc.wantReady, err)
				}
			})
			t.Run("Rust", func(t *testing.T) {
				if helper == "" {
					t.Skip("set SILVERWOLF_TEST_NETWORK_HELPER to the built executable")
				}
				if err := runDispatchHelper(ctx, helper, port, timeout); (err == nil) != tc.wantReady {
					t.Fatalf("ready = %t, want %t, error = %v", err == nil, tc.wantReady, err)
				}
			})
		})
	}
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
