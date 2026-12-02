# P0 — 游戏能力映射（导航项 ← 适配器能力）

审计基线：`1edcb81`。实测来源：`internal/core/adapter.go` 的能力枚举、
`internal/adapters/hsr/adapter.go` 的声明、`internal/uiview/games.go` 的 `missingCaps`。

---

## 1. 现有能力枚举（5 项）

| 能力常量 | 字符串 | 含义 | HSR 是否声明 |
|---|---|---|---|
| `CapPrivateServer` | `private-server` | 有私服链路 | ✅ |
| `CapModInjection` | `mod-injection` | 支持 MOD 注入 | ✅ |
| `CapProfile` | `profile` | 支持 Profile 切换 | ❌ **未声明**（U3/U5 未实现） |
| `CapNetworkHook` | `network-hook` | 需要 MITM 重定向 | ✅ |
| `CapExternalServer` | `external-server` | 由启动器管理外部服务端 | ✅ |

**HSR 实测能力**：`private-server, mod-injection, network-hook, external-server`（4 项）。

`CapProfile` 刻意未声明——`internal/adapters/hsr/adapter_test.go` 里有一条测试
断言"Profile 尚未实现，不应声明"。U5 实现 Profile 后才能加。

---

## 2. 目标导航项 ↔ 能力映射

任务书 §4 要求"按实际能力生成导航项，不支持的功能不显示"。
但**目标导航有 8 个游戏工作区页面，现有能力只有 5 个**，无法一一对应。

| 导航项 | 能否用现有能力门控 | 建议 |
|---|---|---|
| Dashboard | ❌ 无对应能力 | 始终显示（每个游戏必须有首页） |
| Profiles | ✅ `profile` | 门控：未实现 Profile 的游戏不显示 |
| Mods | ✅ `mod-injection` | 门控 |
| Components | ❌ 无对应能力 | 始终显示（组件是所有游戏通用的） |
| Packages | ❌ 无对应能力 | 始终显示 |
| Server | ✅ `external-server` | 门控 |
| Game Settings | ❌ 无对应能力 | 始终显示 |
| Logs | ❌ 无对应能力 | 始终显示 |
| **（现有）Network** | ✅ `network-hook` | 目标 IA 里没有 Network，需决定归属 |

### 2.1 Network 页面的去向（需决策）

现有 `Network.svelte` 承载代理启停与证书状态，由 `network-hook` 门控。
0.9.5 的目标 IA 里**没有 Network 这一项**。三个可能：

1. 并入 Server（私服链路的一部分）
2. 并入 Game Settings（作为该游戏的网络配置）
3. 保留为第 9 个游戏工作区页面

任务书未指定。**需要决定**，否则实现时会随意处置现有功能。

---

## 3. 通用能力 vs 游戏专属

| 层 | 内容 | 是否随游戏变化 |
|---|---|---|
| 全局工作区 | Game Library / Downloads / Updates / Activity / Global Settings | 否 |
| 游戏工作区 | 上表 8 项 | 是（门控决定显示与否） |

**关键约束**（任务书 §4）：切换游戏 **不得**终止或重置后台任务，
**不得**自动启动或停止游戏，且要**保留每个游戏的导航状态**。

这意味着前端需要一个"每游戏独立的路由栈"：
`Map<gameId, route>`，而不是单一 `tab` 变量。

---

## 4. 多游戏扩展性检查

按 ADR-010，新增游戏 = 新增 adapter + 数据，不改 core。当前是否成立：

| 检查项 | 结果 | 证据 |
|---|---|---|
| core 不 import 任何游戏包 | ✅ | `core/depguard_test.go` |
| 新增 adapter 不改 core | ✅ | `adapters/registry_test.go` 的 fake 游戏测试 |
| 能力驱动导航可扩展 | ⚠️ | 现有 5 个能力不足以覆盖 8 个页面（见 §2） |
| 前端按能力过滤入口 | ❌ 未实现 | 当前 `App.svelte` 硬编码 5 项 |

**结论**：后端扩展性成立，前端尚未利用。P2 要在前端实现按 `missingCapabilities` 过滤。

---

## 5. 未来游戏的能力预告（不实现，仅记录）

按 U0 盘点的上游事实：

| 游戏 | importer | 预计能力 |
|---|---|---|
| 原神（GIMI） | GIMI | mod-injection、可能无 private-server |
| 绝区零（ZZMI） | ZZMI | mod-injection |
| 鸣潮（WWMI） | WWMI | mod-injection |
| HSR（SRMI） | SRMI | 全部 4 项（已实现） |

**不为这些游戏设计字段**（ADR-010 的约束：接口只抽 HSR 真实用到的能力）。
上表仅用于确认"能力门控"这个机制足够表达差异。

---

## 6. 需要决策的事项

| # | 事项 | 影响 |
|---|---|---|
| 1 | 是否扩充能力枚举（如 `component`、`package`、`logging`） | 决定 4 个页面能否门控 |
| 2 | Network 页面并入哪里 | 影响 IA 与现有功能归属 |
| 3 | `profile` 能力何时声明 | 当前未声明，Profiles 页面现在无法显示 |
| 4 | 导航状态持久化范围（会话内 vs 跨启动） | 影响存储设计 |
