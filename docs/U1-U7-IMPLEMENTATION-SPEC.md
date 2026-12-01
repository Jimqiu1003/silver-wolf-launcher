# U1–U7 实施任务书（0.9.0）

版本：0.9.0 架构冻结版
冻结日期：2026-12-01
基线：`main @ 852158f`（0.8.1）
分支：`feature/unified-platform-0.9.0`

前置 ADR：[ADR-008 存储](adr/ADR-008-storage.md) · [ADR-009 路径信任](adr/ADR-009-path-trust.md) ·
[ADR-010 多游戏](adr/ADR-010-multi-game-config.md) · [ADR-011 网络](adr/ADR-011-network-policy.md)

> 本文件是**任务书**，不含生产代码。U1–U7 的代码在架构验收通过后开始。

---

## 0. 全局约定

### 0.1 阶段依赖

```
U0 ✅ ─→ ADR 冻结 ─→ U1 ─→ U2 ─┬─→ U3 ─┐
                                └─→ U4 ─┴─→ U5 ─→ U6 ─→ U7
```

- U3 与 U4 **可在 U2 完成后并行**。
- **U5 必须等 U3/U4 的接口稳定**（下载任务、组件安装的公共契约定稿后才开工）。
- U6 只做功能界面，**不做视觉重构**（0.9.5 才做）。

### 0.2 工时（U1–U7，不含 U0）

| 阶段 | 估算 |
|---|---|
| U1 Universal Core | 15–25 h |
| U2 Unified Configuration | 10–18 h |
| U3 XXMI Integration | 20–40 h |
| U4 Cyrene Integration | 12–24 h |
| U5 Unified Management | 15–25 h |
| U6 Functional UI | 8–15 h |
| U7 Regression & Acceptance | 10–18 h |
| **合计** | **90–165 h** |

### 0.3 全局不做

- 不写 0.9.5 的视觉重构
- 不引入动态插件系统（ADR-010）
- 不引入通用 `proxy.*`（ADR-011）
- 不重写注入系统、不重写 Cyrene MITM 核心、不重开发 3DMigoto
- 不复制 XXMI 的 GPL-3.0 实现
- 不修改官方客户端、反作弊、系统代理、系统信任库
- 不 bump 版本号到 0.9.0（直到 U7 通过）

### 0.4 状态标记（矩阵与本文统一）

| 标记 | 含义 |
|---|---|
| `Supported` | 已实现且有自动化测试 |
| `Partial` | 部分实现，缺项已列出 |
| `Deferred` | 明确暂不做，附理由 |
| `Unsupported` | 架构上不做 |
| `Unverified` | 有实现但**没有可靠证据**（真机/实测）——不得写成 Supported |

---

## U1 — Universal Core　**状态：已完成**（2026-12-01）

> 交付：`internal/core`（接口/注册表/能力/依赖守卫）、`internal/adapters/hsr`、
> `internal/adapters/fake`、`internal/adapters`（汇总）、`silverwolf-cli games`。
> 提交：`3474900`（U1-1/U1-2/U1-4）、见本阶段 U1-3 提交。
> 真机证据：`silverwolf-cli games -v` 探测到 `D:\02_Game\...\Star Rail Game`，版本 4.7.0，
> 端口 21000/23301，服务端目录已识别。

### 目标
建立与具体游戏无关的内核：游戏注册、适配器、能力、安装、Profile 域、组件登记、统一错误与日志。

### 范围
- `internal/core/`：`adapter.go`（接口）、`registry.go`（静态注册）、`capability.go`、`errors.go`
- `internal/core/installation.go`、`profile.go`（域模型，不含持久化）
- `internal/adapters/hsr/`：把 `internal/hsr` 的能力包成 adapter
- `internal/adapters/fake/`：**仅测试用**的模拟 adapter

### 明确不做
- 不接数据库（U2 才做）
- 不改 UI
- 不实现下载、安装事务
- 不迁移配置

### 依赖
ADR-010（接口形状）、ADR-009（能力与信任的关系，仅接口预留）

### 数据结构与接口（方向性）
```go
type Capability string        // 见 ADR-010
type Installation struct { ID, GameID, Root, Executable, Version string }
type GameConfig map[string]any // adapter 私有 schema，core 不解释

type GameAdapter interface {
    ID() string
    Name() string
    Capabilities() []Capability
    DetectInstallations(ctx) ([]Installation, error)
    ValidateInstallation(ctx, Installation) error
    LoadConfig(ctx, Installation) (GameConfig, error)
}
```
方法数上限 8（ADR-010 约束）。

