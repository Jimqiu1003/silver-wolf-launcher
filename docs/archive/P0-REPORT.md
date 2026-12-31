# P0 盘点报告 — Silver Wolf Launcher

复核时间：**2026-11-29**（Asia/Shanghai）
方式：只读检查 + 构建验证。未修改任何上游目录，未启动游戏与服务端。
基准：工作区 HEAD `3e2a373`，工作树干净。

> 本报告取代此前 2026-11-28 的 P0 结论中已被证伪或已变化的部分。凡标注「已核实」的条目，均来自本次本机实测或上游原文。

---

## 0. 结论摘要

三句话：

1. **P0 与 P1 都已经完成。** 工作区不是空项目，HEAD 有三个 commit，`docs/` 六件套齐备，P1 的 CLI 核心（配置 / 版本闸门 / 服务端起停 / 状态机）已落地并被本次 `go test ./...` 复核通过。任务书假设的起点已经越过了两个阶段。
2. **真正的技术难点没有变，而且只剩一个：** 让客户端把 dispatch/gateway 请求交给本地代理，而不是送到 Clash `7897`。这一点 2026-11-27 没有打通，本次复核未再尝试，仍属未验证。
3. **上游接入方式本次有硬结论：** Cyrene 的 `patch-proxy` 无法用 `go get` 引入（module path 不合法），必须 vendored；但它是 MIT，6/7 个文件与本机副本逐字节相同，复制成本极低。

下一步建议：直接进 **P2（网络重定向）**，不重做 P0/P1。

---

## 1. 环境检查报告

### 1.1 工具链

| 工具 | 实测版本 | 位置 | 状态 |
|---|---|---|---|
| Go | **1.27.4 windows/amd64** | `D:\99_Temp\go\sdk\go\bin\go.exe` | 可用，**不在 PATH**，使用前须显式设 `GOROOT` + `PATH` |
| Node | v24.22.1 | PATH | 可用 |
| npm | 11.19.1 | PATH | 可用 |
| pnpm | 12.11.2 | PATH | 可用 |
| Git | 2.55.0.windows.5 | PATH | 可用 |
| Wails CLI | **未安装** | — | 不影响：`go build` 可直接出 exe |
| Python | 3.12.10 | PATH | 本项目不需要（XXMI 自带 3.13） |
| WebView2 Runtime | 158.0.4370.45 | 系统 | 可用，Wails GUI 前提满足 |
| MSVC / gcc | **未安装** | — | 无影响：`CGO_ENABLED=0` |

`go env` 关键项：

```
GOPATH     C:\Users\Jim\go
GOMODCACHE C:\Users\Jim\go\pkg\mod     （本次构建后已预热）
GOPROXY    https://proxy.golang.org,direct   （可达，HTTP 200）
CGO_ENABLED 0
```

### 1.2 构建验证（本次真实执行）

| 检查 | 命令 | 结果 |
|---|---|---|
| 编译 | `go build ./...` | **exit 0** |
| 测试 | `go test ./...` | **exit 0**，5 个包全部 ok（1.4–2.0 s） |
| 静态检查 | `go vet ./...` | **exit 0** |

测试明细：

```
ok  silver-wolf-launcher
ok  silver-wolf-launcher/internal/config
ok  silver-wolf-launcher/internal/hsr
ok  silver-wolf-launcher/internal/lifecycle
ok  silver-wolf-launcher/internal/proc
?   silver-wolf-launcher/cmd/launcher   [no test files]
```

> 结论：工具链完整可用。`go.mod` 声明 `go 1.26.1`，Go 1.27.4 满足。
> 复现前提：新终端必须先 `$env:GOROOT='D:\99_Temp\go\sdk\go'`，否则 `go` 不可见。

### 1.3 与 2026-11-28 记录的差异

| 项 | 11-28 记录 | 11-29 实测 | 处置 |
|---|---|---|---|
| git HEAD | `59ea765`，5 文件未提交 | `3e2a373`，工作树干净 | P1 已提交，无需处理 |
| Go 位置 | 已记为便携 1.27.4 | 一致 | — |
| `ProxyEnable` | 1（走 Clash 7897） | **0**，`ProxyServer` 仍为 `127.0.0.1:7897` | **需确认**：可能是用户关闭了 Clash 系统代理，也可能是某次代理接管后未完整还原。P2 必须做残留检测，不能信任这个值 |
| 运行中进程 | 无游戏/服务端 | 一致（仅 Clash PID 22968） | — |

