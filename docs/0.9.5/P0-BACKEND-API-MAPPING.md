# P0 — 后端 API 映射（0.9.5 页面 ↔ 后端能力）

审计基线：`1edcb81`。下表每一项都来自 `internal/app` 的实测方法签名，
`Snapshot` 超时 5 秒，`Games()` 超时 5 秒（`views.go` 的 `gamesTimeout`）。

---

## 1. 已暴露的 Launcher 方法（Wails 可绑定）

| 方法 | 签名 | 用途 | 前端已封装 |
|---|---|---|---|
| `Snapshot` | `() (State, error)` | 全局状态快照 | ✅ `snapshot` |
| `Games` | `() GamesView` | 游戏 + 安装 + 能力 | ✅ `games` |
| `Mods` | `() ModsView` | MOD 列表 + 冲突 | ✅ `mods` |
| `Packages` | `() PackagesView` | 组件/包三态 | ✅ `packages` |
| `StartOfficial` | `() (string, error)` | 启动官方模式 | ✅ |
| `StartPrivate` | `() (string, error)` | 启动私服模式 | ✅ |
| `StopServer` | `() (string, error)` | 停止服务端 | ✅ |
| `ServerUse` | `(target string)` | 切换服务端版本 | ✅ |
| `SaveSettings` | `(config.Config)` | 保存配置（有会话闸门） | ✅ |
| `CheckUpdate` | `() (UpdateStatus, error)` | 检查自身更新 | ✅ |
| `DownloadUpdate` | `() (UpdateProgress, error)` | 下载更新 | ✅ |
| `ApplyUpdate` | `() (UpdateProgress, error)` | 应用更新 | ✅ |
| `RollbackUpdate` | `() (UpdateProgress, error)` | 回退 | ✅ |
| `CheckComponents` | `() ([]ComponentRow, error)` | 检查组件最新版 | ✅ |
| `SessionLog` | — | 会话日志 | 部分 |
| `ProxyLog` | — | 代理日志 | 部分 |
| `OpenFolder` | — | 打开目录 | 部分 |

---

## 2. 页面 → 后端映射（0.9.5 目标 IA）

图例：✅ 可支撑 · ⚠️ 部分支撑 · ❌ 无后端

### 全局工作区

| 页面 | 需要的后端 | 现状 | 缺口 |
|---|---|---|---|
| Game Library | 游戏注册、安装列表、增删游戏、路径配置、素材 | ⚠️ `Games()` 只读 | 新增/移除游戏未暴露；素材无；移除语义未定 |
| Downloads | 队列、并发、暂停/恢复/取消/重试、进度、速度、校验 | ❌ | 仅单任务 `DownloadUpdate`。**队列不存在**（U5 未做） |
| Updates | 检查、渠道、跳过版本、状态 | ⚠️ `CheckUpdate` + `Packages` | 跳过版本未落库（`skipped` 恒空） |
| Activity | 操作历史 | ❌ | `operations` 表存在但**无写入无读取** |
| Global Settings | 全局配置、数据库、备份 | ⚠️ `SaveSettings` | 数据库/备份只有 CLI（`db` 子命令） |

### 游戏工作区

| 页面 | 需要的后端 | 现状 | 缺口 |
|---|---|---|---|
| Dashboard | 会话、组件健康、可用更新、素材 | ⚠️ `Snapshot()` + `Games()` | 无素材；无"最近活动" |
| Profiles | 增删改查、切换、导入导出、变更预览 | ❌ | 仓储已就绪（`store.Repository`），**未暴露** |
| Mods | 列表、启停、详情、依赖、冲突、移除 | ⚠️ 只读 `Mods()` | **无启停绑定**（`mods.Scanner.Disable/Enable` 未接） |
| Components | 分类、版本、状态、操作 | ✅ `CheckComponents` | 分类信息在 `ComponentRow.Kind` |
| Packages | 版本、渠道、来源、校验 | ⚠️ `Packages()` | `skipped` 缺口；渠道字段无 |
| Server | 状态、版本、通道、启停、日志 | ⚠️ 单通道 | **双通道未做**（U4） |
| Game Settings | 该游戏专属配置 | ⚠️ 混在全局 `Settings` | 无分区 |
| Logs | 技术日志 | ⚠️ `SessionLog`/`ProxyLog` | 无文件列表、无分页 |

---

## 3. 已就绪但未暴露的能力

这些在后端**已经实现**，只差一层 Wails 方法。属于"低成本高价值"：

| 能力 | 实现位置 | 需要的绑定 |
|---|---|---|
| Profile CRUD 与切换 | `store.Repository.CreateProfile / ListProfiles / ActivateProfile / DeleteProfile / ActiveProfile` | `Profiles()` / `CreateProfile()` / `ActivateProfile()` / … |
| MOD 启停 | `mods.Scanner.Disable / Enable` | `ToggleMod(relPath, enabled)` |
| MOD 冲突 | `mods.DetectConflicts`（已并入 `Mods()`） | 已暴露 |
| 包三态写入 | `store.Repository.SetPackageVersions` | `SkipPackage(key, version)` / `ClearSkip(key)` |
| 备份/恢复 | `store.Backup`、`store.ExportJSON`、`store.ImportJSON` | `BackupDatabase()` 等 |
| 路径信任 | `trust.Store.Authorize / Verify / Revoke` | `TrustPath()` / `VerifyPath()` |
| 数据库只读状态 | `store.SchemaVersion`、`QuickCheck` | `DatabaseStatus()` |

**这是 P2/P4 的主要抓手**：很多页面不需要新业务逻辑，只需要把已有能力接出来。

---

## 4. 完全缺失、需要新业务逻辑的

| 能力 | 属于 | 阻塞的页面 |
|---|---|---|
| 下载队列（持久化、并发、续传、重试） | 0.9.0 U5 | Downloads |
| 双通道服务端（test / prod） | 0.9.0 U4 | Server |
| 操作历史写入 | 0.9.0 U5 | Activity |
| 全局搜索索引 | 0.9.5 P6 | Global Search |
| 游戏素材（封面/横幅） | 0.9.5 P3 | Dashboard / Game Library |
| 游戏注册增删 | 0.9.0 U1 延伸 | Game Library |

---

## 5. 契约层现状

`internal/uiview` 已提供四态 `Field[T]`：

```go
type Field[T any] struct {
    State   State   // ok / unknown / unavailable / error
    Value   T
    Message string
}
```

前端 `lib/view.ts` 有对应类型与 `isUsable` / `valueOr`。

**0.9.5 的所有新页面必须用这个契约**，不要返回裸数据或布尔——
任务书 §9 要求"空/加载/错误/成功状态完整"，而 `unavailable` 与 `unknown` 的区分
正是本项目两次踩坑的结果（会话状态、私钥 ACL）。

**当前契约覆盖**：Games / Mods / Packages 三块。
**需要新增**：Downloads / Profiles / Activity / Search / Server 通道 / Logs 文件列表。

---

## 6. 结论

- **17 个后端方法**已暴露，覆盖现有 5 个页面。
- **7 项能力已实现但未暴露**——P2~P5 应优先接线，而不是新写业务逻辑。
- **6 项完全缺失**，其中 4 项属于 0.9.0 的 U4/U5，1 项是 0.9.5 的搜索，1 项是素材。
- **素材（artwork）是纯新增领域**，任何阶段都没有对应实现，需在 P3 独立设计
  （包含默认素材 + 用户自定义，任务书 §2 已冻结）。
