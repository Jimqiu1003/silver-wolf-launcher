//go:build windows

package trust

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows DPAPI（CryptProtectData / CryptUnprotectData）。
//
// 作用域 CurrentUser：密文与当前用户的主密钥绑定，
// 换账户或换机器都解不开。这正好符合"本地路径信任"的语义。
//
// 明确的能力边界（ADR-009）：DPAPI **不能**抵御已经以当前用户身份运行的恶意程序——
// 它能调用同样的接口解密。它防的是其他账户、离线磁盘、以及"改个字段就能劫持"。

var (
	crypt32            = windows.NewLazySystemDLL("crypt32.dll")
	procCryptProtect   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotect = crypt32.NewProc("CryptUnprotectData")

	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	procLocalFree = kernel32.NewProc("LocalFree")
)

// CRYPTPROTECT_UI_FORBIDDEN：绝不弹出任何 UI。
// 后台进程弹窗会挂住调用方，且用户无从判断该不该点。
const cryptProtectUIForbidden = 0x1

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func newBlob(data []byte) dataBlob {
	if len(data) == 0 {
		return dataBlob{}
	}
	return dataBlob{cbData: uint32(len(data)), pbData: &data[0]}
}

func (b dataBlob) bytes() []byte {
	if b.cbData == 0 || b.pbData == nil {
		return nil
	}
	return unsafe.Slice(b.pbData, b.cbData)
}

func (b dataBlob) free() {
	if b.pbData != nil {
		procLocalFree.Call(uintptr(unsafe.Pointer(b.pbData)))
	}
}

// protect 用 DPAPI 加密。
func protect(plain []byte) ([]byte, error) {
	in := newBlob(plain)
	var out dataBlob

	ret, _, err := procCryptProtect.Call(
		uintptr(unsafe.Pointer(&in)),
		0, // description
		0, // entropy
		0, // reserved
		0, // prompt struct
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if ret == 0 {
		return nil, fmt.Errorf("CryptProtectData 失败: %w", err)
	}
	defer out.free()

	sealed := out.bytes()
	// 复制一份再返回：out 的内存由 LocalFree 管理
	buf := make([]byte, len(sealed))
	copy(buf, sealed)
	return buf, nil
}

// unprotect 用 DPAPI 解密。
func unprotect(sealed []byte) ([]byte, error) {
	if len(sealed) == 0 {
		return nil, fmt.Errorf("密文为空")
	}
	in := newBlob(sealed)
	var out dataBlob

	ret, _, err := procCryptUnprotect.Call(
		uintptr(unsafe.Pointer(&in)),
		0, // description out
		0, // entropy
		0, // reserved
		0, // prompt struct
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if ret == 0 {
		return nil, fmt.Errorf("CryptUnprotectData 失败（可能不是本用户加密的）: %w", err)
	}
	defer out.free()

	plain := out.bytes()
	buf := make([]byte, len(plain))
	copy(buf, plain)
	return buf, nil
}