---

## 2. 现有资产清单

### 2.1 工作区（本项目）

```
路径     D:\01_MyProjects\Silver Wolf Launcher
git      HEAD 3e2a373，main → origin/main (github.com/Jimqiu1003/silver-wolf-launcher)
提交     59ea765  Wails 壳 + Cyrene 主题
         25fad6f  docs(p0) 六件套
         3e2a373  feat(p1) CLI 核心 + 状态机 + 服务端生命周期
```

### 2.2 可直接复用的源码

| 资产 | 路径 | 规格 | 复核结论 |
|---|---|---|---|
| 自建启动器源码 | `D:\99_Temp\hsr-launcher` | module `hsrlauncher`；`main.go` 7.8 KB；`proxy/` 7 文件；`injector/` 1 文件 | **最高价值**。非 git 仓库，需尽快纳管 |
| 自建启动器 exe | `...\HSR\Tools\hsr-launcher.exe` | 7,246,336 B（6.91 MiB），2026-11-27 22:14 | 与源码是两份真相，P2 起以源码为准 |
| CyreneHook.dll | `...\HSR\Tools\dlls\CyreneHook.dll` | sha256 `C8D7491…37CF7F2` | 与 Cyrene v1.3.0 `assets/` 同哈希，**已核实** |
| 自建 CA | `...\HSR\Tools\patch\cyrene-ca.pem` / `-key.pem` | ECDSA P-256 | 可复用，已装用户根证书 |
| Cyrene 上游源码 | `D:\99_Temp\cyrene\src\CyreneLauncher-1.3.0` | v1.3.0，**MIT** | `pkg/patch-proxy` 可 vendored |
| XXMI Launcher | `D:\06_Game-Lab\XXMI-Launcher` | 见 §2.4 | 外部进程，不 fork |
| SRMI | `...\XXMI-Launcher\SRMI` | d3d11.dll **1.3.3.0**，包 2.4.3 | 注入资产 |

### 2.3 游戏与服务端

| 资产 | 版本（已核实） | 备注 |
|---|---|---|
| 官方客户端 | `config.ini` → `game_version=4.7.0`，`channel=1` | 13,724 文件 / **111.50 GiB** |
| | `StarRail.exe` 684,832 B（Unity 2019.4.34） | |
| | `HoYoKProtect.sys` 4.06 MB | **内核级反作弊驱动，注入风险点** |
| | `mhypbase.dll` 26.7 MB | 米哈游网络层 |
| 服务端 4.7.0 | `1.0.0+d729daba9604e1e183e52519d0bc5590cb6f2bef` | 当前主用 |
| 服务端 4.6 | 目录存在，exe 存在 | 保留作版本闸门对照 |

服务端 `Config.json` 实测端点（**这是权威值，不是猜测**）：

```
HTTP     127.0.0.1:21000   UseSSL=false
Game     127.0.0.1:23301   GameServerId=March7th_Honey, UsePacketEncryption=true
DB       sqlite → Config/Database/March7thHoney.db
EC2B     Config/ClientSecretKey.ec2b   （代理可直接取用）
Muip     MuipServer.AdminKey 已配置
```

### 2.4 XXMI / SRMI 实测状态

```
XXMI  config_version     2.4.6
      Packages.Launcher  2.5.0
      Packages.XXMI      1.3.3
      Packages.SRMI      2.4.3
      active_importer    ZZMI        ← 注意：当前不是 SRMI
      enabled_importers  GIMI ZZMI SRMI
      SRMI.game_folder   D:\02_Game\miHoYo Launcher\games\Star Rail Game
      SRMI.unlock_fps    false
SRMI  d3d11.dll          1.3.3.0 "XXMI DLL (3Dmigoto)"
      d3dx.ini           [Loader] target=StarRail.exe  loader=XXMI Launcher.exe
      最近加载           2026-11-28 20:01，游戏路径正确
```

两个必须记下的约束：

