//go:build windows

package patchproxy

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// aclSummary 是私钥文件 DACL 的简化结论。
type aclSummary struct {
	private bool
	detail  string
}

// broadSIDs 是「不该出现在私钥 ACL 里」的宽泛主体。
// Everyone / Authenticated Users / BUILTIN\Users 任一可读，私钥就等于公开。
var broadSIDs = map[string]string{
	"S-1-1-0":      "Everyone",
	"S-1-5-11":     "Authenticated Users",
	"S-1-5-32-545": `BUILTIN\Users`,
}

// windowsFileSecurity 读取文件 DACL 并判断是否只有具体主体可访问。
//
// 只做判定，不改权限：改系统 ACL 属于需要用户授权的操作。
func windowsFileSecurity(path string) (aclSummary, error) {
	// 注意：x/sys 的 GetNamedSecurityInfo 内部已经把系统堆上的 SD 释放掉，
	// 返回的是 Go 堆上的自相对副本。**不能再对它 LocalFree**——
	// 那会释放一个 Go 指针，造成堆损坏并在毫无报错的情况下崩溃。
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return aclSummary{}, err
	}

	dacl, _, err := sd.DACL()
	if err != nil {
		return aclSummary{}, err
	}

	if dacl == nil {
		// 没有 DACL 表示默认拒绝，反而是安全的
		return aclSummary{private: true, detail: "无 DACL（默认拒绝访问）"}, nil
	}

	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if name, broad := broadSIDs[sid.String()]; broad {
			return aclSummary{private: false, detail: "包含宽泛授权：" + name}, nil
		}
	}
	return aclSummary{private: true, detail: "仅具体主体可访问"}, nil
}
