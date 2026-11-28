package proc

import (
	"os"
	"testing"
)

func TestFindByNameMissing(t *testing.T) {
	got, err := FindByName("silverwolf-no-such-process-zzz")
	if err != nil {
		t.Fatalf("查询不该失败: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("不应找到进程，得到 %+v", got)
	}
}

func TestAliveSelf(t *testing.T) {
	if !Alive(os.Getpid()) {
		t.Fatal("当前进程应被判定为存活")
	}
}

func TestAliveDeadPid(t *testing.T) {
	// 4 是 Windows 的 System 伪进程，普通用户无法用 QUERY_LIMITED_INFORMATION 打开，
	// 用不存在的 pid 更稳定。
	if Alive(0x7FFFFFF0) {
		t.Fatal("不存在的 pid 不应判定为存活")
	}
}