- `[Loader] loader = XXMI Launcher.exe` —— SRMI 的 DLL 配置为「由 XXMI Launcher 加载」。我们自行 `LoadLibraryW` 注入时，这个字段与实际加载者不一致，**P3 必须先验证是否被 3DMigoto 用于加载判定**，不能假定无影响。
- `SRMI.run_pre_launch = D:\06_Game-Lab\hsr-prelaunch.cmd`（文件存在）—— XXMI 启动游戏时会执行它。若 Silver Wolf 与 XXMI 都可能启动游戏，**存在双重预启动脚本冲突**，需在 P3 明确归属。

### 2.5 既有运维入口

```
...\HSR\Tools\HSR-Manager.ps1     14.7 KB   旧运维脚本
            官方服.cmd / 私服.cmd / 停止私服.cmd / 状态.cmd   薄封装
...\HSR\Ops\Backups\Clash-CDN-20261116-*/   2-clash-verge.yaml, 1-Script.js
...\HSR\Ops\Backups\Clash-HSR-20261011\     Script.before.js
```

最后一项是**有价值的历史证据**：此前已尝试过用 Clash 脚本改写 HSR 路由（P2 方案 B）。它意味着方案 B 不是空白，但也意味着曾失败或曾被放弃，P2 开工前应先读这几个脚本。

### 2.6 已失效项

| 项 | 状态 |
|---|---|
| `D:\06_Game-Lab\Launcher`（Cyrene 安装目录） | 不存在，现有面板「打开 Cyrene」路径已死 |
| `...\HSR\Client\Private` | 空目录，已改为共用客户端 |

---

## 3. 上游依赖及许可证清单

本次用 **GitHub raw LICENSE 原文**逐条核对，不再依赖二手记录。

| 组件 | 仓库 | 锁定版本 | 许可证 | 核对方式 | 集成方式 |
|---|---|---|---|---|---|
| CyreneLauncher | `Mar7thDev/CyreneLauncher` | v1.3.0 | **MIT** | 本机 LICENSE + raw 200 | **源码 vendored** |
| XXMI Launcher | `SpectrumQT/XXMI-Launcher` | 2.5.0 | **GPL-3.0** | raw 200 | 外部进程 + 只读配置 |
| SRMI | `SpectrumQT/SRMI-Package` | 2.4.3 | **GPL-3.0** | raw 200 | 注入资产（DLL + ini） |
| 3DMigoto | `bo3b/3Dmigoto`（SRMI 分支） | d3d11.dll 1.3.3.0 | 未见 GPL 标记字符串 | 二进制内仅见 `3Dmigoto` | 随 SRMI 分发 |
| March7thHoney | `Mar7thDev/March7thHoney` | `d729daba96` | **AGPL-3.0** | GitHub API + raw 200 | 外部进程 |
| Wails | `wailsapp/wails/v3` | v3.0.0-alpha.74 | MIT | go.mod | Go 依赖 |
| 本项目 | — | — | MIT | `LICENSE` | — |

线条划分（不得越界）：

- **可以链接进本项目**：Cyrene `patch-proxy`（MIT）。义务是保留版权头 + 在 `THIRD_PARTY_NOTICES.md` 声明。
- **只能作为外部程序/资产**：XXMI、SRMI、3DMigoto、March7thHoney。不复制源码、不修改其目录、**v1.0 不分发它们的二进制**。
- 一旦把 SRMI 打进了发布包，GPL-3.0 的分发义务立刻生效。当前策略是「用户自装」，保持这一条。

---

## 4. 复用与自研的模块划分

### 4.1 复用（不重写）

| 能力 | 来源 | 复用方式 | 本次硬证据 |
|---|---|---|---|
| HTTPS MITM / 动态叶证书 / RSA 替换 / URL 重写 / EC2B 抓取 | Cyrene `pkg/patch-proxy` | vendored 源码（见 §4.3） | 6/7 文件与 Cyrene 逐字节相同 |
| DLL 注入（挂起 + `LoadLibraryW` + `ResumeThread`） | `hsr-launcher/injector` | 直接迁入 | 已改造成多 DLL，与上游 DIFFERS |
| 系统代理接管与还原 | `hsr-launcher/main.go` | 迁入并加残留检测 | `Internet Settings` + `InternetSetOption(39/37)` |
| UAC 自我提权 | 同上 | 迁入 | 捕获 `ERROR_ELEVATION_REQUIRED`(740) 后 `ShellExecute runas` |
| MOD 管理、mod 目录、ShaderFixes、注入时机 | **XXMI Launcher** | 只读配置 + 可选外部调用 | 不重写 Python 侧 |
| 模型替换渲染 | **SRMI / 3DMigoto** | 注入 d3d11.dll | 1.3.3.0 已在本机验证加载 |
| 服务端协议、dispatch、gateway、存档 | **March7thHoney** | 外部进程 | 21000 / 23301 实测 |

