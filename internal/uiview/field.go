// Package uiview 是界面消费的只读视图层。
//
// 存在的理由：界面最怕"只能拿到一个 bool"。本项目已经两次栽在这上面——
// 会话状态读不出来时被渲染成"未运行"，私钥 ACL 解析失败被判成"安全"。
// 布尔无法表达"不知道"，而"不知道"恰恰是最需要让用户看见的状态。
//
// 因此这里的每个值都带 State + Message：
//
//	State == OK          → 值可信，直接展示
//	State == Unknown     → 拿不到，说明原因，**不要**渲染成默认值
//	State == Unavailable → 环境不支持（未安装 / 能力未声明），给出下一步
//	State == Error       → 出错了，附原文
//
// 验收依据：docs/0.9.5-UI-INFORMATION-ARCHITECTURE.md §4 状态矩阵、§7 前端契约
package uiview

// State 是单个值或整个区块的状态。
type State string

const (
	// OK 值可信。
	OK State = "ok"
	// Unknown 拿不到，且原因需要说明。**不得**退化成 OK 的默认值。
	Unknown State = "unknown"
	// Unavailable 环境不支持或尚未配置（不是错误）。
	Unavailable State = "unavailable"
	// Error 操作失败。
	Error State = "error"
)

// Field 是带状态的值。
//
// 零值不是有效状态：State 为空时界面应按 Unknown 处理而不是 OK，
// 由 IsUsable() 明确表达这一点。
type Field[T any] struct {
	State   State  `json:"state"`
	Value   T      `json:"value"`
	Message string `json:"message"`
}

// NewOK 构造可信值。
func NewOK[T any](v T) Field[T] { return Field[T]{State: OK, Value: v} }

// NewUnknown 构造"拿不到"的值。
func NewUnknown[T any](msg string) Field[T] {
	return Field[T]{State: Unknown, Message: msg}
}

// NewUnavailable 构造"不支持/未配置"的值。
func NewUnavailable[T any](msg string) Field[T] {
	return Field[T]{State: Unavailable, Message: msg}
}

// NewError 构造失败值。
func NewError[T any](msg string) Field[T] {
	return Field[T]{State: Error, Message: msg}
}

// IsUsable 报告该值是否可以当作真实值展示。
//
// 只有 OK 为真。**不要**在界面里写 `if !f.Message` 之类的判断——
// 那条路径会让零值 Field 被当成可用。
func (f Field[T]) IsUsable() bool { return f.State == OK }

// Normalize 把未设置的状态收敛为 Unknown。
//
// 用于从外部（JSON、旧数据）构造 Field 时兜底，
// 避免零值 State 被界面当成"没有问题"。
func (f Field[T]) Normalize() Field[T] {
	if f.State == "" {
		f.State = Unknown
		if f.Message == "" {
			f.Message = "状态未初始化"
		}
	}
	return f
}

// CanExecute 表示状态允许用户继续操作。
//
// Unavailable 与 Error 通常不允许继续；Unknown 是否允许由具体场景决定，
// 因此这里只给"明确可以"的情形——调用方要显式处理 Unknown，
// 不给"含糊地放行"留口子。
func (f Field[T]) CanExecute() bool { return f.State == OK }
