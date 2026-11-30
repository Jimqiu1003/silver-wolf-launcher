//go:build windows

package patchproxy

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ACLVerdict 是私钥文件 DACL 的三态结论。
//
// 为什么是三态而不是 bool：判断不了的时候说「安全」比说「不知道」危险得多。
// 原实现只有 private/非 private 两档，把「没有 DACL」这种最危险的情况
// 也归到了 private。
type ACLVerdict string

const (
	// ACLPrivate：DACL 存在且所有授权都给了具体主体
	ACLPrivate ACLVerdict = "private"
	// ACLBroad：存在宽泛授权，或根本没有 DACL（等于所有人完全控制）
	ACLBroad ACLVerdict = "broad"
	// ACLUnknown：读不出来或解析不了，不能断言安全
	ACLUnknown ACLVerdict = "unknown"
)

// broadSIDs 是「不该出现在私钥 ACL 里」的宽泛主体。
// Everyone / Authenticated Users / BUILTIN\Users 任一可读，私钥就等于公开。
var broadSIDs = map[string]string{
	"S-1-1-0":      "Everyone",
	"S-1-5-11":     "Authenticated Users",
	"S-1-5-32-545": `BUILTIN\Users`,
}

// aclSummary 是私钥文件 DACL 的简化结论。
type aclSummary struct {
	verdict ACLVerdict
	detail  string
}

// KeyFileACLIsPrivate 检查私钥文件是否只允许具体主体访问。
//
// 返回值 (是否私密, 说明, 错误)。**只有 verdict == ACLPrivate 才是 true**；
// 未知一律按不安全对待。
func KeyFileACLIsPrivate(path string) (bool, string, error) {
	sd, err := windowsFileSecurity(path)
	if err != nil {
		return false, "", err
	}
	return sd.verdict == ACLPrivate, sd.detail, nil
}

// windowsFileSecurity 读取文件 DACL 并给出保守结论。
//
// 只做判定，不改权限：改系统 ACL 属于需要用户授权的操作。
func windowsFileSecurity(path string) (aclSummary, error) {
	// 文件不存在与「读不出来」必须分开：前者可以初始化，后者不能当成没有。
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return aclSummary{}, err
		}
		return aclSummary{verdict: ACLUnknown, detail: "无法访问文件"}, err
	}

	// 注意：x/sys 的 GetNamedSecurityInfo 内部已经把系统堆上的 SD 释放掉，
	// 返回的是 Go 堆上的自相对副本。**不能再对它 LocalFree**——
	// 那会释放一个 Go 指针，造成堆损坏并在毫无报错的情况下崩溃。
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return aclSummary{verdict: ACLUnknown, detail: "读取安全描述符失败"}, err
	}

	dacl, _, err := sd.DACL()
	if err != nil {
		// GetSecurityDescriptorDacl 在「没有 DACL」时返回 ERROR_OBJECT_NOT_FOUND。
		//
		// **没有 DACL 等于没有任何访问控制**：任何主体都能完全访问。
		// 旧实现把这种情形写成「无 DACL（默认拒绝访问）」并判为安全，方向正好相反。
		if errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) {
			return aclSummary{
				verdict: ACLBroad,
				detail:  "没有 DACL：等同于所有人可完全访问",
			}, nil
		}
		return aclSummary{verdict: ACLUnknown, detail: "解析 DACL 失败"}, err
	}

	// 指针为空同样按「没有访问控制」处理，不按「默认拒绝」。
	if dacl == nil {
		return aclSummary{
			verdict: ACLBroad,
			detail:  "DACL 为空指针：等同于所有人可完全访问",
		}, nil
	}

	// 空 DACL（0 个 ACE）才是真正的默认拒绝。
	if dacl.AceCount == 0 {
		return aclSummary{verdict: ACLPrivate, detail: "空 DACL：默认拒绝访问"}, nil
	}

	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil || ace == nil {
			// 有一个 ACE 读不出来就不能断言「只有具体主体可访问」
			return aclSummary{verdict: ACLUnknown, detail: "存在无法解析的 ACE"}, nil
		}
		switch ace.Header.AceType {
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if name, broad := broadSIDs[sid.String()]; broad {
				return aclSummary{verdict: ACLBroad, detail: "包含宽泛授权：" + name}, nil
			}
		case windows.ACCESS_DENIED_ACE_TYPE:
			// 拒绝项不影响「是否过宽」的判断
		default:
			// 其他类型（对象 ACE 等）不解析，保守标记未知
			return aclSummary{verdict: ACLUnknown, detail: "存在未识别的 ACE 类型"}, nil
		}
	}
	return aclSummary{verdict: ACLPrivate, detail: "仅具体主体可访问"}, nil
}