### 安全要求
- `game_id` 只能用作 ID，**不得**参与路径拼接（ADR-010 §Security）
- 不支持的能力返回 `ErrUnsupported`，不静默
- adapter 不得自行执行进程/写文件，只能通过 core 服务

### 自动化测试
- `fake` adapter 注册后：core 无改动即可查询/列安装/取配置
- 能力查询：不支持 → `ErrUnsupported`
- **依赖方向测试**：`go list -deps ./internal/core ./internal/store ./internal/tasks | grep internal/hsr` 必须为空

### 验收标准
- [ ] HSR 通过 adapter 注册，`DetectInstallations` 能定位本机客户端
- [ ] core 不 import 任何 `internal/adapters/*` 或 `internal/hsr`
- [ ] 新增 fake adapter 不需要改 core 任何文件（git diff 为 0）
- [ ] `go vet` / `gofmt` / 全部既有测试仍绿

### Issue 拆分
1. `U1-1` adapter 接口与静态注册表
2. `U1-2` capability 体系与 `ErrUnsupported`
3. `U1-3` HSR adapter 抽取（不改行为）
4. `U1-4` fake adapter + 依赖方向测试

### 回滚
U1 只新增包与一次 `internal/session` 的调用路径改造。回滚 = revert 该 PR；
`internal/hsr` 未被删除，旧路径仍可用。

---

## U2 — Unified Configuration　**状态：进行中**（U2-1 已完成）

### 目标
SQLite 落地：schema、迁移、仓储层、Profile 持久化、旧 JSON 导入、路径信任、备份恢复。

### 范围
- `internal/store/`：`db.go`（打开/WAL/外键/校验）、`migrate.go`、`repo_*.go`
- `internal/store/schema/`：`0001_init.sql` 等
- `internal/trust/`：DPAPI 加密的路径信任（ADR-009）
- `internal/config/legacy/`：旧 `silverwolf.json` 导入与导出
- CLI：`config export` / `config import` / `db backup` / `db restore`

### 明确不做
- 不做 UI
- 不做下载队列表（U5）
- 不迁移 MOD（U3）

### 依赖
ADR-008、ADR-009、U1

### 数据结构
见 [`U1-DATA-MODEL.md`](U1-DATA-MODEL.md)（含完整 DDL 初稿）。

### 安全要求
- 全部 SQL 参数化
- `launcher.db` / `path-trust.dat` ACL 限当前用户，过宽则警告
- 迁移前自动备份；迁移失败回滚且保留原 JSON
- 数据库损坏（`quick_check` 失败）→ 拒绝写，提示恢复，**不得重建空库**
- **修 ADR-011 偏差**：`internal/update` 的 client 改为 `Proxy: nil`

### 自动化测试
- 建库、`quick_check`、WAL 生效、外键违反被拒、事务回滚
- 迁移：0.8.1 JSON → DB，字段逐项比对
- 迁移中断（kill）后重启：无半迁移状态
- 路径信任：授权/改路径/删文件/篡改密文/跨角色 5 种情形
- 备份 → 破坏 → 恢复
- `CGO_ENABLED=0` 构建

### 验收标准
- [ ] 纯 Go 驱动在 `CGO_ENABLED=0` 下构建并跑通全部测试
- [ ] 迁移保留原 JSON，且可回滚到 0.8.1
- [ ] `path-trust.dat` 缺失/损坏 → 相关功能不可用，**不自动重建**
- [ ] 业务代码无直接 SQL（只有 `internal/store`）
- [ ] 代理偏差已修（`ProxyFromEnvironment` 归零）

### Issue 拆分
1. `U2-1` 驱动选型验证（**先做，失败则回 ADR-008**）
2. `U2-2` schema + 迁移框架
3. `U2-3` 仓储层与域模型映射
4. `U2-4` 旧 JSON 导入/导出
5. `U2-5` 路径信任（DPAPI）
6. `U2-6` 备份恢复 + CLI
7. `U2-7` 修 `internal/update` 代理偏差

### 回滚
删除 `launcher.db`，把 `silverwolf.json.migrated` 改回，0.8.1 可继续运行。

---

## U3 — XXMI Integration　**状态：部分完成**（U3-2/3/4/5/6 已交付）

> 已交付：路径权威（ADR-012）、MOD 扫描、MOD 启停、冲突检测、包三态。
> 未交付：U3-7 外部钩子（**Deferred**，见下）、U3-8 快捷方式（**Deferred**）。

### U3-7 外部钩子 — Deferred（需要所有者显式授权）

