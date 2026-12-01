# 能力架构 ADR（B-4 的正式裁决）

- 状态：**提案，待架构评审接受**
- 日期：2026-12-01
- 取代：`P0-GAME-CAPABILITY-MAP.md` §2 的"需要扩充能力枚举"结论
- 影响：`frontend/src/lib/nav.ts` 的 `capability` 字段

---

## Context

B-4 的问题是：现有 5 个游戏能力（`private-server / mod-injection / profile /
network-hook / external-server`）无法门控 8 个游戏工作区页面，
提议补充 `profiles / mods / components / packages / server / game_settings` 六个标识。

**先做比较再决定是否添加**（任务书 Task 2 的明确要求）。

审计发现：这个"缺口"是**概念混淆**造成的，不是能力枚举不够。

---

## 决策一：区分四个不同的东西

现行设计把它们挤在一个 `Capability` 枚举里，这是根因。

| 概念 | 含义 | 由谁决定 | 现有实现 |
|---|---|---|---|
| **A. 应用级能力** | 与具体游戏无关的功能 | 应用本身 | ❌ 无表达 |
| **B. 游戏级能力** | 该游戏是否具备某类机制 | 适配器 | ✅ `core.Capability` |
| **C. 页面可见性** | 该页面是否出现 | A + B 推导 | ⚠️ 部分（`visibleNav`） |
| **D. 功能就绪度** | 后端是否真的实现了 | 实现进度 | ❌ 无表达 |

### A. 应用级能力（新概念，需要显式表达）

不依赖任何适配器，所有游戏共享：

```go
type AppFeature string
const (
    FeatureLibrary   AppFeature = "library"      // 游戏库
    FeatureDownloads AppFeature = "downloads"
    FeatureUpdates   AppFeature = "updates"
    FeatureActivity  AppFeature = "activity"
    FeatureSearch    AppFeature = "search"
    FeatureLogs      AppFeature = "logs"
    FeatureSettings  AppFeature = "settings"
)
```

**为什么不能塞进游戏能力**：若把 `downloads` 声明为游戏能力，
每个适配器都得实现一份，或被迫声明一个自己并不提供的东西——
这正是任务书 Task 2 明确禁止的（"Global Search, Downloads, Activity, Diagnostics
must not require each game adapter to implement their own copies"）。

### B. 游戏级能力（保持现状，**不扩充**）

---

## 决策二：逐项裁决六个提议的标识

| 提议 | 裁决 | 证据 |
|---|---|---|
| `profiles` | ❌ **不新增**——已有 `profile` | `core.CapProfile` 已存在且 HSR 已声明 |
| `mods` | ❌ **不新增**——已有 `mod-injection` | `core.CapModInjection` 已存在且已声明 |
| `server` | ❌ **不新增**——已有 `external-server` | 同义重复；`ServerUse/StopServer` 已在用该能力语义 |
| `components` | ❌ **不是游戏能力** | 见下 |
| `packages` | ❌ **不是游戏能力** | 见下 |
| `game_settings` | ❌ **不是游戏能力** | 见下 |

### components / packages 为什么是应用级

**证据（schema 实读）**：

```sql
CREATE TABLE components (
    game_id TEXT REFERENCES games(id) ON DELETE CASCADE,  -- 可空
    ...
);
CREATE UNIQUE INDEX idx_components_game_key
    ON components(game_id, component_key) WHERE game_id IS NOT NULL;
CREATE UNIQUE INDEX idx_components_global_key
    ON components(component_key) WHERE game_id IS NULL;   -- 全局组件
```

`packages` 完全同构。两表都**允许 `game_id IS NULL`**，
并且专门为"全局组件"建了第二个部分唯一索引——这是设计上的显式支持，
不是巧合。

**语义证据**：XXMI Launcher、SRMI、3DMigoto、CyreneHook 是**跨游戏的工具**。
同一个 SRMI 目录既服务 HSR，将来也可能服务其他 XXMI 游戏。
把"这个游戏有没有组件"当成能力，等于要求每个适配器重复声明同一件共享资源。

**结论**：Components / Packages 是**应用级共享资源**，页面在全局工作区，
可按当前游戏过滤展示，但**不门控**。

### game_settings 为什么不是能力

