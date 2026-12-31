# Silver Wolf Launcher — 技术架构

状态：P0 草案
日期：2026-11-28

---

## 1. 架构总览

```
┌─────────────────────────────────────────────────────────────┐
│                     Silver Wolf Launcher                    │
│                    Wails v3 + Go + Svelte                    │
│                                                             │
│  ┌──────────────────────── Application Core ──────────────┐  │
│  │  lifecycle/   模式与会话状态机                          │  │
│  │  modes/       official | private                        │  │
│  │  processes/   进程发现、互斥、等待、回收                │  │
│  │  events/      状态推送到 UI                             │  │
│  └───────────────────────────────────────────────────────┘  │
│                                                             │
│  ┌──── Managers ────────────────────────────────────────┐   │
│  │ game  inject  network  server  updates  config  log    │   │
│  └──────────────────────────────────────────────────────┘   │
│                                                             │
│  ┌──── Adapters（唯一允许接触上游的地方）──────────────┐    │
│  │  xxmi/      读配置、定位 SRMI、d3d11.dll              │    │
│  │  cyrene/    patch-proxy（MIT）作为 Go 库引入           │    │
│  │  migoto/    DLL 注入（CreateRemoteThread）             │    │
│  │  march7/    服务端目录、exe、config、日志              │    │
│  │  clash/     上游代理探测（可选，只读）                 │    │
│  └──────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
              │                    │                  │
              ▼                    ▼                  ▼
      StarRail.exe          本地 MITM 代理      March7thHoney
      (+ d3d11.dll            :18xxx           127.0.0.1:21000
       + CyreneHook.dll)          │            127.0.0.1:23301
                                  ▼
                            Clash 7897（上游）
```

### 分层职责

| 层 | 职责 | 不允许 |
|---|---|---|
| `frontend/` | 展示与交互 | 直接操作系统 |
| `internal/app` | Wails 服务方法（Go 侧 API） | 写业务逻辑 |
| `internal/core` | 会话状态机、进程、事件 | 依赖具体游戏 |
| `internal/*` managers | 各领域的编排逻辑 | 直接调用上游私有函数 |
| `adapters/*` | 上游适配（路径、配置、协议） | 反向依赖 managers |
| `internal/platform` | Windows 特有能力（UAC、注册表、注入、证书） | 含业务判断 |

---

## 2. 关键决策（ADR 摘要）

> **编号说明**：本节 ADR-001 ~ ADR-007 为历史决策摘要，保持不变。
> 0.9.0 架构冻结的四项重大决策因编号冲突续编为 **ADR-008 ~ ADR-011**，
> 全文见 [`docs/adr/`](adr/README.md)——其中 ADR-011 重申本节 ADR-006 / ADR-007。

### ADR-001 复用 Cyrene 的 patch-proxy，不自研 MITM

- 结论：复用 `Mar7thDev/CyreneLauncher v1.3.0` 的 `pkg/patch-proxy`（MIT），**以 vendored 源码方式**纳入 `internal/upstream/cyrene/`。
- 理由：该实现已包含 MITM、动态签发叶证书、RSA 公钥替换、URL 重写、EC2B 抓取，属于"成熟能力，不重复开发"。
- **2026-11-29 补充（推翻"作为 Go 依赖引入"的写法）**：上游 `go.mod` 声明 `module cyrene-launcher`，与仓库路径 `Mar7thDev/CyreneLauncher` 不一致，`go get` 会因 module path 不匹配而失败；`replace` 到本机绝对路径不可提交。因此只能是 vendored 源码。MIT 允许，7 文件共 23.6 KB，其中 6 个与本机副本 SHA-256 完全相同，只有 `proxy.go` 需要自写（带结构化日志）。
- 代价：上游更新需手工合并；须保留版权头并在 `THIRD_PARTY_NOTICES.md` 记录上游 commit。
- 已实测：2026-11-27 用该库编译出可运行的 `hsr-launcher.exe`（7,246,336 B），代理与双注入均工作。

### ADR-002 注入器改为支持多 DLL

- 上游 `injector.Launch(exe, dllPath, env)` 只接受单个 DLL，且 `ensureDLL` 会校验内嵌字节覆盖磁盘文件。
- 结论：项目内维护一份改造版（`dllPaths []string`），不修改上游仓库。
- 已实测：同时注入 `CyreneHook.dll` + `SRMI\d3d11.dll` 成功，3DMigoto 正常加载。

### ADR-003 官方与私服用同一客户端 → 必须显式模式切换

