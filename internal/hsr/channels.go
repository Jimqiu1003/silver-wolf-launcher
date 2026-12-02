package hsr

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 服务端通道矩阵（U4 双通道）。
//
// 背景：上游 WebServer\Handler\QueryGatewayHandler.cs 拿到客户端上报的版本串后，
// 看里面是 CNBETA / CNPROD / OSBETA / OSPROD 哪一组来决定 dispatch 到哪套
// gateway / 热更地址（Common\Configuration\HotfixContainer.cs 里那四组常量）。
// 版本串由游戏本体决定，**启动器改不了**——所以这里做的是「看得见 + 判得准」，
// 不是给用户一个切通道的开关。
//
// 通道声明的唯一权威是运行期生成的 Config/Hotfix.json：键名形如
// <区服><通道><平台><版本>，例如 CNPRODWin4.7.0、OSBETAAndroid4.7.55。
// Config.json 里的 EnvType 是区服环境类型（ServerRegion），不是通道开关，
// 不要拿它推断通道。
const (
	RegionCN = "CN"
	RegionOS = "OS"

	ChannelBeta = "BETA"
	ChannelProd = "PROD"

	PlatformWin     = "Win"
	PlatformAndroid = "Android"
	PlatformIOS     = "iOS"
)

// ChannelKey 是服务端声明支持的一条 (区服, 通道, 平台, 版本) 组合。
type ChannelKey struct {
	Region   string
	Channel  string
	Platform string
	Version  string
}

// Hotfix 读取的两类失败。调用方靠它们区分「服务端还没跑过」与「文件坏了」，
// 两者的界面措辞完全不同（见 app/server_channels.go）。
var (
	// ErrHotfixMissing Hotfix.json 不存在：服务端从未启动过，还没生成它。
	ErrHotfixMissing = fmt.Errorf("Hotfix.json 不存在: %w", fs.ErrNotExist)
	// ErrHotfixCorrupt 文件在，但读不出任何可识别的通道键。
	ErrHotfixCorrupt = errors.New("Hotfix.json 里没有可识别的通道键")
)

// IsHotfixMissing 报告错误是否属于「Hotfix.json 不存在」。
func IsHotfixMissing(err error) bool {
	return errors.Is(err, ErrHotfixMissing) || errors.Is(err, fs.ErrNotExist)
}

// IsHotfixCorrupt 报告错误是否属于「文件在但内容不可用」。
func IsHotfixCorrupt(err error) bool { return errors.Is(err, ErrHotfixCorrupt) }