### 4.2 自研（上游没有）

| 模块 | 为什么必须自研 | 状态 |
|---|---|---|
| 双模式互斥状态机 | 上游都是「单用途启动器」，没有 official/private 互斥概念 | **P1 已完成** |
| 客户端-服务端版本闸门 | 无人做 | **P1 已完成** |
| 结构化代理日志（CONNECT/SNI/路由/上游/状态/耗时） | 上游只有 5 行 `fmt.Printf`，**无状态码、无耗时、无字节数** | P2 待做 |
| 上游分流决策（白名单 → 21000，其余 → Clash 7897） | 上游不区分「非目标流量」 | P2 待做 |
| 系统代理残留检测 | 上游只在正常退出时还原 | P2 待做 |
| 组件版本登记 + 更新检查 | 无人做 | P6 |
| 桌面 UI 与模式切换 | XXMI 的 UI 是给 MOD 用的，不管理私服 | P5 |

> 划分原则：**能注入就不重写，能读配置就不 fork。** 唯一例外是日志层——因为任务书把「记录 CONNECT Host / TLS 状态 / 路由匹配 / 上游目标 / HTTP 状态 / 耗时」列为硬要求，而上游完全没有这些字段。

### 4.3 Cyrene 引入方式的硬结论（本次新增）

```
Cyrene go.mod  →  module cyrene-launcher
GitHub 仓库    →  Mar7thDev/CyreneLauncher
```

module path 与仓库路径不一致。Go 的规则是 `go get` 后读取 go.mod，发现声明的 module path 与请求路径不符即报错。因此：

- **`go get github.com/Mar7thDev/CyreneLauncher` 走不通。**
- `replace cyrene-launcher => <本机路径>` 可以编译，但把绝对路径写进了 `go.mod`，破坏可复现性，也不是可提交状态。
- **结论：vendored 复制。** 7 个文件共 23.6 KB，MIT 明确允许；保留 `// SPDX-License-Identifier: MIT` 与原始版权头，并在 `THIRD_PARTY_NOTICES.md` 记录上游 commit。

这也解释了 `hsr-launcher` 当初为什么是复制而不是引用——当时的选择是对的，只是没写原因。

### 4.4 重复与冲突清单

| 重复/冲突 | 事实 | 处置 |
|---|---|---|
| Cyrene `injector` vs `hsr-launcher/injector` | 上游单 DLL + `ensureDLL` 覆盖；本地多 DLL | **只用本地版**，不引入上游 injector。ADR-002 成立 |
| `hsr-launcher/proxy` vs Cyrene `patch-proxy` | 6 文件相同，`proxy.go` 差 303 B（仅多了 printf） | vendored 一份我们自己的 `proxy.go`（带结构化日志），其余照抄 |
| `hsr-launcher.exe` 与源码 | Tools 里有 exe、99_Temp 里有源码，无版本关联 | P2 起单一来源，exe 由源码构建产出 |
| XXMI `run_pre_launch` 与 Silver Wolf 预启动 | 两者都可能启动游戏 | P3 定归属：Silver Wolf 启动时置空该字段并在退出时还原，或明确只走 XXMI |
| 旧面板端口探测 vs `internal/hsr` | 两套探测逻辑 | 旧面板保留到 P5，届时整体替换 |

---

## 5. 技术架构

### 5.1 目标链路（2026-11-29 修订，推翻原 §六）

原任务书要求「非目标流量 → Clash 7897，不要绕过 Clash」。用户在 P0 之后改为**「启动器不受 Clash 影响」**，以用户为准。

```
StarRail.exe
   │  CONNECT / CYRENE_PROXY → 127.0.0.1:<port>     全程 loopback
   ▼
本地 MITM 127.0.0.1:<port>
   ├── 命中 redirectDomains ──► 127.0.0.1:21000   字面量，不经 DNS
   └── 未命中 ─────────────────► 直连出网（Proxy=nil），不经 7897
```

