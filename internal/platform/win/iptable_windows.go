//go:build windows

package win

import (
	"encoding/binary"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IP 端点表（TCP / UDP）的统一读取。
//
// 为什么不用 netstat：界面每两秒刷新一次状态，netstat 每次调用都会创建一个
// 控制台进程，在 GUI 里就是每两秒弹一个黑框。这些表是内核里的数据结构，
// 读它们不产生进程，也不发起任何网络连接。
//
// 为什么不用「拨号探测」：对端没在监听时，connect 要等到超时才返回；
// 而查监听表是常数时间，也不会在服务端日志里留下无意义的连接记录。

var (
	modIphlpapi             = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = modIphlpapi.NewProc("GetExtendedTcpTable")
	procGetExtendedUdpTable = modIphlpapi.NewProc("GetExtendedUdpTable")
)

const (
	afInet = 2

	// 这两组枚举值不同，容易搞混：
	//   TCP_TABLE_OWNER_PID_LISTENER = 3
	//   UDP_TABLE_OWNER_PID          = 1
	tcpTableOwnerPIDListener    = 3
	tcpTableOwnerPIDConnections = 4
	udpTableOwnerPID            = 1

	// MIB_TCPROW_OWNER_PID：state, addr, port, raddr, rport, pid
	// 端口偏移 8，持有者 PID 偏移 20。
	tcpRowSize  = 24
	tcpPortOff  = 8
	tcpOwnerOff = 20
	// MIB_UDPROW_OWNER_PID：addr, port, pid
	// 端口偏移 4，持有者 PID 偏移 8。
	udpRowSize  = 12
	udpPortOff  = 4
	udpOwnerOff = 8
)

// TCPOwner 返回监听某个 TCP 端口的进程 PID。
//
// 「端口有人监听」不等于「是我们的服务端在监听」。拿到 PID 才能确认归属，
// 否则会把流量转发给一个陌生进程，然后只看到一堆 TLS 失败。
func TCPOwner(port int) (uint32, bool) {
	if port <= 0 || port > 65535 {
		return 0, false
	}
	owners, err := listenOwners(procGetExtendedTcpTable, tcpTableOwnerPIDListener, tcpRowSize, tcpPortOff, tcpOwnerOff)
	if err != nil {
		return 0, false
	}
	pid, ok := owners[uint16(port)]
	return pid, ok
}

// UDPOwner 返回监听某个 UDP 端口的进程 PID。
func UDPOwner(port int) (uint32, bool) {
	if port <= 0 || port > 65535 {
		return 0, false
	}
	owners, err := listenOwners(procGetExtendedUdpTable, udpTableOwnerPID, udpRowSize, udpPortOff, udpOwnerOff)
	if err != nil {
		return 0, false
	}
	pid, ok := owners[uint16(port)]
	return pid, ok
}

// IsTCPListening 判断本机是否有进程在监听某个 TCP 端口。
func IsTCPListening(port int) bool {
	_, ok := TCPOwner(port)
	return ok
}

// IsUDPListening 判断本机是否有进程在监听某个 UDP 端口。
func IsUDPListening(port int) bool {
	_, ok := UDPOwner(port)
	return ok
}

// listenOwners 读取端点表并返回「端口 → 持有者 PID」。
//
// 布局：DWORD dwNumEntries，随后是连续的定长行；
// TCP 与 UDP 的行结构不同：TCP 多一个 dwState 在最前，所以端口偏移不一样
// （端口 TCP 8 / UDP 4，PID TCP 20 / UDP 8）。写错偏移的后果是「永远查不到」，而不是报错。
// dwLocalPort 的低两字节按网络字节序存放端口。
func listenOwners(proc *windows.LazyProc, class uintptr, rowSize, portOff, ownerOff int) (map[uint16]uint32, error) {
	buf, err := extendedTable(proc, class)
	if err != nil {
		return nil, err
	}

	out := make(map[uint16]uint32)
	if len(buf) < 4 {
		return out, nil
	}
	count := binary.LittleEndian.Uint32(buf[0:4])
	for i := uint32(0); i < count; i++ {
		off := 4 + int(i)*rowSize
		if off+rowSize > len(buf) {
			break
		}
		port := binary.BigEndian.Uint16(buf[off+portOff : off+portOff+2])
		pid := binary.LittleEndian.Uint32(buf[off+ownerOff : off+ownerOff+4])
		out[port] = pid
	}
	return out, nil
}

// extendedTable 完成「先问大小、再取数据」的两段式调用。
func extendedTable(proc *windows.LazyProc, class uintptr) ([]byte, error) {
	var size uint32
	r, _, _ := proc.Call(
		0,
		uintptr(unsafe.Pointer(&size)),
		0,
		afInet,
		class,
		0,
	)
	if r == 0 && size == 0 {
		return nil, nil // 没有端点
	}
	if size == 0 {
		return nil, windows.ERROR_INSUFFICIENT_BUFFER
	}

	buf := make([]byte, size)
	r, _, e := proc.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
		afInet,
		class,
		0,
	)
	if r != 0 {
		return nil, e
	}
	return buf[:size], nil
}

// ConnectedToLoopback 只匹配指定进程已建立的 127.0.0.1 连接。
// 端点匹配不能说明请求的内容或最终去向。取表失败时不做推断。
func ConnectedToLoopback(pid int, ports []uint16) bool {
	if pid <= 0 || len(ports) == 0 {
		return false
	}
	buf, err := extendedTable(procGetExtendedTcpTable, tcpTableOwnerPIDConnections)
	if err != nil || len(buf) < 4 {
		return false
	}
	n := binary.LittleEndian.Uint32(buf)
	for row := buf[4:]; n > 0 && len(row) >= tcpRowSize; row = row[tcpRowSize:] {
		n--
		if binary.LittleEndian.Uint32(row) != 5 || // MIB_TCP_STATE_ESTAB
			binary.LittleEndian.Uint32(row[tcpOwnerOff:]) != uint32(pid) ||
			binary.BigEndian.Uint32(row[12:]) != 0x7f000001 {
			continue
		}
		for _, port := range ports {
			if port == binary.BigEndian.Uint16(row[16:]) {
				return true
			}
		}
	}
	return false
}