- 事实：两种模式是同一个 `StarRail.exe`、同一条路径。
- 结论：无法用 Clash 的 `PROCESS-PATH` 规则区分；必须由 Launcher 在进入私服模式时建立重定向、退出时拆除。
- 待定：重定向方式（系统代理 / Clash 规则 / hosts），见 P2。

### ADR-004 上游组件用"外部进程 + 配置"接入，不整包 fork

| 组件 | 接入方式 |
|---|---|
| XXMI Launcher | 外部进程；只读它的 `XXMI Launcher Config.json` 与 `SRMI\` 目录 |
| SRMI / 3DMigoto | 作为 DLL 资源被注入；不解析 mod 逻辑 |
| Cyrene | 只取 `patch-proxy` + `injector` 两个包（MIT） |
| March7thHoney | 外部进程；只读 `Config.json`、exe 版本、日志 |

### ADR-005 官服模式不改系统状态

官方模式只调用 miHoYo Launcher，不写注册表、不装证书、不改代理。

### ADR-006 私服链路与 Clash 解耦（2026-11-29）

- 背景：用户要求「启动器不受 Clash 影响」，推翻原任务书「非目标流量必须经 Clash 7897」。
- 事实（两次取证，见 §4.2.1）：上午是 TUN + `mode: global` + `dns-hijack: any:53`；傍晚用户改为系统代理 + `mode: rule`，TUN 关闭。
- 决策：**整条私服链路只允许 loopback 字面量地址**；出口直连（`Proxy: nil`）；不读写 Clash 配置；不跟随系统代理。
- 理由：环境变松后结论不变，但理由换了——`ProxyOverride` 已把 `127.*` 排除在系统代理外，loopback 连接本来就不会进 7897；而规则模式下非 loopback 的私服地址会被规则引擎判定。更重要的是 loopback-only 在两种模式下都成立，不必随用户切换 Clash 模式打补丁。
- 代码落地：`internal/netenv`
  - `Direct()` —— 显式 `Transport.Proxy = nil`，供本项目自身请求使用。若不这样写，Go 默认的 `ProxyFromEnvironment` 会读 `HTTP_PROXY`，而我们的私服链路恰好会设置它，形成「启动器代理自己」的环。
  - `Detect()` —— 探测隧道网卡与系统代理，`silverwolf-cli status` 直接展示。**只描述环境，不推导结论**：loopback 是项目常量，不是环境变量。
  - `IsLoopbackAddr()` —— 供 P2 在转发路径上做断言，宁可报错也不把私服流量发向公网。
- 代价：不享受 Clash 的分流/CDN 优选；这些能力对私服链路本来也无意义。
- 未决（2026-11-29 全部收敛）：~~改写 gateway 地址能否留住 KCP/UDP~~ → **不需要改写**，M7H 本就返回 loopback（`docs/archive/P2-PROBE.md`）；~~`StarRail.exe` 是否真的走我们给的代理~~ → **会走**，真实客户端已完成一次登录（`docs/archive/P2-VERIFICATION.md`）。

### ADR-007 上游代理（若有）只作为应用的显式选择

若将来需要让启动器自身的更新检查走代理，必须是用户在设置里显式填写的地址，不能从系统代理或环境变量推断。默认永远是 `Direct()`。

---

## 3. 会话状态机

```
        ┌──────────┐
        │  Idle    │◄────────────────────┐
        └────┬─────┘                     │
             │ 选择模式                   │ 清理完成
             ▼                            │
     ┌───────────────┐              ┌─────┴─────┐
     │ Preflight     │ 失败→报错     │ Cleaning  │
     │ 版本/进程/端口 │              │ 恢复代理   │
     └───────┬───────┘              │ 停代理     │
             ▼                      │ 停服务端   │
   ┌──────────────────┐             └─────▲─────┘
   │ ServerStarting   │                   │
   │ (仅 private)     │                   │
   └────────┬─────────┘                   │
            ▼                             │
   ┌──────────────────┐                   │
   │ ProxyStarting    │                   │
   │ 装证书/接管代理   │                   │
   └────────┬─────────┘                   │
            ▼                             │
   ┌──────────────────┐   游戏退出         │
   │ GameRunning      │───────────────────┘
   │ (可读日志/停止)   │
   └──────────────────┘
