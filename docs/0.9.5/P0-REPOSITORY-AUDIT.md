# P0 — 仓库审计（0.9.5 UI/UX 重构）

审计时间：2026-12-01
基线：`feature/unified-platform-0.9.0 @ 1edcb81`
工作区：干净
审计范围：**只读**。本阶段未改动任何业务代码。

---

## 1. 技术栈（实测，非假设）

| 层 | 技术 | 证据 |
|---|---|---|
| 后端 | Go 1.27.4，`CGO_ENABLED=0` | `go version` |
| 桌面壳 | Wails v3 alpha.74 | `go.mod` |
| 前端 | Svelte 4 + TypeScript + Vite | `frontend/package.json` |
| 存储 | SQLite（纯 Go 驱动 `modernc.org/sqlite`） | `internal/store` |
| 测试 | Go `testing` + vitest + @testing-library/svelte | 359 后端 / 32 前端 |

**Wails 绑定格式**：`silver-wolf-launcher/internal/app.Launcher.<Method>`，
前端在 `lib/api.ts` 里手写调用（无自动生成的 bindings 目录）。

---

## 2. 仓库结构

```
cmd/launcher/          CLI 入口（含 games / db 子命令）
internal/
  adapters/            游戏适配器（hsr / fake）+ 注册表
  app/                 Wails 服务层（Launcher）+ 视图构造
  components/          组件登记表（编译期嵌入）
  config/              0.8.x 的 JSON 配置（迁移中）
  core/                Universal Core：接口 / 注册表 / 能力 / 依赖守卫
  hsr/                 HSR 事实来源（客户端版本、服务端、端口）
  lifecycle/           进程生命周期
  mods/                MOD 扫描 / 启停 / 冲突
  netenv/              直连 Transport、环境探测
  packages/            包三态判定
  platform/win/        Win32（注入、自更新、文件锁、版本）
  proc/                进程枚举
  session/             会话锁与状态
  store/               SQLite（schema / 迁移 / 仓储 / 导入导出 / 备份）
  trust/               DPAPI 路径信任
  update/              更新检测、下载、签名、暂存
  upstream/cyrene/     Cyrene patch-proxy（vendored）
  uiview/              界面视图契约（Field<T> 四态）
  version/
frontend/src/
  App.svelte           155 行，标签式导航
  app.css              163 行，15 个 CSS 变量
  pages/               5 个页面
  lib/                 api / types / view / session / update
docs/                  ADR-008~012、任务书、验收、风险、IA
```

---

## 3. 现有 UI 清单（实测）

| 页面 | 行数 | 内容 | 数据来源 |
|---|---|---|---|
| `Home.svelte` | ~220 | 总览：客户端/服务端状态、启动按钮 | `Snapshot()` |
| `Network.svelte` | ~180 | 代理启动停止、证书状态、环境探测 | `Snapshot()` + `ProxyLog` |
| `Servers.svelte` | ~185 | 服务端列表、切换、启停 | `Snapshot()` + `ServerUse` |
| `Components.svelte` | ~285 | 组件版本、检查更新、自更新三按钮 | `Snapshot()` + `CheckComponents` |
| `Settings.svelte` | ~185 | 路径与开关 | `Snapshot()` + `SaveSettings` |

**导航**：`App.svelte` 内硬编码 5 项（`home / network / servers / components / settings`），
`let tab` 状态切换，**无路由库**，**无游戏上下文**。

**样式现状**（重要）：`app.css` **已经是令牌制**——15 个 CSS 变量
（`--bg / --panel / --line / --text / --muted / --dim / --accent / --ok / --warn / --bad / --r / --ease`）。

但存在硬编码颜色。**统计修正**：初版审计报"11 处"是错的——当时用的正则
`#[0-9a-fA-F]{3,8}` 把 Svelte 的 `{#each` 当成了颜色匹配。准确数字：

| 位置 | 处数 |
|---|---|
| `pages/`（Components 2、Home 3、Servers 1） | 6 |
| `App.svelte` | 6 |
| `app.css` 非令牌行 | 10 |
| **合计（不含 tokens.css）** | **22** |

Design System v1.0 要求"绝不硬编码品牌色"，这 22 处属于 P1 清理项
（已在 P1 全部替换为令牌引用）。

**缺失**：没有组件库（无 Card / StateBlock / Drawer / EmptyState 等），
每个页面各自实现样式与状态渲染。

---

## 4. 与 0.9.5 目标架构的差距（概览）

