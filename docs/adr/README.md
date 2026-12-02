# ADR 索引

## 编号说明：为什么这批从 008 开始

0.9.0 架构冻结给出了四项决策，原编号为 ADR-001 ~ ADR-004。但本仓库 `docs/ARCHITECTURE.md`
§2 已经存在 ADR-001 ~ ADR-007，且**其中多条正被代码与文档引用**：

| 已有 ADR | 主题 | 引用位置 |
|---|---|---|
| ADR-001 | 复用 Cyrene patch-proxy | `internal/upstream/cyrene/` |
| ADR-002 | 注入器多 DLL | `internal/platform/win/inject_*.go` |
| ADR-003 | 官方/私服共用客户端 | `main.go` 模式开关 |
| ADR-004 | 上游组件外部进程接入 | `internal/components` |
| ADR-005 | 官服模式不改系统状态 | `internal/session/official.go` |
| **ADR-006** | 私服链路与 Clash 解耦 | `internal/netenv`、R3 验收、COMPLIANCE |
| ADR-007 | 上游代理只作显式选择 | `internal/netenv` |

若让新决策复用 001–004，会与上表条目同号异义，破坏决策记录的可追溯性；
而 0.9.0 的 ADR-004（网络策略）本身就在说"保持 ADR-006"——同号会让这句话无法解析。

**处理方式（补充建议，不改动决策内容）**：四项新决策续编为 **ADR-008 ~ ADR-011**，
决策内容与冻结文本逐条一致。

### 编号映射

| 冻结文本 | 本仓库编号 | 主题 |
|---|---|---|
| ADR-001 存储架构 | **ADR-008** | 单一全局 SQLite |
| ADR-002 路径完整性与签名 | **ADR-009** | DPAPI 本地路径信任 |
| ADR-003 多游戏配置架构 | **ADR-010** | 单库按 Game ID 分区 |
| ADR-004 网络与代理策略 | **ADR-011** | 保持 ADR-006，不引入通用 proxy.* |

### 与既有 ADR 的关系

| 新 ADR | 关系 |
|---|---|
| ADR-008 | 取代 P0 阶段"JSON 单一配置"的做法（未成文为 ADR），不改动 ADR-001~007 |
| ADR-009 | 与 R6 的 Ed25519 发布签名**并列且互不复用**，见 ADR-009 §决策 |
| ADR-010 | 依赖 ADR-008；不推翻 ADR-003（共用客户端） |
| ADR-011 | **重申并加固 ADR-006 / ADR-007**，不推翻 |

---

## 全部 ADR

| 编号 | 标题 | 状态 |
|---|---|---|
| [ADR-008](ADR-008-storage.md) | 采用单一全局 SQLite 作为权威数据源 | 冻结（0.9.0） |
| [ADR-009](ADR-009-path-trust.md) | 本地路径信任用 DPAPI，不复用 Ed25519 发布密钥 | 冻结（0.9.0） |
| [ADR-010](ADR-010-multi-game-config.md) | 单库按 Game ID 分区 + 静态 Game Adapter | 冻结（0.9.0） |
| [ADR-011](ADR-011-network-policy.md) | 保持 ADR-006 网络策略，不引入通用代理配置 | 冻结（0.9.0） |
| [ADR-012](ADR-012-xxmi-importer-authority.md) | XXMI Importer 路径以 XXMI 配置为唯一运行时权威 | 冻结（U3-2） |

历史摘要（ADR-001 ~ ADR-007）保留在 `docs/ARCHITECTURE.md` §2，未迁移、未改写。