"游戏设置"是**页面**，不是**能力**。它的内容是"当前游戏的配置项"，
而配置项的读写是通用机制（`SaveSettings` + per-game 分区）。
没有任何证据表明存在"某个游戏不支持设置"的情况——不支持设置的游戏不存在。

---

## 决策三：页面可见性 = A ∧ B

```
可见 = 应用级功能已实现 ∧ (无游戏能力要求 ∨ 适配器声明了该能力)
```

| 页面 | 应用级 | 游戏能力 | 结果 |
|---|---|---|---|
| Game Library | `library` | — | 始终显示 |
| Downloads | `downloads` | — | 始终显示 |
| Updates | `updates` | — | 始终显示 |
| Activity | `activity` | — | 始终显示 |
| Global Settings | `settings` | — | 始终显示 |
| Logs | `logs` | — | 始终显示（见 LOGGING-ARCHITECTURE） |
| Dashboard | — | — | **始终显示**（任务书要求） |
| Profiles | — | `profile` | 声明才显示 |
| Mods | — | `mod-injection` | 声明才显示 |
| Server | — | `external-server` | 声明才显示 |
| Components | `components` | — | 始终显示 |
| Packages | `packages` | — | 始终显示 |
| Game Settings | `settings` | — | 始终显示 |

**净结果：游戏能力枚举一个都不需要新增。**

---

## 决策四：就绪度必须独立于能力（Task 5）

**声明了能力 ≠ 后端实现了功能。** 这是本 ADR 最重要的一条。

反面案例就在本项目：`CapProfile` 曾经不能声明，因为后端没实现；
后来实现了才敢声明。如果当时就声明，UI 会显示一个点进去空白的页面。

### 五态就绪模型

| 状态 | 含义 | 用户该做什么 |
|---|---|---|
| `Supported` | 后端完整、能力已声明 | 正常使用 |
| `NotConfigured` | 后端有，但缺路径/端口等配置 | 去设置 |
| `Unavailable` | 环境不满足（未安装、服务未启动） | 安装/启动 |
| `Unsupported` | 适配器不声明该能力 | 换游戏或不做 |
| `NotImplemented` | 能力已声明，但后端尚未实现 | **报告问题**（不该出现） |

### 与现有 `uiview.Field.State` 的关系

现有四态 `ok / unknown / unavailable / error` 是**单个值**的状态；
五态就绪模型是**整个功能**的状态。两者不是一回事，不能合并：

- `Field.State = unavailable` 说的是"这个值拿不到"
- `Readiness = NotConfigured` 说的是"这个功能需要你先配置"

**建议**：`Readiness` 作为独立类型加入 `internal/uiview`，
每个页面渲染前先查就绪度，再查字段状态。

### 就绪度注册表

```go
// 每个功能一条，与能力声明无关
var featureready = map[AppFeature]Readiness{
    FeatureLibrary:   Supported,
    FeatureDownloads: Supported,      // 后端已就绪，前端待接线
    FeatureUpdates:   Supported,
    FeatureActivity:  NotImplemented, // 缺视图契约与写入覆盖
    FeatureSearch:    NotImplemented,
    FeatureLogs:      Supported,
    FeatureSettings:  Supported,
}
```

**规则**：`NotImplemented` 的功能**不出现入口**（不是灰掉）。
灰掉暗示"再配一下就能用"，而真相是"还没做"。

---

## Consequences

**正面**
- 能力枚举保持稳定，适配器接口不变（任务书要求"不破坏适配器兼容性"）
- 新增游戏仍然只写 adapter，不必为 Downloads/Search 等重复实现
- "声明≠实现"由独立就绪度表达，杜绝空壳页面

**负面**
- 引入 `AppFeature` 与 `Readiness` 两个新概念，前端 `nav.ts` 需要改造
- 就绪度注册表是手工维护的，可能与实际漂移 → 需要测试强制

**约束**
- 就绪度注册表必须有测试：`NotImplemented` 的项不得出现在导航里
- 新增页面时必须同时登记两个轴（应用级功能 + 游戏能力，后者可为空）

---

## 需要评审确认

1. `AppFeature` 是否作为独立类型，还是塞进现有枚举（本 ADR 建议独立）
2. `Readiness` 放 `internal/uiview` 还是独立的 `internal/readiness` 包
3. `NotImplemented` 是否允许在开发构建中显示（便于自查），生产构建隐藏
