package win

import (
	"encoding/binary"
	"errors"
)

// Listeners is a single snapshot of IPv4 listeners. Keep all rows: for a
// reused port a map containing just the last PID would hide a conflict.
type Listeners struct {
	TCP, UDP map[int][]Listener
}
type Listener struct {
	PID   int
	Local bool
}

// ReadListeners reports errors instead of treating an inaccessible table as
// an empty one. A busy port is never by itself evidence of server readiness.
func ReadListeners() (Listeners, error) {
	tcp, err := extendedTable(procGetExtendedTcpTable, tcpTableOwnerPIDListener)
	if err != nil {
		return Listeners{}, err
	}
	udp, err := extendedTable(procGetExtendedUdpTable, udpTableOwnerPID)
	if err != nil {
		return Listeners{}, err
	}
	t, err := parseListeners(tcp, tcpRowSize, tcpPortOff, tcpOwnerOff)
	if err != nil {
		return Listeners{}, err
	}
	u, err := parseListeners(udp, udpRowSize, udpPortOff, udpOwnerOff)
	return Listeners{t, u}, err
}

func parseListeners(buf []byte, row, portOff, ownerOff int) (map[int][]Listener, error) {
	result := make(map[int][]Listener)
	if len(buf) == 0 {
		return result, nil
	}
	if len(buf) < 4 || uint64(binary.LittleEndian.Uint32(buf)) > uint64((len(buf)-4)/row) {
		return nil, errors.New("网络端点表不完整")
	}
	count := int(binary.LittleEndian.Uint32(buf))
	for i := 0; i < count; i++ {
		b := buf[4+i*row:]
		port := int(binary.BigEndian.Uint16(b[portOff:]))
		local := binary.BigEndian.Uint32(b[portOff-4:]) == 0x7f000001
		pid := int(binary.LittleEndian.Uint32(b[ownerOff:]))
		result[port] = append(result[port], Listener{pid, local})
	}
	return result, nil
}