```

契约：

- `Preflight` 失败必须停在原地，不产生任何系统改动。
- 进入 `ProxyStarting` 后，任何一步失败都要回滚到 `Cleaning`。
- `Cleaning` 必须幂等（重复执行不报错）。
- 进程被强杀时，下次启动先做一次 "assume dirty" 清理。

---

## 4. 网络设计（P2 核心）

### 4.1 现状与问题

2026-11-27 实测：注入成功、代理端口在监听、代理进程确实向 21000 发起过连接，但

- 游戏只有 3 条 TCP 连到本地代理，
- 仍有 10~32 条连到 Clash `7897`，
- 私服服务端**零请求**。

推断：Unity 的 `UnityWebRequest` 使用 Windows 系统代理，`CyreneHook` 只覆盖部分 WinHTTP/WinINET 路径。

### 4.2 目标链路

**2026-11-29 修订：原「非目标流量 → Clash 7897」的要求被用户推翻。现行约束是「不受 Clash 影响」。**

```
StarRail.exe
   │  CONNECT / CYRENE_PROXY → 127.0.0.1:<port>     ← 全程 loopback
   ▼
本地 MITM 127.0.0.1:<port>
   ├── 命中 redirectDomains ──► 127.0.0.1:21000   字面量，不经 DNS
   └── 未命中 ─────────────────► 直连出网（Proxy=nil），不经 7897
```

三条不可协商的规则：

1. **链路里不允许出现非 loopback 地址。** 这是**项目固有约束**，与 Clash 当前开哪种模式无关——环境变化只改变理由，不改变结论。
2. **不经过 Clash。** 未命中白名单的流量由本地代理直接 dial 出网，`Transport.Proxy` 必须为 `nil`。绕开 7897 是明确要求，不再是「不得绕过」。
3. **不读写 Clash 的配置，也不读系统代理设置。** 跟进系统代理就等于让 Clash 决定我们的出口。

### 4.2.1 环境取证：两次快照，同一个结论

Clash 的模式在 P0 期间被用户改过一次，两次都做了完整取证。

**快照 A — 2026-11-29 上午：TUN + 全局**

```
128.0.0.0/1  →  Meta 虚拟网卡 (198.18.0.2)  metric 0     ← 半个 IPv4 空间被抢
tun: { enable: true, auto-route: true, strict-route: true, dns-hijack: ["any:53"] }
mode: global                                              ← 规则全失效
ProxyEnable: 0                                            ← 系统代理关，靠 TUN
```

结论：网络层抓包，改系统代理 / hosts / WinHTTP 全部无效。这解释了 11-27「10~32 条连接送去 7897、私服零请求」，与 hook 是否生效无关。

**快照 B — 2026-11-29 傍晚（当前）：系统代理 + 规则**

```
enable_tun_mode: false      Meta 网卡已消失，0.0.0.0/1 与 128.0.0.0/1 路由已撤
mode: rule                  规则恢复生效
enable_system_proxy: true   ProxyEnable=1 → 127.0.0.1:7897
ProxyOverride: localhost;127.*;192.168.*;10.*;172.16.*-172.31.*;*.local;<local>;1.1.1.3
```

**环境变松了，但 loopback 约束不放松，理由换了三条：**

- **`ProxyOverride` 已经把 `127.*` 排除在系统代理之外。** 也就是说 loopback 连接本来就不会被送进 7897——这是能直接利用的既成事实，不需要我们改任何设置。
- **规则模式下，非 loopback 的私服地址会被规则引擎判定。** 一旦落到 `MATCH` 或某条代理策略上就被送走；而 loopback 根本不进规则引擎。
- **不为「将来 Clash 再改回去」重写代码。** 用户可能再切 TUN。loopback-only 在两种模式下都成立，是唯一不必随环境打补丁的方案。

`dns-hijack` 随 TUN 一起消失了，理论上 hosts 又可用；但因为 loopback 方案不需要解析，这项能力对私服链路无价值，不采用。

**两个悬念都已消除。**

其一，「P2 核心是改写 `query_gateway` 响应」的推论**被证伪，且不需要**（`docs/archive/P2-PROBE.md`）：M7H 的 `HttpServer.PublicAddress` 与 `GameServer.PublicAddress` 本就配成 `127.0.0.1`，dispatch 返回的 `dispatch_url` 直接就是 `http://127.0.0.1:21000/query_gateway`，gateway 返回里的服务器地址与端口直接就是 `127.0.0.1:23301`。服务端已把自己完整宣告在 loopback 上，客户端不需要任何地址改写。

其二，「`StarRail.exe` 会不会真的走我们给的代理」**已在真实客户端上验证为会**（`docs/archive/P2-VERIFICATION.md`）。TUN + `mode: global` 全程未动，完成了一次完整登录：

```
query_dispatch → Combo login validated (uid=10002) → query_gateway
→ GameServer New connection 127.0.0.1:55557 → PlayerGetToken accepted
→ key exchange successful
```

