# ADR-010：单库按 Game ID 分区，静态 Game Adapter + Capability 架构

- 状态：**已冻结**（0.9.0 架构冻结，2026-12-01）
- 决策来源：0.9.0 架构冻结文本 ADR-003「多游戏配置架构」
- 编号：本仓库续编为 ADR-010，原因见 [索引](README.md)
- 依赖：[ADR-008 存储](ADR-008-storage.md)

---

## Context

0.8.1 的代码里，HSR 是**硬编码的前提**而不是一个实例：

| 位置 | 硬编码形态 |
|---|---|
| `internal/hsr/` | 整个包就是"HSR 的规则"：`StarRail.exe`、`Config.json`、21000/23301 端口 |
| `internal/session/private.go` | 直接 import `hsr`，直接调 `hsr.Server` |
| `internal/app/launcher.go` | `Snapshot` 里写死 HSR 客户端/服务端识别 |
| `internal/components/components.json` | 组件 ID 与 HSR 绑定 |

0.9.0 的目标是"面向多游戏的统一平台"。如果继续把 HSR 事实散落在 core 里，
新增第二个游戏只能靠复制一份启动器——这正是要避免的结局。

U0 盘点提供了现成的参照：XXMI 用 **Importer** 概念管理 6 个游戏
（GIMI/SRMI/WWMI/ZZMI/EFMI/HIMI），每个 importer 有独立的游戏识别字段
（`game_exe_names`、`process_exe_names`、`game_folder_names`、`game_folder_children`）
和独立的启动/注入设置。它是 GPL-3.0，**不能复制实现**，但结构值得对齐。

## Decision

### 1. 单一数据库，按 `game_id` 逻辑分区

不按游戏拆库（ADR-008 已定单库）。所有游戏相关表都带 `game_id`，
外键指向 `games(id)`。

逻辑结构：

```
SilverWolfLauncher
├── Global          ← 无 game_id
│   ├── Settings            全局设置
│   ├── DownloadManager     下载队列（跨游戏共享）
│   ├── UpdateManager       更新记录
│   └── ComponentRegistry   组件登记（按 game_id 可选绑定）
│
├── Games           ← 每张表都带 game_id
│   ├── hsr
│   │   ├── Installation     安装位置与版本
│   │   ├── AdapterConfig    该游戏的适配器配置
│   │   ├── Profiles         Profile
│   │   ├── Mods             MOD
│   │   └── Components       该游戏绑定的组件
│   └── <未来游戏> …
│
└── Database
    └── launcher.db
```

**硬性要求**：游戏相关表必须有 `game_id`；查询必须带 `game_id` 条件；
跨游戏查询属于"全局视图"，必须显式声明。

### 2. 静态 Game Adapter 注册（不引入动态插件）

```go
// 方向性接口，最终以 U1 实际代码为准
type GameAdapter interface {
    ID() string            // "hsr"
    Name() string          // "崩坏：星穹铁道"
    Capabilities() []Capability

    DetectInstallations(ctx context.Context) ([]Installation, error)
    ValidateInstallation(ctx context.Context, inst Installation) error

    LoadConfig(ctx context.Context, inst Installation) (GameConfig, error)
}
```

注册方式：**编译期静态注册**（一个 `registry.go` 里列出所有 adapter）。
不引入 DLL 插件、不引入脚本插件、不引入运行时下载 adapter。

理由：动态插件会带来签名、加载顺序、版本兼容、崩溃隔离四个新问题，
而 0.9.0 的收益只是"少改一行代码"——不值得。

### 3. Capability 声明与查询

游戏能力差异用 capability 表达，而不是 `if gameID == "hsr"`：

```go
type Capability string

const (
    CapPrivateServer Capability = "private-server" // 有私服链路
    CapModInjection  Capability = "mod-injection"  // 支持 MOD 注入
    CapProfile       Capability = "profile"        // 支持 Profile 切换
    CapNetworkHook   Capability = "network-hook"   // 需要 MITM 重定向
)
```

**规则**：core 只调用 `adapter.Supports(cap)` 判断，**不支持时必须返回
明确的 `ErrUnsupported`**，不允许静默跳过、也不允许退化成"看起来能用但什么都不做"。

### 4. HSR 是第一个完整适配目标