矩阵 L-05（`run_pre_launch` / `run_post_load`）本质是"配置里存一条可执行命令"，
威胁模型与 `HookDLL` 同级：能改配置即可在游戏进程上下文执行任意命令。

本机 XXMI 配置里该字段带签名（`run_pre_launch_signature`），说明上游也认为它危险。
我们具备实现条件（ADR-009 的路径信任可直接复用），但**尚未得到"要做"的授权**，
因此标记 Deferred 而不是悄悄实现或悄悄消失。

解冻条件：所有者确认要该功能；实现时必须满足——显式授权、无授权则拒绝启动、
每个钩子独立校验、等待/不等待语义与 XXMI 一致。

### U3-8 桌面快捷方式 — Deferred（成本/收益不划算）

需要 IShellLink COM 一整套封装；而 XXMI 自身已在部署快捷方式（配置项
`shortcut_deployed`），我们再做一份会出现两个指向不同目标的快捷方式。
收益低、冲突风险实在，标记 Deferred。

## U3 — XXMI Integration（原始规格）

### 目标
按 U0.3 矩阵逐项实现 XXMI 的 HSR 相关能力（**行为对齐，不搬代码**）。

### 范围
- `internal/adapters/hsr/importer/`：importer 定位、版本、健康检查
- `internal/xxmi/`：**已实现**（U3-2 路径管理，见下）

### U3-3 / U3-4 MOD 扫描与启停（已实现）

**禁用约定由 3DMigoto 决定，不是我们发明的。** 本机 `SRMI\d3dx.ini` 实测：

```ini
include_recursive = Mods
exclude_recursive = DISABLED*
```

因此：禁用 = 目录名加 `DISABLED` 前缀，启用 = 去前缀。
不改 ini、不删文件、不写标记文件——任何别的做法都会让 XXMI 那边看到的与实际不一致。

| 行为 | 规则 |
|---|---|
| 禁用 | `Name` → `DISABLEDName`，内容不动 |
| 启用 | `DISABLEDName` → `Name`，与禁用互为逆操作 |
| 目标已存在 | 拒绝并报 `ErrConflict`，**绝不覆盖** |
| 重复禁用 / 未禁用却启用 | 明确报错，不静默成功 |
| `RelPath` 含分隔符或 `..` | 拒绝（路径逃逸） |
| Mods 目录不存在 | 返回空列表，不是错误 |

有一条测试直接读真实 `d3dx.ini` 校验 `exclude_recursive` 仍含 `DISABLED`：
上游若改了排除规则，测试立刻失败，而不是让"禁用看起来成功但实际仍在加载"。

### U3-2 路径管理（已冻结，ADR-012）

XXMI 配置是唯一运行时权威，Silver Wolf 只缓存不覆盖：

| 规则 | 实现 | 测试 |
|---|---|---|
| 配置为唯一权威 | `xxmi.Resolve(configPath, "SRMI")` | `TestResolveRelativeFolder` |
| 相对 importer_folder 以配置目录为基准 | `filepath.Join(filepath.Dir(config), folder)` | 同上 |
| 绝对路径直接使用 | `filepath.IsAbs` 分支 | `TestResolveAbsoluteFolder` |
| Mods 由 importer 根派生 | `Resolved.ModsDir` | 同上（无独立字段） |
| 缓存不覆盖配置 | `ResolveWithCache` 先解析后写缓存 | `TestCacheRefreshedWhenConfigChanges` |
| 配置变化可重新识别 | SHA-256 指纹 | `TestFingerprintChangesWithConfig` |
| **不回退到旧路径** | 三类错误直接返回 | `TestConfigCorruptDoesNotFallBackToCache` 等 3 项 |
| 受控写入 | `SetImporterFolder`（已实现、无调用方） | 6 项测试含"失败必还原" |
| MOD 操作由 SW 负责 | U3-3 ~ U3-8 | — |

三类失败必须区分措辞：未安装（`ErrConfigMissing`）/ 配置损坏（`ErrConfigCorrupt`）/
目录无效（`ErrPathInvalid`）。

`Mods` 子目录不存在是**正常状态**（还没装 MOD），不是错误。
- `internal/mods/`：MOD 扫描、启用/禁用（`DISABLED*` 约定）、元数据、冲突检测
- `internal/profile/`：Profile 与 MOD 集合、切换时同步 `d3dx.ini`
- 组件三态：`latest / skipped / deployed`（M-05）

### 明确不做
- 不做 6 个非 HSR importer（GIMI/WWMI/ZZMI/EFMI/HIMI）
- 不做 `verify_ssl=false` 这类反面默认
- 不复制 XXMI 的 Python 实现