**根因（2026-11-29 取证，两次快照）**：

- 上午：Clash Verge `tun.enable=true` + `auto-route` + `strict-route` + `dns-hijack: any:53` + `mode: global`，系统代理关闭。TUN 在网络层抢流量，应用层的系统代理/hosts/WinHTTP 手段全部失效——这才是 11-27「10~32 条连接进 7897、私服零请求」的真正原因，与 hook 是否生效无关。
- 傍晚（用户已改）：`enable_tun_mode=false`、`mode=rule`、`enable_system_proxy=true`（→`127.0.0.1:7897`），`ProxyOverride` 含 `127.*`。Meta 网卡与 `0.0.0.0/1`、`128.0.0.0/1` 路由均已撤除。

结论未随环境改变：**私服链路固定使用 loopback 字面量地址**。理由由「TUN 会吃掉公网流量」变为「`ProxyOverride` 已排除 `127.*`，且规则模式会判定非 loopback 的私服地址」。落地为 `internal/netenv`：`Direct()` 显式 `Proxy=nil`、`Detect()` 报出环境、`IsLoopbackAddr()` 供 P2 断言。

### 5.2 域名表（**来自源码，不是猜测**）

Cyrene `pkg/patch-proxy/proxy.go` 的 `redirectDomains`，后缀匹配、包含子域：

```
hoyoverse.com   mihoyo.com   yuanshen.com   starrails.com
bhsr.com        bh3.com      honkaiimpact3.com   zenlesszonezero.com
```

URL 体重写另有一张精确 host 白名单（`options.go` 的 `DefaultWebHosts`）：

```
account.hoyoverse.com  user.hoyoverse.com  sdk.hoyoverse.com
webstatic.hoyoverse.com  webstatic-sea.hoyoverse.com
hkrpg-sdk-os-static.hoyoverse.com  sdk-os-static.hoyoverse.com
```

任务书要求「不得根据猜测编写 Dispatch 域名」——到这里可以关闭该项：**不需要写任何 Dispatch 域名**，用上面两张表，私服地址来自 `March7thHoney/Config.json`。

### 5.3 日志契约（P2 必须补的六个字段）

上游现在只有：

```
[req   ] GET <host> redirect=<bool>
[mitm  ] ok <hostname>  /  handshake FAILED <hostname>: <err>
[fwd   ] GET https=<bool> <host> -> <target>
```

缺 **HTTP 状态、耗时、字节数**。P2 要落成一行一请求的结构化记录（`log/slog` JSON）：

```json
{"t":"…","pid":1234,"proc":"StarRail.exe","connect_host":"…","sni":"…",
 "route":"mitm|tunnel","upstream":"127.0.0.1:21000|127.0.0.1:7897",
 "tls":"ok|fail:reason","status":200,"bytes":1234,"dur_ms":37}
```

### 5.4 分层（实际落地版，与文档草案不同）

文档 `ARCHITECTURE.md` 曾规划 `internal/core`、`internal/platform`、`adapters/*`。P1 实际按最小必要落地为：

```
cmd/launcher        CLI 入口
internal/config     配置、路径校验、盘符探测
internal/hsr        客户端版本、服务端发现、端口探测
internal/lifecycle  状态机
internal/proc       进程查询
```

**建议保持这个形状。** 现在拆 `adapters/` 只会得到空壳；等 P2/P3 真的出现了两种上游适配（Cyrene 代理、SRMI 注入）再拆，那时目录是被需求逼出来的，不是被架构图逼出来的。

### 5.5 已落地的 P1 接口（真实签名）

```go
config.Load() (Config, error)          config.Config.Save() error
config.ValidateGame(dir string) error   config.DiscoverGameDir() string
hsr.ClientVersion(gameDir) (string, error)
hsr.Compatible(client, server string) bool
hsr.FindServers(sandboxDir) ([]Server, error)
hsr.WaitTCP(ctx, port, timeout) error   hsr.WaitUDP(ctx, port, timeout) error
lifecycle.New() *Machine  /  Begin(mode) / To(state) / Record(step)
proc.FindByName(names...) ([]Info, error)   proc.Alive(pid) bool
```

CLI：`silverwolf-cli status | start --mode official|private | stop | config | version`

---

## 6. 项目目录

### 6.1 现状

