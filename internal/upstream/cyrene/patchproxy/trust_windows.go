//go:build windows

package patchproxy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// InstallTrust adds the proxy root CA certificate to the Windows trusted root
// store so the game accepts our MITM TLS certificates.
// Safe to call multiple times — certutil is idempotent for the same thumbprint.
//
// SILVER-WOLF 改动：只写 **当前用户** 根存储，不写机器级。
// 上游先试机器级再退回用户级，这会在全体用户范围内信任一张私钥就在磁盘上的 CA。
// 本项目的私服链路只需要当前用户信任，没有理由扩大到机器级。
func (ca *caState) InstallTrust() error {
	absPath, err := filepath.Abs(caCertPath())
	if err != nil {
		return err
	}
	// Ensure the cert file is on disk (it should already be from getCA, but
	// write it again to be safe).
	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(absPath), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(absPath, ca.certPEM, 0644); err != nil {
			return err
		}
	}
	out, err := exec.Command("certutil", "-addstore", "-user", "Root", absPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("certutil: %s", out)
	}
	return nil
}
