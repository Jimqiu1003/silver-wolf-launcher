package update

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// PE 校验。
//
// 原实现只查两个字节 "MZ"，于是任何以 MZ 开头的垃圾都能被当作合格的新程序装上去。
// 这里做真正的最低限度检查：DOS 头 → PE 签名 → 目标架构 → 映像大小。
//
// 说明：这不是安全校验（安全性由签名清单负责，见 R6-04），
// 而是「别把明显不是程序的东西换上去」的合理性检查。

const (
	// PE32+ 的 Machine 值
	machineAMD64 = 0x8664
	machineARM64 = 0xAA64
	// 可选头 Magic
	pe32PlusMagic = 0x20B
)

// verifyExecutable 校验一个文件是目标架构的 PE32+ 可执行文件。
func verifyExecutable(path, wantArch string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() < 512 {
		return fmt.Errorf("文件太小，不可能是可执行文件（%d 字节）", st.Size())
	}

	head := make([]byte, 0x40)
	if _, err := io.ReadFull(f, head); err != nil {
		return fmt.Errorf("读取 DOS 头失败: %w", err)
	}
	if head[0] != 'M' || head[1] != 'Z' {
		return fmt.Errorf("不是 PE 文件（缺少 MZ 头）")
	}

	// e_lfanew 在 0x3C，指向 PE 签名
	peOff := int64(binary.LittleEndian.Uint32(head[0x3C:0x40]))
	if peOff < 0x40 || peOff > st.Size()-24 {
		return fmt.Errorf("PE 头偏移非法（%d）", peOff)
	}

	sig := make([]byte, 24)
	if _, err := f.ReadAt(sig, peOff); err != nil {
		return fmt.Errorf("读取 PE 头失败: %w", err)
	}
	if sig[0] != 'P' || sig[1] != 'E' || sig[2] != 0 || sig[3] != 0 {
		return fmt.Errorf("PE 签名缺失")
	}

	machine := binary.LittleEndian.Uint16(sig[4:6])
	if wantArch == "amd64" && machine != machineAMD64 {
		return fmt.Errorf("架构不符：期望 amd64（0x8664），实际 0x%04X", machine)
	}
	if wantArch == "arm64" && machine != machineARM64 {
		return fmt.Errorf("架构不符：期望 arm64（0xAA64），实际 0x%04X", machine)
	}

	// PE 头后面紧跟可选头；Magic 必须以 PE32+ 开头
	optOff := peOff + 24
	opt := make([]byte, 4)
	if _, err := f.ReadAt(opt, optOff); err != nil {
		return fmt.Errorf("读取可选头失败: %w", err)
	}
	if magic := binary.LittleEndian.Uint16(opt[0:2]); magic != pe32PlusMagic {
		return fmt.Errorf("不是 PE32+ 映像（Magic 0x%03X）", magic)
	}
	return nil
}