游戏侧 `UDP 127.0.0.1:55557 → 127.0.0.1:23301`，KCP 走 loopback。全程未改系统代理、未装新证书。

**结论：方案 E（`CYRENE_PROXY` + CyreneHook）为主方案，CyreneHook 覆盖面足够，无需退到方案 A。** 实测到的真实 dispatch 域名为 `globaldp-prod-cn01.bhsr.com`，落在 `redirectDomains` 的 `bhsr.com` 后缀内。

### 4.3 重定向方式的效力重估

原候选表（A 系统代理 / B Clash 规则 / C hosts / D WinHTTP）是按「应用层能不能拦住流量」排序的。在快照 B 下重估：

| 方案 | 快照 A（TUN+全局） | 快照 B（系统代理+规则） | 结论 |
|---|---|---|---|
| **A 系统代理接管** | 有效：应用连 127.0.0.1，该连接是 loopback | 有效 | 可用，但**侵入性最大**：游戏期间所有遵守系统代理的应用都被带进我们的 MITM |
| **B Clash 规则** | 无效：`mode: global` 忽略规则 | 技术可行：可按进程放行 | **原则性放弃**：依赖 Clash 配置即「受 Clash 影响」，且用户换模式就失效 |
| **C hosts + 本地 443** | 无效：`dns-hijack` 覆盖 | 可行：DNS 恢复 | 备选；需管理员、需占 443、污染全局解析 |
| **D WinHTTP** | 覆盖面窄 | 覆盖面窄 | 仅作补充 |
| **E `CYRENE_PROXY` + CyreneHook** | 有效 | 有效 | **主方案**：按进程生效，不改任何全局设置 |

排序变了：**E 升为主方案，A 降为兜底。**

理由是快照 B 暴露了 A 的真实代价——系统代理是全局用户设置，接管它会把浏览器等无关应用一起卷进来。E 通过环境变量只影响被 hook 的那个进程，退出即失效，没有残留风险，也不碰注册表。

A 仍然保留，但只在 E 的覆盖面被证明不足时启用（11-27 的怀疑正是「CyreneHook 只覆盖了部分 WinHTTP 路径」，这一点需要实测确认，不能假设）。

### 4.4 日志字段（每条 CONNECT 一行）


```
time, pid, process, connect_host, sni, redirect(match|tunnel),
upstream(21000|7897), tls(ok|fail:reason), status, bytes, duration_ms
```

**现状与缺口（2026-11-29 核实）**：`hsr-launcher/proxy/proxy.go` 只有 5 条 `fmt.Printf`：

```
[req   ] <method> <host> redirect=<bool>
[mitm  ] ok <hostname>   /  handshake FAILED <hostname>: <err>
[fwd   ] <method> https=<bool> <host> -> <target>
```

缺 **`status`、`duration_ms`、`bytes`、`pid`、`process`** 五个字段——响应侧的观测完全没有。因此 P2 必须自建日志层，这不是"优化上游"，而是上游没有这个能力。

### 4.5 域名表（来自源码，禁止猜测）

`pkg/patch-proxy/proxy.go` → `redirectDomains`，**后缀匹配，含子域**：

```
hoyoverse.com   mihoyo.com   yuanshen.com   starrails.com
bhsr.com        bh3.com      honkaiimpact3.com   zenlesszonezero.com
```

`pkg/patch-proxy/options.go` → `DefaultWebHosts`，**精确 host**，用于 URL 体重写：

```
account.hoyoverse.com             user.hoyoverse.com
sdk.hoyoverse.com                 webstatic.hoyoverse.com
webstatic-sea.hoyoverse.com       hkrpg-sdk-os-static.hoyoverse.com
sdk-os-static.hoyoverse.com
```

私服地址不来自域名表，而来自 `March7thHoney/Config.json`：`HttpServer 127.0.0.1:21000`、`GameServer 127.0.0.1:23301`。**本项目不需要硬编码任何 Dispatch 域名。**

### 4.6 既有 Clash 路由尝试

