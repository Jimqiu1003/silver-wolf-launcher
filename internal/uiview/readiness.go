package uiview

// 应用级功能与就绪度（0.9.5 架构纠正的第二条轴）。
//
// 本项目有两条互不替代的轴：
//
//	能力轴   core.Capability —— 这个游戏有没有某种机制（由适配器声明）
//	就绪度轴 AppFeature/Readiness —— 后端到底做完了没有（由实现进度决定）
//
// 为什么必须分开：**声明了能力 ≠ 后端实现了功能**。把 downloads / search
// 这类共享功能塞进游戏能力，等于逼每个适配器重复声明同一件东西；反过来，
// 把"还没做"从能力里删掉，界面又会失去"这里本该有东西"的信息。
// 反面案例就在本项目：CapProfile 曾经不能声明，正是因为后端没实现——
// 当时若强行声明，界面会给出一个点进去空白可用的页面。
//
// 依据：docs/0.9.5/CAPABILITY-ARCHITECTURE-ADR.md 决策一 / 决策四

// AppFeature 是与具体游戏无关的应用级功能。
//
// 不依赖任何适配器：所有游戏共享同一份实现，新增游戏不需要为它们重写一遍。
type AppFeature string

const (
	FeatureLibrary    AppFeature = "library"
	FeatureDownloads  AppFeature = "downloads"
	FeatureUpdates    AppFeature = "updates"
	FeatureActivity   AppFeature = "activity"
	FeatureSearch     AppFeature = "search"
	FeatureLogs       AppFeature = "logs"
	FeatureSettings   AppFeature = "settings"
	FeatureComponents AppFeature = "components"
	FeaturePackages   AppFeature = "packages"
)

// Readiness 是整个功能的就绪度（不是单个值的状态）。
//
// 与 Field.State 的区别：Field.State 说的是"这个值拿不到"，
// Readiness 说的是"这个功能现在能不能用、为什么不能用"。
// 两者不合并——一个就绪的功能也可能某个字段读不出来。
type Readiness string

const (
	// ReadySupported 后端完整，可以正常使用。
	ReadySupported Readiness = "supported"
	// ReadyNotConfigured 后端有，但缺路径、端口之类的配置。
	ReadyNotConfigured Readiness = "not-configured"
	// ReadyUnavailable 环境不满足（未安装、服务未启动）。
	ReadyUnavailable Readiness = "unavailable"
	// ReadyUnsupported 当前游戏的能力不覆盖它。
	ReadyUnsupported Readiness = "unsupported"
	// ReadyNotImplemented 能力有声明，后端还没有实现。
	//
	// 这一项**不出现在导航里**（不是灰掉）：灰掉暗示"再配一下就能用"，
	// 而真相是"还没做"。见 Navigable。
	ReadyNotImplemented Readiness = "not-implemented"
)

// FeatureStatus 是一个功能的就绪度结论。
type FeatureStatus struct {
	Feature   AppFeature `json:"feature"`
	Readiness Readiness  `json:"readiness"`
	// Message 是可展示的原因，界面直接把它显示在功能旁边。
	Message string `json:"message"`
}

// Navigable 报告该功能是否应该出现在导航里。
//
// 只有 not-implemented 被排除，其余状态都留入口：
// 未配置 / 环境不满足时的页面是**行动指引**（告诉用户去设置什么），
// 藏起来等于把问题藏起来。
func (s FeatureStatus) Navigable() bool {
	return s.Readiness != ReadyNotImplemented
}

// FeaturesView 是「应用级功能就绪度」区块的视图。
type FeaturesView struct {
	Field[[]FeatureStatus]
}

// BuildFeatures 把登记表转成视图。
//
// 空登记表返回 Unavailable 而不是空的 OK：一个功能都没登记说明调用方走错了路，
// 而不是"当前没有功能"。
func BuildFeatures(inputs []FeatureStatus) FeaturesView {
	if len(inputs) == 0 {
		return FeaturesView{Field: NewUnavailable[[]FeatureStatus]("没有登记任何应用级功能")}
	}
	out := make([]FeatureStatus, 0, len(inputs))
	for _, in := range inputs {
		// 漏填就绪度按 not-implemented 处理：登记不全时界面显示"还没做"，
		// 而不是乐观地显示"可用"。乐观的默认值正是本包开头反对的那件事。
		if in.Readiness == "" {
			in.Readiness = ReadyNotImplemented
			if in.Message == "" {
				in.Message = "就绪度未登记"
			}
		}
		out = append(out, in)
	}
	return FeaturesView{Field: NewOK(out)}
}

// DefaultFeatureStatuses 是当前真实实现下的就绪度登记表。
//
// 手工维护，因此必须诚实——**按代码现状填，不按计划填**：
// 计划里的功能写成 supported，界面就会给出一个空白页面。
// 每一项后面都注明了依据，改之前先去核对那份实现还在不在。
func DefaultFeatureStatuses() []FeatureStatus {
	return []FeatureStatus{
		// 依据：Launcher.Games()（views.go）返回带四态安装情况的游戏列表。
		{Feature: FeatureLibrary, Readiness: ReadySupported,
			Message: "游戏库可用：已注册游戏与安装探测走适配器注册表"},

		// 依据：internal/downloads（队列 + 断点续传 + SHA256 四态校验）与 uiview/downloads.go。
		{Feature: FeatureDownloads, Readiness: ReadySupported,
			Message: "下载队列可用：断点续传按 If-Range 校验，完成后比对 SHA256"},

		// 依据：CheckUpdate / DownloadUpdate / ApplyUpdate（update.go）+ R6-04 签名清单。
		{Feature: FeatureUpdates, Readiness: ReadySupported,
			Message: "更新检查、下载与 Ed25519 签名校验可用；替换程序需先结束会话"},

		// 依据：0.9.5 补入的写入点（会话、服务端、组件检查、Profile、MOD）
		// + 原有下载写入点，Activity() 读 operations 表。
		{Feature: FeatureActivity, Readiness: ReadySupported,
			Message: "活动记录已接入下载、会话、服务端切换、组件检查、Profile 与 MOD 启停"},

		// 依据：全仓库没有搜索实现（BACKEND-GAP-REPORT §4）。
		// 这是"还没做"，不是"没配置"——入口应隐藏。
		{Feature: FeatureSearch, Readiness: ReadyNotImplemented,
			Message: "全局搜索尚未实现：没有表、服务与视图契约"},

		// 依据：SessionLog / ProxyLog（launcher.go）。
		{Feature: FeatureLogs, Readiness: ReadySupported,
			Message: "日志可读：会话日志与代理日志支持按行数取尾部"},

		// 依据：SaveSettings（逐项校验后才落盘）。
		{Feature: FeatureSettings, Readiness: ReadySupported,
			Message: "设置可用：保存前逐项校验路径、端口与注入开关"},

		// 依据：CheckComponents / resolveComponents（组件登记表 + 本地状态）。
		{Feature: FeatureComponents, Readiness: ReadySupported,
			Message: "组件页可用：本地状态来自登记表，上游版本需手动检查"},

		// 依据：Packages()。skipped 已接 XXMI 配置的 skipped_version
		// （app/views.go 的 xxmiPackageKey 映射），所以"已跳过某版本"能显示出来。
		// 只有 XXMI 里没有对应包的组件（ca / cyrenehook / server）仍留空，
		// 那是上游没有这个信息，不是本项目没接。
		{Feature: FeaturePackages, Readiness: ReadySupported,
			Message: "组件与包可用；「已跳过版本」来自 XXMI 配置，未登记的组件没有这项信息"},
	}
}
