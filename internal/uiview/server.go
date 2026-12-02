package uiview

import (
	"fmt"
	"strings"
)

// ServerChannelsView 是「服务端双通道」区块的视图（U4）。
//
// 为什么不是「通道切换开关」：上游按**客户端上报的版本串**里有没有
// CNBETA / CNPROD / OSBETA / OSPROD 来分派 gateway 与热更地址，
// 版本串由游戏本体决定。启动器改不了它，给个开关只会是个改了也没用的假控件。
//
// 所以这里交付三件事，缺一不可：
//   - Channels：服务端到底声明了哪些 (区服, 通道, 平台) 组合、各自版本多少
//   - Client：当前客户端落在哪一条上——**或者明确地说判不出来**
//   - Match：两者是否对得上，同样允许「无法判定」
type ServerChannelsView struct {
	Field[ServerChannelsData]
}

// ServerChannelsData 是通道矩阵、客户端归属与匹配结论。
type ServerChannelsData struct {
	Channels []ChannelView `json:"channels"`
	// Client 当前客户端所在的通道。判不出来时是 Unknown，不是「默认正式版」。
	Client Field[ClientChannelView] `json:"client"`
	// Match 客户端与所声明通道是否对得上。无法判定是独立状态，不塞进「不匹配」。
	Match Field[MatchView] `json:"match"`
}

// ChannelView 是通道矩阵里的一行。
type ChannelView struct {
	Region   string `json:"region"`   // CN / OS
	Channel  string `json:"channel"`  // PROD / BETA
	Platform string `json:"platform"` // Win / Android / iOS
	Version  string `json:"version"`  // 4.7.0 / 4.7.55
	// IsCurrent 当前客户端是否落在这条通道上。客户端判不出来时全为 false。
	IsCurrent bool `json:"isCurrent"`
	// Message 这一行的人话说明，例如「国服正式版 · Windows · 当前客户端」。
	Message string `json:"message"`
}

// ClientChannelView 是客户端归属。Region/Channel/Platform 为空表示判不出来。
type ClientChannelView struct {
	Region   string `json:"region"`
	Channel  string `json:"channel"`
	Platform string `json:"platform"`
	Version  string `json:"version"`
}

// MatchView 是匹配结论。外层 Field 的 State 表达匹配 / 不匹配 / 无法判定：
//
//	State == OK + Matched  → 对得上
//	State == OK + !Matched → 明确对不上，Message 说明缺哪一条
//	State == Unknown       → 判不出来（不知道，不是不匹配）
//	State == Error/Unavailable → 环境层面没得判（未配置 / 读不到）
type MatchView struct {
	Matched bool `json:"matched"`
	// ServerVersion 客户端所在 (区服,通道,平台) 下服务端声明的版本；没有该通道时为空。
	ServerVersion string `json:"serverVersion"`
	Message       string `json:"message"`
}

// ChannelInput 是构造视图的输入。
//
// 刻意不复用 hsr.ChannelKey：视图层不依赖探测包，
// 上游键格式变化时界面契约不必跟着改。
// 输入须按 app 层排序（区服→通道→平台→版本降序）；匹配时取第一条命中项。
type ChannelInput struct {
	Region   string `json:"region"`
	Channel  string `json:"channel"`
	Platform string `json:"platform"`
	Version  string `json:"version"`
}

// BuildServerChannels 组合通道矩阵视图。
//
// client 由 app 层判定后传入（读版本、翻译归属），这里只负责：
// 标出当前所在通道、算出匹配结论、给出可读说明。
func BuildServerChannels(entries []ChannelInput, client Field[ClientChannelView]) ServerChannelsView {
	cur := ClientChannelView{}
	if client.IsUsable() {
		cur = client.Value
	}

	views := make([]ChannelView, 0, len(entries))
	for _, e := range entries {
		current := cur.Region != "" && cur.Channel != "" && cur.Platform != "" &&
			strings.EqualFold(cur.Region, e.Region) &&
			strings.EqualFold(cur.Channel, e.Channel) &&
			strings.EqualFold(cur.Platform, e.Platform)

		msg := channelTitle(e.Region, e.Channel, e.Platform)
		if current {
			msg += " · 当前客户端"
		}
		views = append(views, ChannelView{
			Region:    e.Region,
			Channel:   e.Channel,
			Platform:  e.Platform,
			Version:   e.Version,
			IsCurrent: current,
			Message:   msg,
		})
	}

	return ServerChannelsView{Field: NewOK(ServerChannelsData{
		Channels: views,
		Client:   client,
		Match:    matchChannel(views, client),
	})}
}

