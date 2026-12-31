# 银狼 · Silver Wolf Launcher

Windows 上的本地私服启动管理器，支持《崩坏：星穹铁道》《鸣潮》《原神》和《绝区零》。

崩铁沿用共享客户端。其他游戏在 GameLab 中管理，未找到配套私服入口时仍可单独管理本机服务端。安装包不包含游戏素材、存档或第三方服务。

---

## 桌面端 0.15.1

打开 `SilverWolf.exe` 时，Windows 会按系统策略请求管理员权限。请确认运行的是你信任的副本。安装器仍按当前用户安装，查看命令行状态无需提权。银狼不会调整系统 UAC 策略或关闭系统代理。

**海报**　总览右下角的箭头可切换已放入本机的海报。「更换封面」里可单独调整总览和游戏库的取景位置，切图不会删除自定义图片。图库不随安装包分发，目录约定见 [本机图库](docs/game-lab.md#本机图库)。

**自检**　崩铁的「服务端 → 测试服务端」会校验所选版本，临时启动本机服务端，检查端口和调度接口后正常停服。该操作不打开游戏、不更改代理。其他游戏可直接在服务端页启动、查看日志和停止。

**设置**　在「通用」选择检测到游戏后保留窗口、最小化或关闭银狼。在「启动器」调整 90% 到 120% 的缩放和深色主题。在当前组件页核对银狼、XXMI、组件和 MOD 目录。「高级 · 诊断」分别显示 Windows 系统代理和隧道网卡的状态。崩铁的目录、端口和 SRMI 开关位于「路径与端口」。

**MOD**　选择游戏后打开「MOD」，搜索名称、角色、标签或作者。点击名称查看本地预览、配置快捷键和备注。「方案」保存启停组合，「导入 MOD」支持文件夹和 ZIP。绝区零会自动读取已有的 [ZZZ Mod Hub](https://github.com/The-Sea-Man/ZZZ-Mod-Hub) 角色分组，无需启动第三方管理器。详见 [MOD 管理和设置](docs/game-lab.md#本地-mod-库)。

**原神、绝区零、鸣潮**　在游戏库选中游戏，在总览核对本地版本和 MOD 预设。「启动游戏」先准备配套服务端。单独进入「服务端」可以查看日志、读取存档或正常停服。原神 7.2 和绝区零 3.5.1 测试版保留本地版本，启动时不要求更新客户端。详见 [GameLab 接入与验证](docs/game-lab.md)。下列配置档和启动诊断针对崩铁。

**首次配置**　总览点「开始配置」。在「设置 → 路径与端口」中点「查找本地资源」，检查常用安装位置、服务端版本和端口。自动发现只填写草稿，保存后生效。未找到的路径可以手动选择。

**配置档**　先保存设置并调整 MOD，进入「配置档」新建快照。先为当前环境留一份，再切换到其他环境。「查看环境」列出路径和已启用的 MOD，点「切换配置」后再确认应用。修改当前配置后可点「恢复快照」。旧版仅有名称的档案不含可恢复数据，请另建快照。

快照不复制客户端、服务端、MOD 文件或存档。启用 MOD 时记录一级目录开关，应用时通过已有的 DISABLED 目录命名规则恢复。MOD 清单增减、名称冲突或已记录的客户端版本变更时，先核对文件再新建快照。切换前请退出游戏，若要换服务端请先停止原服务端。

**启动诊断**　「设置 → 高级 · 诊断」列出近期最多六次有阶段记录的启动，显示最后观察到的阶段和下一步建议。旧日志没有对应记录时跳过。

启动前总览会对比当前系统代理与上次成功握手时的状态。诊断页把实时开关与启动时快照分开展示。系统代理例外影响当前用户下遵循该设置的应用，启动器只读检查，不会改动例外或 Clash 规则。

「客户端运行中」只代表游戏已打开。总览显示当前连接阶段，游戏正常退出后显示最近一次结果。按 Ctrl+K 搜索“日志”或进入「设置 → 高级 · 诊断」，在「网络诊断」查看对照摘要。启动器不会替你切换系统代理。

### 保留代理时核对连接

保留系统代理、Clash 的现有节点、规则和 TUN 设置。Windows 系统代理开关和隧道网卡是两项独立的观察结果，不能据此判断某个游戏连接的实际去向。

1. 在总览核对客户端、服务端版本和本机端口，记下服务端是否已启动、是否启用 MOD。
2. 启动私服后，记录 90 秒内最后到达的阶段、时间和界面提示。如果出现官方登录、扫码或无法辨认的登录页，请退出，不要输入正式账号。
3. 游戏正常退出后，在「设置 → 高级 · 诊断」核对「上次私服」的时间，复制对照摘要到本机。复查时只调整一项游戏配置，保留网络环境。摘要没有更新时，先检查启动错误和日志路径。

waiting / delayed 表示尚未确认客户端收到本地分发响应。dispatch、login、gateway、handshake 分别表示观察到分发响应、本地登录、网关请求和握手开始。confirmed 表示服务端记录了本机同一端点的握手与密钥交换，能否进入场景仍要看画面。unknown 表示日志不可用，offline 表示服务端已退出。日志格式不同或独立启动的服务端没有写入预期日志时，可能无法确认。代理端口采样只观察本机 IPv4 回环连接，未观察到也可能是采样遗漏。

### 其他操作

打开总览查看当前游戏、启动条件和进程状态。遇到目录或端口问题，点提示右侧的按钮可直接定位到设置。选择路径、核对端口后点保存。未保存的草稿仅保留在当前窗口中，关闭程序前请先保存。

**Ctrl+K** 可以搜索页面、游戏与设置项。输入“日志”打开诊断，输入“端口”定位到端口设置。用方向键选择，Enter 打开，Esc 关闭。搜索只在本地运行，不会启动游戏。

点总览右上角的“更换封面”可分别设置总览图和游戏库卡片。图片上限为 2 MiB。

## 历史里程碑

下表记录早期版本的验收结果。当前开发入口和测试范围见[开发指南](docs/DEVELOPMENT.md)，各版本的功能变化见[变更记录](CHANGELOG.md)。

| 阶段 | 内容 | 状态 |
|---|---|---|
| P0 | 资产与技术盘点 | ✅ 完成 |
| P1 | 启动引擎（CLI、状态机、版本闸门、服务端起停） | ✅ 完成 |
| **P2** | **本地连接** | 历史版本曾验证登录，当前环境复现未确认握手，正在定位 |
| **P3** | **SRMI / 3DMigoto 模型注入** | ✅ **完成，注入已验证** |
| **P4** | **服务端管理（多版本切换、日志流、端口守卫）** | ✅ **完成** |
| **P5** | **桌面 UI（Wails v3 + Svelte，四页面）** | ✅ **完成** |
| **R1–R5** | **稳定性整改（会话/身份/网络/注入证书/工程）** | ✅ **完成 0.7.0** |
| **P6** | **更新与打包（GitHub Releases、Ed25519 签名清单、安装包）** | ✅ **完成 0.9.11** |

实测（2026-11-29，Clash 开着 TUN，全程未改动它、也未改系统代理）：

```
20:47:41 服务端已启动
20:47:42 代理监听 127.0.0.1:53808 → http://127.0.0.1:21000
20:47:43 游戏已启动（注入 CyreneHook.dll）
20:48:06 [DispatchServer] query_dispatch
20:48:08 [ComboLoginV2]    Combo login validated. uid=10002
20:48:09 [GatewayServer]   query_gateway
20:48:33 游戏已退出，代理已停止。统计：redirect 49 / tunnel 5
```

---

## 快速开始

使用 Windows x64、Go 1.26.1 或更高版本及 Node.js 20+。从仓库根目录执行，完整流程见[开发指南](docs/DEVELOPMENT.md)。

```powershell
git clone https://github.com/Jimqiu1003/silver-wolf-launcher.git
cd silver-wolf-launcher

# 命令行
go build -trimpath -o .\bin\silverwolf-cli.exe .\cmd\launcher

# 桌面界面（前端要先构建）
npm --prefix frontend ci
npm --prefix frontend run build
go build -tags production -trimpath -ldflags '-H=windowsgui' -o .\bin\SilverWolf.exe .

.\bin\silverwolf-cli.exe status              # 客户端/服务端/证书/DLL/网络环境
.\bin\silverwolf-cli.exe server list         # 列服务端版本（server use <版本> 切换）
.\bin\silverwolf-cli.exe start --mode private
.\bin\silverwolf-cli.exe logs -f             # 跟随服务端输出
.\bin\silverwolf-cli.exe stop                # 收尾服务端
```

不构建前端时 `go build` 仍能通过，界面会显示「前端尚未构建」的提示页——CLI 不受影响。

### 一键构建与打包

```powershell
pwsh -File .\build.ps1                              # 前端 + CLI + 桌面端
pwsh -File .\scripts\package.ps1                    # ZIP + Windows 安装包
pwsh -File .\scripts\installer\test-installer.ps1 -CheckOnly  # 只读检查验收环境
# 在干净的 Windows 测试用户下省略 -CheckOnly，执行安装、升级、卸载和窗口测试。
```

`dist\` 下四个产物：

| 文件 | 用途 |
|---|---|
| `SilverWolfLauncher-<ver>-win-x64-setup.exe` | Windows 安装包 |
| `SilverWolfLauncher-<ver>-win-x64.zip` | 便携包（解压即用） |
| `checksums.txt` | 更新器契约：ZIP 的 SHA-256 |
| `installer-checksums.txt` | 安装包的 SHA-256（独立清单） |

安装包细节、权限边界、升级/卸载行为见 [docs/0.9.6/INSTALLER.md](docs/0.9.6/INSTALLER.md)。

便携包包含桌面端、LICENSE、`THIRD_PARTY_NOTICES.md`、README 与包内清单 `MANIFEST.txt`。两份下载校验文件放在包外。
**不含** XXMI / SRMI / 3DMigoto / 服务端——那些是外部程序，由各自主渠道分发。

`start --mode private` 会依次完成：

```
版本闸门 → 起服务端 → 等 TCP 21000 + UDP 23301
        → 起本地 MITM 代理 → 注入 CyreneHook.dll
        → 启动 StarRail.exe → 等游戏退出 → 停代理并打印统计
```

需要管理员权限（客户端清单强制），未提权时会自动用 UAC 重新拉起自己。

路径会自动在盘符间探测，也可以显式指定：

```powershell
.\bin\silverwolf-cli.exe config --game "D:\...\Star Rail Game" `
                               --server "D:\...\March7thHoney-4.7.0" `
                               --ca "D:\...\Tools\patch" `
                               --hook "D:\...\Tools\dlls\CyreneHook.dll" --save
```

---

## 三条设计约束

实现过程中最贵的教训，都固定在代码里了：

1. **整条私服链路只用 `127.0.0.1` 字面量地址。** 本机 Clash 曾同时开着 TUN + `mode: global` + `dns-hijack: any:53`，网络层抓包，改系统代理 / hosts / WinHTTP 全部无效。loopback 是唯一确定不受影响的通道，而且不随用户切换 Clash 模式失效。
2. **不读写 Clash 的配置，不跟随环境代理。** 私服链路与本地探测显式 `Proxy: nil`（`internal/netenv`），否则 Go 的 `ProxyFromEnvironment` 会读 `HTTP_PROXY`，而私服链路恰好会设它，形成自我代理环。唯一例外是 GitHub 更新下载：先直连，传输层失败且用户启用了 Windows 系统代理时，仅 `github.com` / `*.githubusercontent.com` 的资产请求改用系统代理，`api.github.com` 元数据请求始终直连（见下文「服务端更新」）。
3. **不写机器级证书信任。** 代理根 CA 只装 `CurrentUser` 根存储。上游 Cyrene 是先试机器级再退用户级，那会在全体用户范围信任一张私钥就在磁盘上的 CA。

配套的可观测性：每条请求落一行 JSONL，覆盖 Host / SNI / 路由判定 / 上游目标 / TLS 状态 / HTTP 状态 / 字节数 / 耗时。

```
%AppData%\SilverWolfLauncher\logs\proxy-YYYYMMDD.jsonl    请求级
%AppData%\SilverWolfLauncher\logs\session-*.log           会话级
```

---

## 自更新与签名

发布渠道只有一条：**GitHub Releases**。客户端检查版本、下载 ZIP、校验、替换、回滚。

两件事分开做，不合并：

| 检查 | 依据 | 证明什么 |
|---|---|---|
| `checksums.txt` 摘要比对 | 与 ZIP 同源 | 完整性 |
| `manifest.json` + `manifest.sig` | 内置 Ed25519 公钥 | 真实性 |
| 会话空闲 + 跨进程锁 + 下载记录 `signed` | 后端闸门 | 授权 |

公钥编译在二进制里（`internal/update/signature.go`），私钥只在发布机与 GitHub Actions
secret `SW_ED25519_PRIVATE_KEY` 中，不进仓库、不进产物。签名不符、清单缺失、摘要或大小
对不上、版本不一致——全部拒绝下载，没有「跳过校验」开关。

Authenticode 暂不购买证书，也不生成自签证书冒充发布者；安装包首次运行会有 SmartScreen
提示，用 `checksums.txt` / `installer-checksums.txt` 核对即可。

威胁模型、密钥保管、轮换步骤与已知剩余风险见 [docs/UPDATE-TRUST.md](docs/UPDATE-TRUST.md)。

### 服务端更新（March7thHoney）

「服务端」页可以检查并更新上游 **正式服** 构建：

- 上游通道：`Mar7thDev/March7thHoney` 的 `prod-*` 发布（如 `prod-4.8.0`）。上游把 `prod-*` 标成 prerelease，因此不能取 `/releases/latest`，而是枚举 releases 选版本号最高的 `prod-*`。
- 取件：`win-x64.zip` 下载到 `%AppData%\SilverWolfLauncher\server-updates`；按 GitHub API 返回的资产大小与 `digest`（SHA-256）校验，不符就删除半成品并报错。
- 安装：解压到服务端目录旁的 `March7thHoney-<版本>`。先解压到同目录临时目录，确认包含 `March7thHoney.exe` 后再改名；拒绝路径穿越、符号链接与超限包。目标目录已存在时不覆盖，只切换配置。
- 切换：写入配置并记入活动历史；旧版本目录保留，可随时在「服务端」页切回。会话进行中、服务端或游戏运行中会拒绝安装 / 切换。
- 真实性边界：上游没有 Ed25519 签名清单，摘要与资产同源于 GitHub API（HTTPS），只能证明与 GitHub 登记内容一致；信任边界是 GitHub 仓库与账号。

更新下载（启动器自更新与服务端更新共用）不读取 `HTTP_PROXY` / `HTTPS_PROXY`，优先直连；直连传输层失败（连不上、握手超时、半途断开）且当前用户启用了 Windows 系统代理时，再改用系统代理下载 `github.com` / `*.githubusercontent.com` 资产。`api.github.com` 元数据请求始终直连。

---

## 目录

```
main.go                    Wails 桌面入口
cmd/launcher/              CLI 入口
frontend/src/              Svelte 界面、视图逻辑和测试
internal/
  app/                     桌面接口与操作编排
  core/, adapters/         游戏能力与适配器注册
  gamelab/                 鸣潮、原神、绝区零的版本选择和服务管理
  mods/, xxmi/             本地 MOD 库与导入器预设
  update/, version/        更新校验与应用版本
  config/                  配置、盘符探测、路径校验
  hsr/                     客户端版本、服务端发现、端口探测、优雅停止
  lifecycle/               会话状态机
  proc/                    进程查询
  netenv/                  网络环境取证 + 无代理出网
  session/                 私服会话编排（服务端→代理→注入→等待→收尾）
  platform/win/            多 DLL 注入、UAC 自提权
  upstream/cyrene/         vendored Cyrene patch-proxy（MIT，见 THIRD_PARTY_NOTICES.md）
docs/                      设计与验收文档
network/                   Rust 参考实现，供本地对照测试
scripts/                   打包、安装器和发布校验
```

---

## 文档

| 文档 | 内容 |
|---|---|
| [开发指南](docs/DEVELOPMENT.md) | 构建、测试和后续迭代入口 |
| [GameLab](docs/game-lab.md) | 各游戏的本地布局、启动与 MOD 管理 |
| [更新信任模型](docs/UPDATE-TRUST.md) | 更新签名、完整性与回滚 |
| [COMPLIANCE](docs/COMPLIANCE.md) | **任务书逐条对照、偏差与缺口、完成度** |
| [P0-REPORT](docs/archive/P0-REPORT.md) | 环境、资产、许可证、复用划分、工时、风险 |
| [ARCHITECTURE](docs/ARCHITECTURE.md) | 分层、ADR、状态机、网络设计 |
| [TECHNICAL-INVENTORY](docs/TECHNICAL-INVENTORY.md) | 上游能力边界与可复用资产 |
| [UPSTREAM](docs/UPSTREAM.md) | 上游版本锁定与许可证义务 |
| [P2-PROBE](docs/archive/P2-PROBE.md) | 可行性探针：被证伪的假设 |
| [P2-VERIFICATION](docs/archive/P2-VERIFICATION.md) | 真机验证：完整登录证据链 |
| [P2-ACCEPTANCE](docs/archive/P2-ACCEPTANCE.md) | P2 验收报告 |
| [ROADMAP](docs/ROADMAP.md) | 阶段计划与工时 |
| [CHANGELOG](CHANGELOG.md) | 变更记录 |

---

## 许可证

本项目自身代码：[MIT](LICENSE)。

vendored 的 Cyrene `pkg/patch-proxy` 同样为 MIT（`Copyright (c) 2025 Firefly Shelter`），修改点与义务见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

XXMI / SRMI / 3DMigoto（GPL-3.0）与 March7thHoney（AGPL-3.0）**不作为源码或二进制随本项目分发**，只在运行时按用户配置的外部路径调用。发布包不包含它们的任何文件。

游戏客户端、游戏素材、服务端程序均不在本仓库内，也不由本项目分发。