// ParseChannels 解析 <dir>/Config/Hotfix.json，返回服务端声明的全部通道组合。
//
// 认不出来的键**跳过而不是报错**：上游随时可能加新平台或新通道（Xbox、Epic……），
// 一条不认识的键不该让整份声明变成「坏的」。只有一条都认不出来才算坏文件。
//
// 排序固定为 区服 → 通道 → 平台 → 版本降序，见 sortChannels。
func ParseChannels(dir string) ([]ChannelKey, error) {
	path := filepath.Join(dir, "Config", "Hotfix.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w（%s）", ErrHotfixMissing, path)
		}
		return nil, fmt.Errorf("读取 %s 失败: %w", path, err)
	}

	var raw struct {
		HotfixData map[string]json.RawMessage `json:"HotfixData"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%w（%s）: %v", ErrHotfixCorrupt, path, err)
	}

	out := make([]ChannelKey, 0, len(raw.HotfixData))
	for key := range raw.HotfixData {
		if ck, ok := parseChannelKey(key); ok {
			out = append(out, ck)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w（%s）", ErrHotfixCorrupt, path)
	}
	sortChannels(out)
	return out, nil
}

// parseChannelKey 把 CNPRODWin4.7.0 拆成 (CN, PROD, Win, 4.7.0)。
//
// 区服与通道必须出现在键首：键是上游按固定格式拼出来的，
// 随便在别处匹配 CNPROD 会把脏键当成有效声明。
func parseChannelKey(key string) (ChannelKey, bool) {
	var ck ChannelKey
	switch {
	case strings.HasPrefix(key, RegionCN+ChannelBeta):
		ck.Region, ck.Channel = RegionCN, ChannelBeta
	case strings.HasPrefix(key, RegionCN+ChannelProd):
		ck.Region, ck.Channel = RegionCN, ChannelProd
	case strings.HasPrefix(key, RegionOS+ChannelBeta):
		ck.Region, ck.Channel = RegionOS, ChannelBeta
	case strings.HasPrefix(key, RegionOS+ChannelProd):
		ck.Region, ck.Channel = RegionOS, ChannelProd
	default:
		return ChannelKey{}, false
	}

	rest := key[len(ck.Region)+len(ck.Channel):]
	switch {
	case strings.HasPrefix(rest, PlatformAndroid):
		ck.Platform, rest = PlatformAndroid, rest[len(PlatformAndroid):]
	case strings.HasPrefix(rest, PlatformIOS):
		ck.Platform, rest = PlatformIOS, rest[len(PlatformIOS):]
	case strings.HasPrefix(rest, PlatformWin):
		ck.Platform, rest = PlatformWin, rest[len(PlatformWin):]
	default:
		return ChannelKey{}, false
	}

	if !looksLikeVersion(rest) {
		return ChannelKey{}, false
	}
	ck.Version = rest
	return ck, true
}

// sortChannels 定死输出顺序：区服 → 通道 → 平台 → 版本降序。
//
// 正式版排在测试版前、Windows 排在移动端前，是因为界面按这个顺序读最顺；
// 排序必须稳定，否则同一个服务端两次刷新可能换顺序，前端列表会跳。
// 版本比较复用 compareVersion，不另写一套。
func sortChannels(list []ChannelKey) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if ra, rb := regionRank(a.Region), regionRank(b.Region); ra != rb {
			return ra < rb
		}
		if ca, cb := channelRank(a.Channel), channelRank(b.Channel); ca != cb {
			return ca < cb
		}
		if pa, pb := platformRank(a.Platform), platformRank(b.Platform); pa != pb {
			return pa < pb
		}
		return compareVersion(a.Version, b.Version) > 0
	})
}

func regionRank(r string) int {
	switch r {
	case RegionCN:
		return 0
	case RegionOS:
		return 1
	default:
		return 9
	}
}

func channelRank(c string) int {
	switch c {
	case ChannelProd:
		return 0
	case ChannelBeta:
		return 1
	default:
		return 9
	}
}

func platformRank(p string) int {
	switch p {
	case PlatformWin:
		return 0
	case PlatformAndroid:
		return 1
	case PlatformIOS:
		return 2
	default:
		return 9
	}
}

// ClientChannel 是从客户端版本串里读出的通道归属。
//
// Region / Channel / Platform 留空表示「认不出来」，**不是**「默认正式版」。
// 把「不知道」当成「正式版」正是本项目反复踩的坑（见 uiview/field.go 包注释）。
type ClientChannel struct {
	Region   string
	Channel  string
	Platform string
	Version  string
}

// ErrChannelUndetermined 表示版本串里没有区服/通道标记，判不出归属。
var ErrChannelUndetermined = errors.New("客户端版本串里没有区服/通道标记，无法判定所属通道")

// ParseClientChannel 判定客户端版本串落在哪条通道。
//
// 客户端版本可能是 CNPRODWin4.7.0 这种带标记的串，也可能只是 4.7.0。
// 前者判得出区服/通道/平台；后者只有版本号——此时返回 ErrChannelUndetermined，
// 并尽力把 Version 填上（还能比版本线），但 Region/Channel 保持空。
func ParseClientChannel(raw string) (ClientChannel, error) {
	s := strings.TrimSpace(raw)
	ck := ClientChannel{Version: trailingVersion(s)}

	switch {
	case strings.Contains(s, RegionCN+ChannelBeta):
		ck.Region, ck.Channel = RegionCN, ChannelBeta
	case strings.Contains(s, RegionCN+ChannelProd):
		ck.Region, ck.Channel = RegionCN, ChannelProd
	case strings.Contains(s, RegionOS+ChannelBeta):
		ck.Region, ck.Channel = RegionOS, ChannelBeta
	case strings.Contains(s, RegionOS+ChannelProd):
		ck.Region, ck.Channel = RegionOS, ChannelProd
	}

	switch {
	case strings.Contains(s, PlatformAndroid):
		ck.Platform = PlatformAndroid
	case strings.Contains(s, PlatformIOS):
		ck.Platform = PlatformIOS
	case strings.Contains(s, PlatformWin):
		ck.Platform = PlatformWin
	}

	if ck.Region == "" || ck.Channel == "" {
		return ck, ErrChannelUndetermined
	}
	return ck, nil
}

// trailingVersion 取串尾的版本号，例如 CNPRODWin4.7.0 → 4.7.0。
// 取不到返回空串（不猜）。
func trailingVersion(s string) string {
	start := len(s)
	for start > 0 {
		r := s[start-1]
		if (r >= '0' && r <= '9') || r == '.' {
			start--
			continue
		}
		break
	}
	v := s[start:]
	if !looksLikeVersion(v) || !strings.Contains(v, ".") {
		return ""
	}
	return v
}

// looksLikeVersion 只接受「数字与点」且至少含一位数字的串。
func looksLikeVersion(s string) bool {
	if s == "" {
		return false
	}
	digits := 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '.':
		default:
			return false
		}
	}
	return digits > 0
}