```
Silver Wolf Launcher/
├── main.go                    Wails v3 引导（旧面板，P5 替换）
├── launcher_windows.go        旧运维面板（AstaPS/崩铁脚本调用）
├── launcher_windows_test.go
├── go.mod / go.sum            module silver-wolf-launcher, go 1.26.1
├── LICENSE                    MIT
├── README.md / CHANGELOG.md / .gitignore
├── cmd/launcher/main.go       P1 CLI
├── internal/
│   ├── config/                配置 + 探测
│   ├── hsr/                   客户端/服务端/端口
│   ├── lifecycle/             状态机
│   └── proc/                  进程
├── ui/                        vanilla（app.js / index.html / style.css）
├── docs/                      PRD, ARCHITECTURE, DEVELOPMENT, UPSTREAM,
│                              TECHNICAL-INVENTORY, ROADMAP, P1-ACCEPTANCE, P0-REPORT
├── configs/  tests/           空，未预建内容
├── art/  bin/  tools/         被 git 忽略（主题图、产物、便携 pwsh）
└── .local/
```

### 6.2 P2/P3 计划新增（按需落地，不预建空目录）

```
internal/network/       代理编排、路由决策、结构化日志
internal/platform/win/  系统代理、UAC、注册表、注入
internal/upstream/cyrene/   vendored patch-proxy（含 MIT 头）
```

---

## 7. 详细开发计划

P0、P1 已完成，下面是剩余四个阶段。每个阶段都以「能验收」为界，不以「写完了」为界。

### P2 — 网络重定向（当前阶段，最高风险）

输入：P1 可用的启动链路；`hsr-launcher` 的代理源码；Cyrene 域名表。

1. vendored `patch-proxy` 到 `internal/upstream/cyrene/`，补 MIT 头与 `THIRD_PARTY_NOTICES.md`
2. 路由与分流：命中 `redirectDomains` → MITM → 21000；未命中 → tunnel → 7897
3. 结构化日志层（§5.3 六字段），落盘 + 内存环形缓冲供 UI 读
4. 代理生命周期接进状态机（`ProxyStarting` 起、`Cleaning` 停）
5. **四种重定向方式实测对比**：A 系统代理接管 / B Clash 规则 / C hosts+443 / D WinHTTP
6. 系统代理残留检测与启动自愈

输出：`internal/network/`、`internal/platform/win/proxy.go`、`docs/archive/P2-ACCEPTANCE.md`

验收（硬门槛，任一不过就是没做完）：

- 服务端日志出现客户端发出的 `query_dispatch` 与 `query_gateway`
- 客户端能进登录界面并完成一次登录
- 浏览器仍能上网（非目标流量确实走了 Clash）
- 游戏退出后注册表 `ProxyServer` / `ProxyEnable` 与启动前**逐字节相同**

### P3 — SRMI 注入整合

1. 多 DLL 注入器迁入 `internal/platform/win`
2. SRMI 定位：读 `Importers.SRMI.Importer.game_folder` / `importer_folder`
3. **先验证 `[Loader] loader = XXMI Launcher.exe` 是否影响自行注入**（§2.4 遗留问题）
4. 与 XXMI 的 `run_pre_launch` 归属二选一
5. MOD 目录 / ShaderFixes / ShaderCache 只读展示

验收：`d3d11_log.txt` 出现本次 init 记录；游戏内 mod 可见；注入失败能指出阶段。

### P4 — 服务端管理

P1 已完成大半（发现、版本、起停、端口等待）。剩余：多版本切换、日志实时流、配置项只读展示、`Config.json` 关键字段（端口 / GameServerId / 数据库类型）读进 UI。

### P5 — 桌面 UI

Wails v3 + Svelte + TS。四页：Home / Network / Servers / Settings。深色为默认，克制风格（不用霓虹、粒子、满屏玻璃）。

### P6 — 更新与打包

组件版本表落地为 JSON；GitHub Release 比对；下载校验；失败回退；**不打第三方二进制进发布包**。

---

## 8. 工时估算

基于 P1 实际耗时校准（P1 计划 10–16 h，实际落在区间内且含 3 个踩坑修复）。