`...\HSR\Ops\Backups\` 存有两批 Clash 改造备份：

```
Clash-CDN-20261116-090829\  0-Clash-HSR-Script.js  1-Script.js  2-clash-verge.yaml  3-Clash-HSR-Script.test.cjs
Clash-HSR-20261011\         Script.before-cdn-exclusion.js  Script.before.js
```

说明方案 B 曾被实际尝试。P2 开工第一件事是读这几个脚本，先搞清楚上次为什么没成，再决定是否重走。

---

## 5. 注入设计

顺序：`CyreneHook.dll` → `SRMI\d3d11.dll`（网络先于图形，避免早期请求漏网）。
**2026-11-29 真机验证该顺序可行**，两条链路在同一次运行内同时成立。

环境变量：`CYRENE_PROXY`、`CYRENE_WEB_TARGET`、`HTTP(S)_PROXY`、`NO_PROXY`。

### 5.1 `[Loader] loader` 不挡自行注入（已验证）

`SRMI\d3dx.ini` 里有：

```ini
; Settings used by the external 3DMigoto Loader
[Loader]
loader = XXMI Launcher.exe
```

这曾是 P3 最大的未知：如果 DLL 依赖「由 XXMI Launcher 加载」这个身份，自行注入就会被拒。实测结论是**不挡**——直接注入后 3DMigoto 正常初始化、配置 0.358 s 加载完成、零告警。

原因与注释一致：`[Loader]` 段服务于**外部 3DMigoto Loader 可执行文件**，决定 DLL 能否从游戏目录之外被那个 loader 加载。直接注入进游戏进程走的是另一条路径。

推论：**不改 `d3dx.ini`，不经过 XXMI Launcher**。

### 5.2 注入结果自检

会话结束时比对 `d3d11_log.txt` 的大小增量：

- 增长 → DLL 真的接管了 D3D11
- 不增长 → `LoadLibraryW` 成功但未接管，日志里打印日志文件路径供排查

这比「注入调用返回成功」可靠：`LoadLibraryW` 只能证明 DLL 被映射，证明不了它工作。

### 5.3 失败阶段上报

| 阶段 | 表现 |
|---|---|
| CreateProcess 失败 740 | 目标需要提权 → 整体 UAC 重启（已在 preflight 阶段判断，不再事后回滚） |
| 注入 DLL 1 失败 | 错误信息带 DLL 名与路径（`注入 CyreneHook.dll 失败: ...`） |
| 注入 DLL 2 失败 | 同上，指出是 `d3d11.dll`，通常是 XXMI 更新后路径变化 |
| ResumeThread 失败 | 报系统错误码 |

---

## 6. 目录结构（按当前进度，不预建空壳）

```
Silver Wolf Launcher/
├── main.go                  现有（Wails 引导）
├── launcher_windows.go      现有（运维服务，P1 起逐步替换）
├── ui/                      现有（vanilla 前端，P5 迁 Svelte）
├── docs/                    P0 产出
├── configs/                 配置与 schema（按需添加）
├── tests/                   测试（按需添加）
└── tools/PowerShell/        便携 pwsh（git 忽略）
```

P1 起新增（每个目录随代码一起落地，不预先建空目录）：

```
cmd/launcher/          CLI 入口（先 CLI 后 GUI）
internal/core/         状态机、进程、事件
internal/platform/     UAC、注册表、证书、注入
internal/network/      代理编排
internal/server/       服务端管理
adapters/cyrene/       patch-proxy 引入点
adapters/srmi/         SRMI 定位与配置
```

---

## 7. 技术选型

| 项 | 选择 | 理由 |
|---|---|---|
| 语言 | Go 1.26+ | 现有项目已是 Go；上游 Cyrene 也是 Go，可直接引库 |
| 桌面框架 | Wails v3 alpha.74 | 现有项目已用；同作者上游也用，风险可控 |
| 前端 | 先 vanilla，P5 迁 Svelte + TS | 避免 P0 就引入构建链 |
| 数据 | JSON（配置）+ 可选 SQLite（历史） | 单机场景，SQLite 非必需 |
| 日志 | Go `log/slog` 结构化 | 标准库，够用 |
| 打包 | `go build -tags production -ldflags -H=windowsgui` | 现有 README 已验证 |

不引入 Python 作为业务后端；XXMI 保持外部 Python 程序。

---

## 8. 测试策略

| 层 | 方式 |
|---|---|
| 纯逻辑（路径校验、版本比较、路由判定） | 表驱动单元测试 |
| 代理路由 | 本地假上游（httptest）+ 假 CONNECT |
| 进程/注入 | 集成测试，用无害 exe 验证注入链路，**不启动真实游戏** |
| 真实游戏 | 手动验收清单，不自动化 |

现有 `launcher_windows_test.go`（112 行）保留，P1 起随重构迁移。

---

## 9. 未决问题

1. 系统代理接管 vs Clash 规则，需 P2 实测对比（见 4.3）。
2. 崩溃后系统代理残留的自动恢复策略（启动时检测 + 手动入口）。
3. 是否保留 AstaPS（原神）能力：现有代码有，但依赖的 `Launcher/Start-Cyrene.cmd` 已被删除，实际已失效。

