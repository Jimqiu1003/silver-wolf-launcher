// Package components 定义「这个启动器由哪些组件构成」的登记表。
//
// 存在的理由：界面要回答「我本地装的是什么版本、上游有没有新版」，
// 而版本来源散在四处（exe 版本资源、文件版本、证书、程序自身常量）。
// 把「有哪些组件、各自怎么检查」集中成一份数据，界面和打包脚本读同一份。
//
// 登记表本身是嵌入的：打包后的目录里不需要额外带一个 json，
// 也就不会出现「程序更新了但登记表还是旧的」。
package components

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed components.json
var defaultManifest []byte

// Kind 描述组件的归属类型。
type Kind string

const (
	// KindSelf 是程序自身。
	KindSelf Kind = "self"
	// KindExternal 是用户自己维护的外部程序（XXMI / SRMI / 服务端）。
	KindExternal Kind = "external"
	// KindGenerated 是本程序生成的产物（根证书）。
	KindGenerated Kind = "generated"
)

// Checker 描述这个组件怎么判断有没有更新。
type Checker string

const (
	// CheckRelease 走 GitHub Releases 比对。
	CheckRelease Checker = "release"
	// CheckSelf 由本程序自己的诊断逻辑判断。
	CheckSelf Checker = "self"
	// CheckNone 不检查（来源不在我们掌握之内）。
	CheckNone Checker = "none"
)

// Component 是登记表里的一项。
type Component struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Kind   Kind    `json:"kind"`
	Source string  `json:"source"`
	Check  Checker `json:"check"`
	// Channel 是上游发布通道：留空/latest 用 /releases/latest，prod 只认 prod-* 发布。
	Channel string `json:"channel,omitempty"`
	Note    string `json:"note"`
}

// Manifest 是整份登记表。
type Manifest struct {
	Schema     int         `json:"schema"`
	Components []Component `json:"components"`
}

// Load 解析登记表。data 为 nil 时用嵌入的版本。
func Load(data []byte) (Manifest, error) {
	if len(data) == 0 {
		data = defaultManifest
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("组件登记表不是合法 JSON: %w", err)
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Default 返回嵌入的登记表。
func Default() (Manifest, error) { return Load(nil) }

// Validate 检查登记表的自洽性。
//
// 宁可启动时就报错，也不要让界面显示半份数据——组件页的每一行都来自这里。
func (m Manifest) Validate() error {
	if m.Schema != 1 {
		return fmt.Errorf("组件登记表 schema 不支持：%d", m.Schema)
	}
	if len(m.Components) == 0 {
		return fmt.Errorf("组件登记表为空")
	}
	seen := make(map[string]bool, len(m.Components))
	for i, c := range m.Components {
		if c.ID == "" {
			return fmt.Errorf("第 %d 个组件缺少 id", i+1)
		}
		if seen[c.ID] {
			return fmt.Errorf("组件 id 重复：%s", c.ID)
		}
		seen[c.ID] = true

		if c.Name == "" {
			return fmt.Errorf("组件 %s 缺少 name", c.ID)
		}
		switch c.Kind {
		case KindSelf, KindExternal, KindGenerated:
		default:
			return fmt.Errorf("组件 %s 的 kind 未知：%s", c.ID, c.Kind)
		}
		switch c.Check {
		case CheckRelease, CheckSelf, CheckNone:
		default:
			return fmt.Errorf("组件 %s 的 check 未知：%s", c.ID, c.Check)
		}
		switch c.Channel {
		case "", "latest", "prod":
		default:
			return fmt.Errorf("组件 %s 的 channel 未知：%s", c.ID, c.Channel)
		}
		if c.Check == CheckRelease && c.Source == "" {
			return fmt.Errorf("组件 %s 要求检查更新，但没有 source", c.ID)
		}
	}
	return nil
}

// SourceRepo 从 "github:owner/repo" 里取出 "owner/repo"。
func (c Component) SourceRepo() (string, bool) {
	const prefix = "github:"
	if len(c.Source) <= len(prefix) || c.Source[:len(prefix)] != prefix {
		return "", false
	}
	return c.Source[len(prefix):], true
}