| 目标 | 现状 | 差距 |
|---|---|---|
| 固定展开侧栏 224px | 顶栏式标签导航 | 需重做外壳 |
| 游戏上下文切换器 | 无 | 需新建 |
| 全局顶栏 + 通知中心 | 无 | 需新建 |
| 全局搜索 Ctrl+K | 无 | 需新建（含索引） |
| 游戏优先导航 | 平铺 5 项 | 需按能力生成 |
| 8 个游戏工作区页面 | 5 个全局页面 | 需拆分与新增 |
| 设计系统组件 | 无 | 需新建 |
| 大图 Dashboard | 纯文本状态块 | 需重做 |

**结论**：0.9.5 不是"换皮"，是外壳与 IA 的重建。这一点必须让决策者知道——
任务书 §1 说"不要先重写整个前端"，但目标架构与现有外壳的差异已达重建级别。

---

## 5. 已有可复用资产（不要重写）

| 资产 | 位置 | 复用方式 |
|---|---|---|
| 令牌机制 | `app.css` 15 个变量 | 重映射为 Design System v1.0 值，**机制不变** |
| 视图契约 | `internal/uiview` + `lib/view.ts` | 直接使用，四态已就绪 |
| API 封装 | `lib/api.ts` | 扩展，不重写 |
| 会话/门控逻辑 | `lib/session.ts`、`lib/update.ts` | 保留 |
| 组件页更新门控 | `pages/Components.svelte` + `deriveUpdateView` | 逻辑迁入新组件，**不重写判断** |
| 组件测试栈 | vitest + @testing-library/svelte | 直接使用 |
| 后端能力 | 见 `P0-BACKEND-API-MAPPING.md` | 不重复实现 |

---

## 6. 阻塞项（必须在动手前决定）

### B-1 0.9.0 未完成，多个目标页面没有后端

0.9.5 要求实现 Downloads（全局任务中心）、Profiles、Activity、Global Search。
实测后端方法清单里**没有**这些能力：

- Profiles：数据库表与仓储已有，**未暴露**为 Launcher 方法
- Downloads：只有单任务的自更新（`DownloadUpdate`），**没有队列**
- Activity：`operations` 表存在但**无写入、无读取**
- Global Search：**无任何索引或查询**

按 §8.5「Do not fake backend functionality」与 §9「Do not assume missing backend capabilities exist」，
这些页面在当前状态下**只能做成空壳**，而空壳是被明确禁止的。

### B-2 U6 与 0.9.5 的职责冲突

0.9.0 的方案书里 U6 是"功能界面"，0.9.5 是"视觉重构"。
现在 0.9.5 任务书把两者合并要求。二者对同一批页面有两种验收标准（能用 vs 好看），
需要明确 0.9.5 是否**取代** U6，还是 U6 仍需先完成。

### B-3 令牌重映射会改变现有视觉

现有 `--bg: #0b0d12`，Design System v1.0 `#11131A`；`--accent: #8b7cff` vs `#8174E8`。
重映射是全局可见变化，需要在 P1 一次性完成并做视觉回归，不能分散在页面改动里。

### B-4 游戏能力与导航项并非一一对应

任务书要求"按实际能力生成导航项"，但现有能力枚举只有 5 项
（`private-server / mod-injection / profile / network-hook / external-server`），
而目标导航有 8 个游戏工作区页面。**多个页面无法用现有能力门控**
（Components / Packages / Logs / Game Settings 没有对应能力）。

需要决定：是扩充能力枚举，还是这些页面一律显示。

---

## 7. 已知的既有缺陷（P0 期间发现，未修）

| # | 问题 | 影响 |
|---|---|---|
| 1 | `Packages()` 的 `skipped` 恒为空（数据库未在应用层打开） | "已跳过版本"显示成"可更新" |
| 2 | MOD 只有只读 `Mods()`，**无启停绑定** | 0.9.5 的 MOD 管理无法接真后端 |
| 3 | 11 处硬编码颜色 | Design System 一致性 |
| 4 | 无路由库，页面状态无持久化 | "保留每个游戏的导航状态"需自建 |

---

## 8. 总结

- **外壳需重建**：现有标签式导航与目标 IA 不兼容。
- **令牌机制可留**：`app.css` 已是变量制，P1 只换值不改机制。
- **视图契约已就绪**：`uiview` 的四态是 0.9.5 页面状态的基础，不需要重造。
- **4 个页面缺后端**：Downloads / Profiles / Activity / Global Search。
  这是必须先决策的阻塞项（见 §6 B-1）。