### 依赖
U2（存储）、ADR-010（adapter）、ADR-009（hook 路径信任）

### 矩阵映射（U0.3 → U3）
| ID | 功能 | 目标状态 |
|---|---|---|
| M-03 | Importer 概念 | Supported |
| M-05 | 包版本三态 | Supported |
| L-01 | 进程优先级 | Supported |
| L-02 | 启动超时 | Supported |
| L-05 | 启动前/加载后钩子（含签名） | Supported（依赖 ADR-009） |
| L-07 | 桌面快捷方式 | Supported |
| P-01 | MOD 启停 | Supported |
| P-02 | Profile 切换 | Supported |
| P-03 | MOD 冲突检测 | Supported |
| L-03 | 窗口模式 | Deferred |
| L-04 | 解锁帧率 | Deferred（需 3DMigoto 支持） |
| L-06 | 额外注入库 | Deferred |
| L-08 | 启动计数 | Deferred |
| P-04 | MOD 元信息/截图 | Deferred |
| X-01 | 6 个非 HSR importer | Unsupported |

### 安全要求
- HOOK 路径必须通过 ADR-009 信任校验
- 外部钩子命令必须**用户显式授权**并记录信任
- MOD 目录操作不得删除用户文件（禁用 = 重命名，不是删除）

### 自动化测试
- MOD 扫描/启用/禁用/冲突（临时目录 + 假 MOD）
- Profile 切换后 `d3dx.ini` 内容正确
- 未信任 hook 路径 → 拒绝
- 三态：跳过某版本后不再提示

### 验收标准
- [ ] 上表 Supported 项逐项有测试与验收记录
- [ ] 未信任路径无法被使用
- [ ] 禁用 MOD 后可原样恢复
- [ ] 与 0.8.1 的注入行为一致（回归）

### Issue 拆分
`U3-1` importer 定位与版本 · `U3-2` MOD 扫描 · `U3-3` MOD 启停 ·
`U3-4` Profile 切换 · `U3-5` 冲突检测 · `U3-6` 三态 · `U3-7` 外部钩子 · `U3-8` 快捷方式

### 回滚
MOD/Profile 是新增能力，不改既有启动链。回滚 = revert，用户 MOD 文件未被改动。

---

## U4 — Cyrene Integration

### 目标
完整整合 Cyrene 的服务端管理：Test/Prod 双通道、`prod-*` 识别、分页、配置、状态、启停、日志。

### 范围
- `internal/server/`：通道抽象（`test` / `prod`）、版本解析、下载
- `internal/server/release.go`：GitHub release 查询（`per_page=100`）
- 服务端配置读写、状态、启停、日志尾部

### 明确不做
- 不做 Genshin（`Columbina-GI`）相关
- 不做账号体系、差量补丁、语言补丁
- 不修改服务端文件

### 依赖
U2、ADR-011（网络直连）

### 矩阵映射
| ID | 功能 | 目标 |
|---|---|---|
| D-02 | 双通道服务端 | Supported |
| — | `prod-*` 预发布识别 | Supported |
| — | Release 分页 `per_page=100` | Supported |

### 安全要求
- 服务端 exe 路径走 ADR-009 信任
- 端口归属校验沿用 R2（不得因多游戏而弱化）
- 不修改服务端 `Config.json`（沿用既有约束）

### 自动化测试
- 版本解析：`1.0.0+hash`、`prod-4.7.0`、分页第 2 页
- 双通道并行：两个通道各自状态互不干扰（临时目录 + 假 exe）
- 端口被陌生进程占用 → 拒绝（复用 R2 测试思路）

### 验收标准
- [ ] 双通道可并存，各自启停
- [ ] `prod-*` 只在 prod 通道被选
- [ ] 分页能取到 30 条之外的 tag
- [ ] 停止服务端时游戏在运行 → 拒绝（回归 R5）

### Issue 拆分
`U4-1` 通道抽象 · `U4-2` release 查询与分页 · `U4-3` 双通道启停 · `U4-4` 日志与状态

### 回滚
单通道仍可用；回滚后配置回落到默认通道。

---

## U5 — Unified Management

### 目标
把分散能力统一成管理子系统；**下载队列成为公共基础设施**。

### 范围
| 模块 | 能力 |
|---|---|
| Profile Manager | 创建/切换/复制/删除 |
| MOD Manager | 安装/启用/禁用/卸载 |
| Component Manager | 组件安装与更新 |
| Package Manager | 三态 |
| Download Manager | 队列/并发/暂停/恢复/续传 |
| Task Manager | 后台任务与状态 |
| Integrity Manager | 完整性检查 |
| Recovery Manager | 失败恢复与回滚 |

