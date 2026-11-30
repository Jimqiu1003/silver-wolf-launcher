package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// StagedRecord 是一次「下载并校验完成」的持久记录。
//
// 为什么需要记录而不是扫描目录：目录里有什么文件不能证明它是什么。
// R6-06 的原始实现靠 os.ReadDir + 字符串比较挑版本，既会选错 0.9.0/0.10.0，
// 也不排除把任何同名目录里的任意 exe 当成更新目标。
//
// 记录是「应用更新」的唯一依据：没有 Verified 记录就不允许替换。
type StagedRecord struct {
	Version   string    `json:"version"`
	AssetName string    `json:"assetName"`
	SHA256    string    `json:"sha256"` // 发布包（zip）的摘要
	ExePath   string    `json:"exePath"`
	ExeSHA256 string    `json:"exeSha256"` // 解出的可执行文件自身摘要，应用前复验
	Size      int64     `json:"size"`
	Verified  bool      `json:"verified"`
	Signed    bool      `json:"signed"` // 是否通过签名清单验证（R6-04）
	CreatedAt time.Time `json:"createdAt"`
}

const recordName = "staged.json"

// RecordPath 返回某个版本目录下的记录路径。
func RecordPath(versionDir string) string { return filepath.Join(versionDir, recordName) }

// WriteRecord 原子写入记录：先写同目录临时文件，再改名覆盖。
func WriteRecord(versionDir string, rec StagedRecord) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp := RecordPath(versionDir) + fmt.Sprintf(".%d.tmp", time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, RecordPath(versionDir)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ReadRecord 读取记录。第二个返回值为 false 表示记录不存在。
func ReadRecord(versionDir string) (StagedRecord, bool, error) {
	data, err := os.ReadFile(RecordPath(versionDir))
	if err != nil {
		if os.IsNotExist(err) {
			return StagedRecord{}, false, nil
		}
		return StagedRecord{}, false, err
	}
	var rec StagedRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return StagedRecord{}, false, fmt.Errorf("下载记录损坏（%s）: %w", RecordPath(versionDir), err)
	}
	return rec, true, nil
}

// ListRecords 列出 updates 目录下所有有效记录，按版本从高到低排序。
//
// 读不出记录或记录损坏的目录直接跳过——宁可少一个候选，也不拿不确定的东西去替换程序。
func ListRecords(root string) ([]StagedRecord, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var out []StagedRecord
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		rec, ok, err := ReadRecord(filepath.Join(root, e.Name()))
		if err != nil || !ok {
			continue
		}
		out = append(out, rec)
	}

	sort.Slice(out, func(i, j int) bool {
		// 版本比较必须用语义版本，不能用字符串：0.9.0 与 0.10.0 字典序会排反
		return Compare(out[i].Version, out[j].Version) > 0
	})
	return out, nil
}

// BestApplicable 选出可应用的最高版本记录。
//
// 只认 Verified 的记录；额外要求版本高于 current（拒绝隐式降级）。
func BestApplicable(root, current string) (StagedRecord, bool, error) {
	recs, err := ListRecords(root)
	if err != nil {
		return StagedRecord{}, false, err
	}
	for _, r := range recs {
		if !r.Verified || r.ExePath == "" {
			continue
		}
		if Compare(r.Version, current) <= 0 {
			continue
		}
		return r, true, nil
	}
	return StagedRecord{}, false, nil
}

// VerifyStaged 在应用之前重新校验暂存产物。
//
// 下载完成到用户点「应用」之间可能隔了几小时甚至更久，
// 期间文件可能被替换、被截断或被清理工具动过。应用前必须重新核对，
// 而不是相信几小时前写下的那次校验。
func VerifyStaged(rec StagedRecord) error {
	if !rec.Verified {
		return fmt.Errorf("该记录未经校验，不允许应用")
	}
	if rec.ExePath == "" {
		return fmt.Errorf("记录里没有可执行文件路径")
	}
	st, err := os.Stat(rec.ExePath)
	if err != nil {
		return fmt.Errorf("暂存的程序已不存在: %w", err)
	}
	if st.Size() == 0 {
		return fmt.Errorf("暂存的程序为空")
	}

	f, err := os.Open(rec.ExePath)
	if err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		f.Close()
		return fmt.Errorf("读取暂存程序失败: %w", err)
	}
	f.Close()

	got := hex.EncodeToString(h.Sum(nil))
	if rec.ExeSHA256 != "" && !strings.EqualFold(got, rec.ExeSHA256) {
		return fmt.Errorf("暂存的程序与记录不符，已拒绝应用\n  记录 %s\n  实际 %s", rec.ExeSHA256, got)
	}
	return verifyExecutable(rec.ExePath, "amd64")
}