// matchChannel 判断客户端是否落在服务端声明的某条通道上。
//
// 判据是**完整版本键**：上游查 HotfixData 用的就是
// <区服><通道><平台><版本> 这个整串，版本号差一位就没有对应条目。
// 因此这里不做「同 4.7 就算匹配」的宽松比较——那是另一件事，
// 由 hsr.Compatible 负责，且只用于展示与启动闸门。
func matchChannel(views []ChannelView, client Field[ClientChannelView]) Field[MatchView] {
	if client.State != OK {
		return Field[MatchView]{
			State:   client.State,
			Message: "客户端落在哪条通道无法判定，因此没法比较匹配：" + client.Message,
		}
	}

	c := client.Value
	if c.Region == "" || c.Channel == "" {
		return NewUnknown[MatchView]("客户端版本串里没有区服/通道标记，无法判定它走哪条通道")
	}
	if c.Platform == "" {
		return NewUnknown[MatchView](fmt.Sprintf(
			"能判定通道（%s/%s），但版本串里没有平台标记，无法确定该走哪条平台通道", c.Region, c.Channel))
	}

	var hit *ChannelView
	for i := range views {
		v := &views[i]
		if strings.EqualFold(v.Region, c.Region) &&
			strings.EqualFold(v.Channel, c.Channel) &&
			strings.EqualFold(v.Platform, c.Platform) {
			hit = v
			break
		}
	}

	if hit == nil {
		return NewOK(MatchView{
			Matched: false,
			Message: missingChannelReason(views, c),
		})
	}

	if strings.EqualFold(strings.TrimSpace(c.Version), hit.Version) {
		return NewOK(MatchView{
			Matched:       true,
			ServerVersion: hit.Version,
			Message:       fmt.Sprintf("%s 与服务端声明一致（%s）", channelTitle(c.Region, c.Channel, c.Platform), hit.Version),
		})
	}

	return NewOK(MatchView{
		Matched:       false,
		ServerVersion: hit.Version,
		Message: fmt.Sprintf("该通道声明 %s，客户端是 %s；上游按完整版本键匹配，这条组合没有对应条目",
			hit.Version, emptyAsUnknown(c.Version)),
	})
}

// missingChannelReason 说清「服务端没有这条通道」，并指出该区服通道下有哪些平台。
func missingChannelReason(views []ChannelView, c ClientChannelView) string {
	var platforms []string
	for _, v := range views {
		if !strings.EqualFold(v.Region, c.Region) || !strings.EqualFold(v.Channel, c.Channel) {
			continue
		}
		seen := false
		for _, p := range platforms {
			if strings.EqualFold(p, v.Platform) {
				seen = true
				break
			}
		}
		if !seen {
			platforms = append(platforms, v.Platform)
		}
	}
	if len(platforms) == 0 {
		return fmt.Sprintf("服务端没有声明 %s/%s 这组通道", c.Region, c.Channel)
	}
	return fmt.Sprintf("服务端没有 %s/%s/%s 这条通道；该区服通道下声明了：%s",
		c.Region, c.Channel, c.Platform, strings.Join(platforms, "、"))
}

// channelTitle 把协议常量翻成人话，例如「国服正式版 · Windows」。
// 认不出的取值原样带出，不吞掉。
func channelTitle(region, channel, platform string) string {
	return regionName(region) + channelName(channel) + " · " + platformName(platform)
}

func regionName(r string) string {
	switch r {
	case "CN":
		return "国服"
	case "OS":
		return "国际服"
	default:
		return r
	}
}

func channelName(c string) string {
	switch c {
	case "PROD":
		return "正式版"
	case "BETA":
		return "测试版"
	default:
		return c
	}
}

func platformName(p string) string {
	switch p {
	case "Win":
		return "Windows"
	case "Android":
		return "Android"
	case "iOS":
		return "iOS"
	default:
		return p
	}
}

func emptyAsUnknown(s string) string {
	if strings.TrimSpace(s) == "" {
		return "未知版本"
	}
	return s
}