### 明确不做
- 不做"全部一起更新"的一键批量（风险不匹配收益）
- 不做后台常驻服务（任务随应用生命周期，重启后恢复状态）

### 依赖
**U3 与 U4 接口稳定后**才开工（任务书 §三 的硬约束）

### 关键要求（下载队列）
- 任务持久化；应用退出后重启能恢复状态
- 断点续传（服务端支持时）
- SHA256 校验（复用 R6 的 `update` 校验逻辑）
- 并发上限、失败重试（退避）、可取消
- **失败不得留下半安装状态**（复用 R6 的事务记录思路）

### 安全要求
- 下载产物校验失败即丢弃（沿用 R6）
- 安装事务不得跨过路径信任（ADR-009）
- 恢复流程不得删除"最后一个可用版本"

### 自动化测试
- 队列：并发上限、取消、重启恢复
- 半安装：中断后状态可识别并可恢复
- 校验失败：产物被丢弃，不留残file

### 验收标准
- [ ] 同时两个下载任务不互相覆盖（R6 的隔离暂存已具备）
- [ ] kill 进程后重启，队列状态正确（未完成 ≠ 可用）
- [ ] 失败安装后程序仍可启动旧版本

### Issue 拆分
`U5-1` 下载队列 · `U5-2` 任务与状态 · `U5-3` 安装事务 · `U5-4` 完整性检查 ·
`U5-5` Profile/MOD/组件/包管理器的统一入口 · `U5-6` 恢复

### 回滚
管理子系统为新增；回滚不影响既有启动链。

---

## U6 — Functional UI

### 目标
核心功能的可操作界面。**不是 0.9.5 的视觉重构。**

### 范围（至少）
游戏选择与切换 · 安装管理 · Profile · MOD · 组件 · 下载队列 · 服务端 · 设置 · 日志与错误

### 明确不做
- 不做视觉重构、不做动效设计
- 不做"只能显示状态、按钮无功能"的假界面

### 依赖
U5（服务接口稳定）

### 验收标准
- [ ] 每个页面上的按钮都真正调用后端并有结果反馈
- [ ] 后端拒绝时（如会话中）界面显示原因而不是静默失败
- [ ] 未实现的功能**不出现**入口（不做灰色占位）
- [ ] 组件交互有 DOM 测试（复用 R6 的 @testing-library/svelte 栈）

### Issue 拆分
`U6-1` 游戏与安装 · `U6-2` Profile · `U6-3` MOD · `U6-4` 组件与包 ·
`U6-5` 下载队列 · `U6-6` 服务端 · `U6-7` 日志与错误

### 回滚
UI 与后端解耦，回滚到 0.8.1 的 5 页界面不影响数据。

---

## U7 — Regression & Acceptance

### 目标
全面验收，产出 `docs/U7-ACCEPTANCE.md`。

### 必做 12 项（任务书 §二）
1. 0.8.x HSR 启动链路回归
2. 官方/私服共用客户端验证
3. XXMI 矩阵逐项验收
4. Cyrene 双通道验收
5. SQLite 迁移与恢复
6. 路径篡改测试
7. 下载中断与恢复
8. MOD 安装失败恢复
9. Profile 隔离
10. 多 Adapter 隔离
11. 性能与内存
12. Windows CI 与发布包

### 状态纪律
U0 中没有可靠证据的项目保持 `Unverified`：
- XXMI 可执行文件不在本地盘点目录 → 已安装版本不能冒充二进制实测
- Cyrene 设置弹窗逐项 label 未验证

### 验收标准
- [ ] 12 项逐条有证据（命令 + 输出 + 结果）
- [ ] 矩阵中所有 `Supported` 项都有测试
- [ ] CI 在最终 HEAD 绿
- [ ] `Unverified` 项如实列出，不写成完成

---

## 附：Issue 拆分汇总

| 阶段 | Issue 数 | 建议标签 |
|---|---|---|
| U1 | 4 | `u1-core` |
| U2 | 7 | `u2-config` |
| U3 | 8 | `u3-xxmi` |
| U4 | 4 | `u4-cyrene` |
| U5 | 6 | `u5-manage` |
| U6 | 7 | `u6-ui` |
| U7 | 1 | `u7-acceptance` |
| **合计** | **37** | |

拆分原则：每个 Issue 可在一次会话内完成并独立验证；跨 Issue 的依赖写进 Issue 描述。





