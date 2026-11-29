//go:build windows

package win

import (
	"encoding/binary"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modIphlpapi             = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedUdpTable = modIphlpapi.NewProc("GetExtendedUdpTable")
)

const (
	// UDP_TABLE_OWNER_PID 是 UDP 的表类型编号（与 TCP 的不同，TCP 是 3）。
	udpTableOwnerPID = 1
	afInet           = 2
)

// IsUDPListening 判断本机是否在监听某个 UDP 端口。
//
// 用 GetExtendedUdpTable 而不是 netstat：界面每两秒刷新一次状态，
// 而 netstat 每次调用都会创建一个控制台进程——在 GUI 里就是每两秒弹一个黑框。
// 这里只读内核的 UDP 端点表，纯内存，无进程。
func IsUDPListening(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	ports, err := udpListenPorts()
	if err != nil {
		return false
	}
	return ports[uint16(port)]
}

// udpListenPorts 返回所有处于监听状态的 UDP 端口集合。
//
// GetExtendedUdpTable 要求两段式调用：先传空缓冲拿到所需大小，
// 再按该大小分配后重试。
func udpListenPorts() (map[uint16]bool, error) {
	var size uint32

	r, _, _ := procGetExtendedUdpTable.Call(
		0,
		uintptr(unsafe.Pointer(&size)),
		0,
		afInet,
		udpTableOwnerPID,
		0,
	)
	// 预期返回 ERROR_INSUFFICIENT_BUFFER 并填好 size。
	if r == 0 && size == 0 {
		return map[uint16]bool{}, nil
	}
	if size == 0 {
		return nil, windows.ERROR_INSUFFICIENT_BUFFER
	}

	buf := make([]byte, size)
	r, _, e := procGetExtendedUdpTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
		afInet,
		udpTableOwnerPID,
		0,
	)
	if r != 0 {
		return nil, e
	}

	// 布局：DWORD dwNumEntries，随后是连续的
	// MIB_UDPROW_OWNER_PID { DWORD dwLocalAddr; DWORD dwLocalPort; DWORD dwOwningPid; }
	out := make(map[uint16]bool)
	if len(buf) < 4 {
		return out, nil
	}
	count := binary.LittleEndian.Uint32(buf[0:4])
	const rowSize = 12
	for i := uint32(0); i < count; i++ {
		off := 4 + int(i)*rowSize
		if off+rowSize > len(buf) {
			break
		}
		// dwLocalPort 的低两字节按网络字节序存放端口。
		port := binary.BigEndian.Uint16(buf[off+4 : off+6])
		out[port] = true
	}
	return out, nil
}