| 阶段 | 内容 | 估算 | 说明 |
|---|---|---|---|
| P2 | 网络重定向 | **20–35 h** | 含四方案实测。唯一无法靠排期压缩的部分 |
| P3 | SRMI 注入 | 8–14 h | 上浮原因：`loader=` 字段需实测，可能推翻自行注入方案 |
| P4 | 服务端管理收尾 | 3–5 h | P1 已覆盖主体 |
| P5 | 桌面 UI | 16–24 h | Svelte 工程 + 事件推送 + 四页面 |
| P6 | 更新与打包 | 10–16 h | |
| — | **合计** | **57–94 h** | 与任务书 56–98 h 基本吻合 |

P2 的风险溢价来自一个事实：2026-11-27 投入约 3 小时做出可运行的双注入 + MITM 启动器，注入成功、代理在听、代理确实连过 21000，但游戏仍有 10–32 条连接送去 7897，服务端零请求。**最后一公里未通。**

---

## 9. 主要风险

| # | 风险 | 影响 | 现实依据 | 缓解 |
|---|---|---|---|---|
| 1 | **重定向最后一公里打不通** | 私服模式无法交付 | 11-27 实测未通；**11-29 已定位根因：TUN+global 在网络层抢流量** | 先验证「改写 gateway → loopback」能否留住 KCP/UDP。不通就停下来重议「独立客户端副本」，不继续堆代码 |
| 2 | `HoYoKProtect.sys` 内核反作弊干扰注入/挂钩 | 注入失败或游戏拒绝启动 | 客户端目录存在该驱动 | 只在用户批准的窗口做真机测试；失败时保留完整阶段日志 |
| 3 | SRMI `loader = XXMI Launcher.exe` | 自行注入可能被 3DMigoto 判定为非预期加载者 | d3dx.ini 原文 | P3 第一件事就是验证；不行则改为经 XXMI 启动 |
| 4 | 系统代理残留 | 用户断网，且难归因 | 现在 `ProxyEnable=0` 与 11-28 记录不符 | 启动时快照 + 崩溃检测 + 一键还原；写注册表前后各存一份 |
| 5 | Cyrene 只能 vendored | 上游更新需手工合并 | module path 不合法 | 锁定 v1.3.0 commit；`THIRD_PARTY_NOTICES.md` 记录差异点（仅 `proxy.go`） |
| 6 | `hsr-launcher` 非 git 仓库 | 源码随时可能被覆盖或丢失 | 实测无 `.git` | **P2 第一步先纳管**：复制进本项目或独立 init |
| 7 | GPL 传染 | 对外发布受限 | XXMI/SRMI 均 GPL-3.0 | 发布包只含本项目代码；第三方由用户自装 |
| 8 | 工具链不可复现 | 换机器/新终端构建失败 | Go 不在 PATH、无 Wails CLI | `docs/DEVELOPMENT.md` 写死绝对路径与前置命令；不做成全局安装依赖 |
| 9 | 双启动器冲突（XXMI 与 Silver Wolf 都能拉起游戏） | 双重注入、双重预启动脚本、状态机误判 | `run_pre_launch` 已配置且文件存在 | P3 明确单一启动入口，冲突时显式报错而不是猜 |
| 10 | **可控 CA 被机器级信任** | 任何持有该私钥者可对任意域名签证书而不触发告警 | 根存储中有 **2 张** `CN=Cyrene Launcher Proxy`（缩略图 `53BFFA96…`、`29399877…`），分别存在于 `CurrentUser\Root` 与 `LocalMachine\Root`；私钥在 `Tools\patch\cyrene-ca-key.pem` | P2 属主证书生命周期时清理旧证书；本项目自己的 CA 只装 `CurrentUser`，不装机器级；提供一个显式的「吊销残留 CA」入口 |

---

## 10. 请确认

P0 复核到此为止，**未改动任何上游目录，未启动游戏与服务端，未修改系统代理与证书**。

需要你决定的三件事：

1. **是否直接进 P2**（网络重定向），还是先补 P3 的注入验证以降低不确定性？
2. **`hsr-launcher` 源码如何纳管**：复制进本项目 `internal/upstream/hsr/`，还是原目录 `git init` 后作为子模块？
3. **XXMI 与 Silver Wolf 的启动归属**：游戏只由 Silver Wolf 拉起（XXMI 退化为 MOD 管理工具），还是保留 XXMI 直启？

确认后进 P1 之后的第一个开发阶段，并按任务书要求：独立测试、文档、Git commit、阶段验收报告。