`internal/hsr/` 保留为 HSR 的事实来源，但只能被 `internal/adapters/hsr` 引用。
Universal Core（`internal/core`、`internal/store`、`internal/tasks`）**不得 import 任何
游戏专属包**——这一条要用测试强制（见 Acceptance）。

### 5. 保留既有决策

- 官方客户端与私服**共用同一客户端**，不创建第二份完整客户端（ADR-003，未推翻）。
- 不修改官方客户端文件、不改反作弊（任务书 §3.3 边界）。

## Alternatives

| 方案 | 为何不选 |
|---|---|
| 每游戏一个数据库 | 下载队列/组件/包版本是全局的；备份与跨游戏视图复杂化 |
| 动态插件（DLL / 脚本） | 引入签名与兼容负担；0.9.0 无此需求 |
| 每个游戏 fork 一份启动器 | 明确要避免的结局——维护成本随游戏数线性增长 |
| 单表 + `game` 文本列不做外键 | 会退化成"字符串当 ID"，无法保证引用完整性 |
| 用 `if/switch` 判断游戏类型 | 每加一个游戏就要改 core，违反开闭原则 |

## Consequences

**正面**

- 新增游戏 = 新增一个 adapter + 一批数据，core 不动。
- 能力差异显式化，"这个游戏不支持某功能"在类型层面可表达、可测试。
- 数据隔离：一个游戏的 Profile 不会串到另一个。

**负面**

- 一次性的抽取成本：`internal/session`、`internal/app` 需要从"直接调 hsr"改为"通过 adapter"。
  这是 0.9.0 最大的一笔重构，也是**唯一被批准的**核心重构。
- 接口抽象有过度设计风险：只抽 **HSR 真实用到的**能力，不为假想游戏设计。

**约束（防止抽象失控）**

- 接口方法数上限：U1 冻结时不超过 8 个方法。
- 任何"为将来可能需要的游戏"添加的方法，必须先有一个真实的第二 adapter 或模拟 adapter 验证。

## Security Considerations

1. **adapter 不得提升权限**：adapter 只能通过 core 提供的服务执行危险操作
   （启动进程、注入、改配置），不能自己开洞。
2. **game_id 不得由外部输入直接决定文件路径**：所有落盘路径由 core 生成，
   adapter 只提供 ID（防止路径穿越）。
3. **能力与权限对齐**：声明了 `mod-injection` 的 adapter 才允许调用注入服务；
   core 侧仍要做路径信任校验（ADR-009），不因 adapter 声明而跳过。
4. **跨游戏隔离**：删除一个游戏的数据不得影响其他游戏；
   有测试覆盖（见 Acceptance）。

## Migration Strategy

1. 0.8.1 → 0.9.0：现有 HSR 配置映射为 `game_id = "hsr"` 的一行 `games` 记录，
   其 `installation` 来自旧 `GamePath` / `ServerPath`。
2. 现有组件登记表（`internal/components/components.json`）迁移为 `components` 表，
   HSR 专属项标 `game_id = "hsr"`，通用项（如自更新）`game_id = NULL`。
3. 迁移后旧 JSON 保留（ADR-008 的迁移策略同样适用于本节）。
4. 若迁移时发现配置残缺（例如 `GamePath` 为空），记录为"未配置该游戏"，
   不阻断其他游戏。

## Acceptance Criteria

- [ ] HSR 通过 `GameAdapter` 注册并完成完整功能（启动、私服、注入、组件）
- [ ] **`internal/core`、`internal/store`、`internal/tasks` 不 import `internal/hsr`**
      ——用 `go list -deps` 写一条测试强制
- [ ] 新增一个 `fake` adapter（仅测试用，无真实游戏）不需要改 core 的任何文件
- [ ] 请求不支持的能力时返回 `ErrUnsupported`，且 UI 显示"该游戏不支持此功能"
- [ ] 同一份数据库里两个游戏的 Profile 互不干扰（有测试）
- [ ] 删除 game A 的数据不影响 game B（外键 + 级联测试）
- [ ] `game_id` 出现在所有游戏相关表；`go vet` 或 schema 测试能查出遗漏
- [ ] 官方/私服仍共用同一客户端（回归测试，见 U7）
