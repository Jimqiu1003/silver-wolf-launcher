package update

import (
	"encoding/binary"
	"testing"
)

// syntheticPE 造一个结构上合法的 PE32+ AMD64 映像头，供测试使用。
//
// 为什么要这个：R6-05 之前只检查两个字节 "MZ"，于是 "MZ fake payload" 也能通过。
// 收紧之后，测试夹具必须是真结构，否则等于在测试里放行假程序。
// 这不是在迁就实现——它恰好证明了新的校验确实在起作用。
func syntheticPE(payload []byte) []byte {
	const peOff = 0x80

	buf := make([]byte, peOff+24+64+len(payload))
	if len(buf) < 512 {
		buf = append(buf, make([]byte, 512-len(buf))...)
	}

	// DOS 头
	buf[0], buf[1] = 'M', 'Z'
	binary.LittleEndian.PutUint32(buf[0x3C:0x40], peOff)

	// PE 签名
	copy(buf[peOff:], "PE\x00\x00")

	// IMAGE_FILE_HEADER
	binary.LittleEndian.PutUint16(buf[peOff+4:], machineAMD64) // Machine
	binary.LittleEndian.PutUint16(buf[peOff+6:], 1)            // NumberOfSections
	binary.LittleEndian.PutUint16(buf[peOff+20:], 0xF0)        // SizeOfOptionalHeader

	// IMAGE_OPTIONAL_HEADER（PE32+）
	opt := peOff + 24
	binary.LittleEndian.PutUint16(buf[opt:], pe32PlusMagic)
	binary.LittleEndian.PutUint32(buf[opt+16:], 0x1000) // AddressOfEntryPoint
	binary.LittleEndian.PutUint32(buf[opt+56:], 0x4000) // SizeOfImage

	if len(payload) > 0 {
		copy(buf[len(buf)-len(payload):], payload)
	}
	return buf
}

// mustReject 断言某个函数对给定字节返回错误。
func mustReject(t *testing.T, name string, fn func() error) {
	t.Helper()
	if err := fn(); err == nil {
		t.Errorf("%s: 应被拒绝但通过了", name)
	}
}
