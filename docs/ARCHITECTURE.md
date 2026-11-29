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

```
StarRail.exe ──► 本地 MITM :18xxx ──┬─► 白名单域名 → 127.0.0.1:21000（明文转发）
                                     └─► 其他域名   → Clash 7897（tunnel，不解密）
```

### 4.3 重定向方式候选（P2 决策项，未定）

| 方案 | 机制 | 优点 | 风险 |
|---|---|---|---|
| A 系统代理接管 | 改 `HKCU\...\Internet Settings` + `InternetSetOption` | 覆盖面最广，Unity 默认走它 | 影响全系统；崩溃后残留会断网 |
| B Clash 规则 | 在 Clash 配置加规则 | 不影响其他程序；可回滚 | 无法按进程区分官服/私服；需重载配置 |
| C hosts + 本地 443 | 域名指向 127.0.0.1 | 不依赖代理设置 | 需管理员、需占 443、影响官服 |
| D WinHTTP 层设置 | `netsh winhttp set proxy` | 覆盖 WinHTTP 客户端 | 需管理员；不覆盖 WinINET |

倾向：**A 为主（可编程、可恢复），B 为辅（用户已在用 Clash，规则可作兜底）**。三者在 P2 需要实测对比。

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

## 5. 注入设计（P3）

顺序：`CyreneHook.dll` → `SRMI\d3d11.dll`（网络先于图形，避免早期请求漏网）。

环境变量：`CYRENE_PROXY`、`CYRENE_WEB_TARGET`（复用 CyreneHook 的约定）。

失败阶段上报：

| 阶段 | 表现 |
|---|---|
| CreateProcess 失败 740 | 目标需要提权 → 提示并走 UAC |
| 注入 DLL 1 失败 | 报 CyreneHook 路径/权限 |
| 注入 DLL 2 失败 | 报 3DMigoto 路径（可能是 XXMI 更新后路径变化） |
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
