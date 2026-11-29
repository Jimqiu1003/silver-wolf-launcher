//go:build windows

package win

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modVersion             = windows.NewLazySystemDLL("version.dll")
	procGetFileVersionSize = modVersion.NewProc("GetFileVersionInfoSizeW")
	procGetFileVersionInfo = modVersion.NewProc("GetFileVersionInfoW")
	procVerQueryValue      = modVersion.NewProc("VerQueryValueW")
)

// FileProductVersion 直接读 PE 的版本资源，返回 ProductVersion 字符串。
//
// 为什么不用 powershell.exe 或 wmic：它们每次调用都会创建控制台进程。
// 界面每两秒刷新一次状态，用外部命令就等于每两秒弹一个黑框。
// 这里走 version.dll，纯内存操作，无进程、无窗口、微秒级。
//
// 读不到时返回空字符串而不报错：版本只是展示信息，不该阻断任何流程。
func FileProductVersion(path string) string {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}

	size, _, _ := procGetFileVersionSize.Call(uintptr(unsafe.Pointer(p)), 0)
	if size == 0 {
		return ""
	}

	buf := make([]byte, size)
	r, _, _ := procGetFileVersionInfo.Call(
		uintptr(unsafe.Pointer(p)),
		0,
		size,
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if r == 0 {
		return ""
	}

	// 先取翻译表，再按 "语言+代码页" 查字符串块。
	// 不同构建的 langid 不同，写死 040904b0 在部分 exe 上会读不到。
	transPtr, transLen := queryValue(buf, `\VarFileInfo\Translation`)
	if transPtr == nil || transLen < 4 {
		// 没有翻译表时退回固定块
		if v := stringField(buf, `\StringFileInfo\040904b0\ProductVersion`); v != "" {
			return v
		}
		return fixedVersion(buf)
	}

	lang := *(*uint16)(transPtr)
	codePage := *(*uint16)(unsafe.Add(transPtr, 2))
	key := fmt.Sprintf(`\StringFileInfo\%04x%04x\ProductVersion`, lang, codePage)
	if v := stringField(buf, key); v != "" {
		return v
	}
	if v := stringField(buf, `\StringFileInfo\040904b0\ProductVersion`); v != "" {
		return v
	}
	return fixedVersion(buf)
}

// stringField 读取一个字符串字段。
func stringField(buf []byte, key string) string {
	k, err := windows.UTF16PtrFromString(key)
	if err != nil {
		return ""
	}
	ptr, length := queryValueWithKey(buf, k)
	if ptr == nil || length == 0 {
		return ""
	}
	// length 是 UTF-16 字符数（含结尾 0）
	chars := unsafe.Slice((*uint16)(ptr), length)
	for i, c := range chars {
		if c == 0 {
			return windows.UTF16ToString(chars[:i])
		}
	}
	return windows.UTF16ToString(chars)
}

// fixedVersion 从 VS_FIXEDFILEINFO 拼出 x.y.z.w，作为字符串字段缺失时的兜底。
func fixedVersion(buf []byte) string {
	ptr, length := queryValue(buf, `\`)
	if ptr == nil || length < 13 {
		return ""
	}
	info := (*fixedFileInfo)(ptr)
	// 签名 0xFEEF04BD 才是合法的 VS_FIXEDFILEINFO
	if info.Signature != 0xFEEF04BD {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d.%d",
		info.ProductVersionMS>>16, info.ProductVersionMS&0xffff,
		info.ProductVersionLS>>16, info.ProductVersionLS&0xffff)
}

type fixedFileInfo struct {
	Signature        uint32
	StrucVersion     uint32
	FileVersionMS    uint32
	FileVersionLS    uint32
	ProductVersionMS uint32
	ProductVersionLS uint32
}

func queryValue(buf []byte, sub string) (unsafe.Pointer, uint32) {
	k, err := windows.UTF16PtrFromString(sub)
	if err != nil {
		return nil, 0
	}
	return queryValueWithKey(buf, k)
}

func queryValueWithKey(buf []byte, key *uint16) (unsafe.Pointer, uint32) {
	var ptr unsafe.Pointer
	var length uint32
	r, _, _ := procVerQueryValue.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&ptr)),
		uintptr(unsafe.Pointer(&length)),
	)
	if r == 0 {
		return nil, 0
	}
	return ptr, length
}
