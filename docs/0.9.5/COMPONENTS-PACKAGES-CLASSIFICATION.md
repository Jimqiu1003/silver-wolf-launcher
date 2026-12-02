# Components 与 Packages 分类裁决（Task 4）

基线：`874416e`

**结论：B —— 应用级共享资源。导航位置应在全局工作区，可按当前游戏过滤，但不门控。**

---

## 1. 证据

### 1.1 Schema 证据（最强）

`internal/store/schema/0001_init.sql`：

```sql
CREATE TABLE components (
    id              TEXT PRIMARY KEY,
    game_id         TEXT REFERENCES games(id) ON DELETE CASCADE,  -- ← 可空
    component_key   TEXT NOT NULL,
    ...
);
CREATE UNIQUE INDEX idx_components_game_key
    ON components(game_id, component_key) WHERE game_id IS NOT NULL;
CREATE UNIQUE INDEX idx_components_global_key
    ON components(component_key) WHERE game_id IS NULL;           -- ← 全局组件
```

`packages` 完全同构（同样的两个部分唯一索引）。

**关键判断**：如果设计意图是"组件属于游戏"，`game_id` 会是 `NOT NULL`
（像 `profiles`、`installations` 那样）。它是 nullable，并且**专门为全局组件
建了第二个部分唯一索引**——这是刻意的设计支持，不是遗留字段。

对比：`profiles.game_id` 与 `installations.game_id` 都是 `NOT NULL`。
两张表用不同的可空性表达了不同的归属关系，这是有意的。

### 1.2 语义证据

| 组件 | 实际是什么 | 谁是宿主 |
|---|---|---|
| XXMI Launcher | 多游戏 modding 平台（GIMI/SRMI/WWMI/ZZMI…） | 应用 |
| SRMI | HSR 的 XXMI 包 | 应用（可被多游戏复用同一 XXMI 安装） |
| 3DMigoto（d3d11.dll） | 通用 DLL 注入器 | 应用 |
| CyreneHook.dll | HSR 的网络重定向 DLL | 偏游戏，但由应用统一分发与校验 |

上游事实（U0 盘点）：XXMI 自身管理 **9 个包**，其中 `Launcher`、`XXMI`（核心）、
`Updater` 是**跨游戏的**，只有 GIMI/SRMI/WWMI/ZZMI 是每游戏一个。
也就是说，即便在 XXMI 里，"组件"也不是纯游戏概念。

### 1.3 现有实现证据

`internal/app/components.go` 的 `resolveComponents(cfg config.Config)`：
从**全局配置**解析组件列表，不接收 gameID。`Packages()` 同样如此。

### 1.4 反证：什么情况下它会是游戏级

如果每个游戏都带一整套独立的、互不共享的组件树，那它是游戏级。
但事实相反：**同一个 SRMI 目录同时被 XXMI 与 Silver Wolf 使用**，
同一个 3DMigoto DLL 被多个 XXMI 游戏使用。共享是常态。

---

## 2. 裁决

| 维度 | 结论 |
|---|---|
| 归属 | **应用级**（`APP:components` / `APP:packages`） |
| 导航位置 | **全局工作区** |
| 门控 | **不门控**（任何游戏下都显示） |
| 数据过滤 | 可按当前游戏过滤展示（`game_id = 当前` ∪ `game_id IS NULL`） |
| 与游戏的关系 | 组件**可选绑定**到游戏，不是**从属** |

### 2.1 为什么不是"游戏区 + 不门控"

若放在游戏区但不门控，用户切到"另一个游戏"时仍看到同一批全局组件，
会产生"这些组件属于当前游戏"的误解。放在全局区则语义正确：
**这些是启动器的组件，当前游戏用其中的一部分。**

### 2.2 与 P0 的差异

P0 的 `PAGE-CAPABILITY-MATRIX` 草稿把 Components/Packages 放在游戏工作区
（沿用 0.8.1 的页面结构）。本次裁决改为全局。理由如上。

**风险**：0.8.1 用户已经习惯在"组件"页看 XXMI/SRMI 版本。移到全局区是位置变化，
需要在 P2 的导航设计里给出明确的视觉提示（例如全局区图标分组）。

---

## 3. 对实现的影响

### 3.1 导航

```
全局工作区
  游戏库 / 下载 / 更新 / 组件 / 包 / 活动 / 日志 / 设置

游戏工作区（每游戏）
  总览 / 配置 / MOD / 服务端 / 游戏设置
```

**净变化**：游戏区从 8 项降到 5 项（Logs 与 Components/Packages 移出），
这使"游戏区导航项 > 游戏能力数"的矛盾自然消失——
**B-4 的能力枚举扩充问题不需要通过加标识解决，而是通过把页面归位解决。**

### 3.2 后端

`Packages()` 当前签名不接受 gameID，无需改动。
若将来要按游戏过滤，加一个可选参数即可（`Packages(gameID string)`），
**不改变能力模型**。

### 3.3 未解决

| 项 | 说明 |
|---|---|
| `Components` 是否要显示"当前游戏使用中的组件"高亮 | 需要 component↔game 绑定的数据，schema 支持但未使用 |
| 全局组件与游戏组件的排序/分组 | 需 UI 设计决定 |
| 用户已习惯的位置变化 | 需发布说明，或 P2 阶段保留一个"组件"快捷入口 |
