# ADR-011：保持 ADR-006 网络策略，0.9.0 不引入通用代理配置

- 状态：**已冻结**（0.9.0 架构冻结，2026-12-01）
- 决策来源：0.9.0 架构冻结文本 ADR-004「网络与代理策略」
- 编号：本仓库续编为 ADR-011，原因见 [索引](README.md)
- 关系：**重申并加固** [ADR-006](../../docs/ARCHITECTURE.md) 与 ADR-007，不推翻

---

## Context

U0 盘点里 XXMI 有一个完整的 `proxy.*` 配置块：

```jsonc
"proxy": {
  "enable": false, "type": "HTTPS", "host": "", "port": "",
  "use_credentials": false, "user": "", "password": "",
  "proxy_dns_via_socks5": true
}
```

按功能对齐矩阵（S-05），这看起来是"应该整合"的一条。但本项目已经有
ADR-006（私服链路与 Clash 解耦）与 ADR-007（上游代理只作显式选择），
它们是在真实故障之后形成的结论，不是纸面偏好：

- ADR-006 的形成过程是一次**推翻**：原任务书要求"非目标流量必须经 Clash 7897"，
  实际用户环境在 TUN 与系统代理之间切换，导致原方案时好时坏。
  最终结论是"**整条私服链路只允许 loopback 字面量地址，出口直连**"，
  这样不随用户的 Clash 模式变化而失效。
- 代码已经落地在 `internal/netenv`：`Direct()` 显式设置 `Transport.Proxy = nil`，
  理由写在注释里——**Go 默认的 `ProxyFromEnvironment` 会读 `HTTP_PROXY`，
  而私服链路本身会设置它，形成"启动器代理自己"的环**。

在 0.9.0 引入通用 `proxy.*`，等于把刚刚关掉的这个洞重新打开，而且是为了
"下载方便"这种低价值理由。

## Decision

**0.9.0 不引入通用 `proxy.*` 配置。**

### 网络功能分类与策略（冻结）

| 网络功能 | 策略 |
|---|---|
| 游戏流量重定向 | 本地 Loopback（loopback 字面量，ADR-006） |
| Cyrene MITM | 保留现有实现，不改 |
| GitHub API 查询 | Direct |
| 更新包下载 | Direct |
| 上游版本检查 | Direct |
| 系统代理 | **不修改** |
| Clash 配置 | **不读取** |
| 环境代理变量 | **不自动采用** |

### 技术强制要求

**所有** Go HTTP Client 必须显式使用无代理 Transport：

```go
&http.Transport{ Proxy: nil, /* … */ }
```

**禁止**：
- 使用 `http.DefaultClient`（其 Transport 会读环境代理）
- 使用 `http.ProxyFromEnvironment`
- 依赖 `HTTP_PROXY` / `HTTPS_PROXY` / `ALL_PROXY` 的任何隐式行为

> 现状核查（U0 阶段）：`internal/netenv.Direct()` 已符合要求。
> 但 `internal/update` 的 `apiClient()` / `downloadClient()` 用的是
> `http.ProxyFromEnvironment`（在 `downloadClient` 里）与默认 Transport（在 `apiClient` 里）。
> **这是本 ADR 落地时必须修的既有偏差**，列入 U2/U5 的验收项。

### 诚实的能力边界（必须写进用户文档）

本 ADR **不承诺**绕过操作系统级的网络拦截。

- 启动器自身不使用 Clash 的应用层代理设置，也不读它的配置。
- 但 Clash 若以 **TUN 模式**接管系统流量，操作系统的路由表会捕获包括
  启动器在内的所有出站连接——这不在应用能控制的范围内。
- 用户若在强网络限制下无法下载，正确做法是调整系统/Clash 层，而不是让启动器
  偷偷引入代理。

## Alternatives

| 方案 | 为何不选 |
|---|---|
| 引入完整 `proxy.*`（对齐 XXMI） | 与 ADR-006 直接冲突；重新引入"启动器代理自己"的环；需要重新验证整套网络假设 |
| 只给"下载"加代理 | 看似折中，但会把两条网络路径的语义分开，用户无法预测哪个请求走了哪里；且需新配置项与新 UI，收益不成比例 |
| 跟随系统代理 | 与 ADR-006 的"不跟随系统代理"直接矛盾；TUN/规则模式下行为不可预测 |
| 读 Clash 配置自动适配 | 引入外部格式依赖，且 ADR-006 已明确"不读写 Clash 配置" |

**若将来确实需要下载专用代理**：另立新 ADR，明确其作用范围（只作用于下载）、
不进入 Universal Core、不与游戏链路共享 Transport，并重新验证 ADR-006 的前提。

## Consequences

**正面**

- 网络行为可预测：任何一次出站请求都直连，不随用户环境影响。
- 保持 R3/R6 已验证的网络可靠性（超时、半关闭、loopback 硬校验）。
- 减少一类"用户配了代理但只有一半请求走代理"的排障成本。

**负面**

- **在没有直连能力的网络环境下，下载/更新会失败**。这是明确的取舍：
  用户需要自行解决网络可达性。文档必须写清楚。
- 与 XXMI 的功能对齐矩阵里 S-05 保持 `Deferred`（不是 `Unsupported`，是"暂不做"）。

## Security Considerations

1. **不采用环境代理**消除了一个真实的攻击面：恶意程序设置 `HTTP_PROXY`
   就能把启动器的所有请求（含更新检查）导向自己的中间人。
   这与 R6 建立的"更新真实性"直接相关——如果传输可被环境变量劫持，
   HTTPS 的信任链仍在，但流量画像与可用性会被控制。
2. **不读 Clash 配置**：减少对外部文件格式的依赖与解析面。
3. **不修改系统代理**：启动器不留下需要"退出时恢复"的全局状态
   （R6 已确认系统代理"从不修改，因此无需恢复"）。
4. **loopback 硬校验**（ADR-006 / R3）保持不变：`NormalizeListenAddr` 只接受
   IPv4 回环，`::1` 与 LAN IP 明确拒绝。

## Migration Strategy

无需迁移：0.9.0 不新增代理配置项，0.8.1 也没有。唯一的动作是**修正既有偏差**：

1. 审计所有 `http.Client` / `http.Transport` 的构造点。
2. 把 `ProxyFromEnvironment` 与默认 Transport 改为 `Proxy: nil`。
3. 加一条测试：构造的 client 的 `Transport.Proxy` 必须为 `nil`。

## Acceptance Criteria

- [ ] 全仓库不存在 `ProxyFromEnvironment`（`grep` 为空）
- [ ] 不存在未显式配置 Transport 的 `http.Client{}` 或 `http.DefaultClient`
      （用测试或 lint 强制）
- [ ] `internal/update` 的 API 与下载 client 均为直连（**当前不符合，需修**）
- [ ] 设置 `HTTP_PROXY=https://127.0.0.1:1` 后，更新检查与下载仍然直连
      （测试：请求不会失败于该代理）
- [ ] 用户文档明确写出"不承诺绕过 TUN / 系统级拦截"
- [ ] 功能矩阵中 S-05 标记为 `Deferred` 并附理由，不是悄悄消失
