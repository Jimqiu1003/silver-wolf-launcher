package patchproxy

import (
	"os"
	"testing"
)

// 用真实的证书目录跑一次 getCA，确认「证书 + 私钥」能一起加载。
//
// 默认跳过：它依赖本机路径。设置 SW_CA_DIR 后启用，用于在权限调整、
// 证书轮换、或排障「为什么 MITM 起不来」时做一次真实检查。
//
//	SW_CA_DIR="D:\...\Tools\patch" go test -run TestLoadRealCA ./internal/upstream/cyrene/patchproxy -v
func TestLoadRealCA(t *testing.T) {
	dir := os.Getenv("SW_CA_DIR")
	if dir == "" {
		t.Skip("未设置 SW_CA_DIR")
	}
	if err := SetCADir(dir); err != nil {
		t.Fatalf("加载 %s 失败: %v", dir, err)
	}
	if CADir() != dir {
		t.Fatalf("CADir = %q", CADir())
	}
	t.Logf("CA 加载成功，目录 %s", CADir())
}
