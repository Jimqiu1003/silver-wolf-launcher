# 银狼 · Silver Wolf Launcher

Windows 上的《崩坏：星穹铁道》本地私服启动管理器。**一条命令**完成：服务端、本地 MITM 代理、DLL 注入、游戏启动，退出时自动收尾。

官方服与私服共用同一份官方客户端，不复制客户端、不修改游戏文件、不分发游戏素材。

---

## 状态

| 阶段 | 内容 | 状态 |
|---|---|---|
| P0 | 资产与技术盘点 | ✅ 完成 |
| P1 | 启动引擎（CLI、状态机、版本闸门、服务端起停） | ✅ 完成 |
| **P2** | **网络重定向（一条命令跑通登录）** | ✅ **完成，真机验证** |
| **P3** | **SRMI / 3DMigoto 模型注入** | ✅ **完成，注入已验证** |
| **P4** | **服务端管理（多版本切换、日志流、端口守卫）** | ✅ **完成** |
| **P5** | **桌面 UI（Wails v3 + Svelte，四页面）** | ✅ **完成** |
| **R1–R5** | **稳定性整改（会话/身份/网络/注入证书/工程）** | ✅ **完成 0.7.0** |
| **P6** | **更新与打包（GitHub Releases、Ed25519 签名清单、安装包）** | ✅ **完成 0.9.10** |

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

需要 Windows + Go 1.26 或更高。界面还需要 Node 18+。

```powershell
git clone https://github.com/Jimqiu1003/silver-wolf-launcher.git
cd silver-wolf-launcher

# 命令行
go build -trimpath -o .\bin\silverwolf-cli.exe .\cmd\launcher

# 桌面界面（前端要先构建）
cd frontend; npm install; npm run build; cd ..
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
pwsh -File .\scripts\installer\test-installer.ps1   # 装/升/卸 实机验收
```

`dist\` 下四个产物：

| 文件 | 用途 |
|---|---|
| `SilverWolfLauncher-<ver>-win-x64-setup.exe` | Windows 安装包 |
| `SilverWolfLauncher-<ver>-win-x64.zip` | 便携包（解压即用） |
| `checksums.txt` | 更新器契约：ZIP 的 SHA-256 |
| `installer-checksums.txt` | 安装包的 SHA-256（独立清单） |

安装包细节、权限边界、升级/卸载行为见 [docs/0.9.6/INSTALLER.md](docs/0.9.6/INSTALLER.md)。

发布包含桌面端、LICENSE、`THIRD_PARTY_NOTICES.md`、README 与 `checksums.txt`。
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
2. **不读写 Clash 的配置，不跟随系统代理。** 本项目自己的出网显式 `Proxy: nil`（`internal/netenv`），否则 Go 的 `ProxyFromEnvironment` 会读 `HTTP_PROXY`，而私服链路恰好会设它，形成自我代理环。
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

---

## 目录

```
cmd/launcher/              CLI 入口
internal/
  config/                  配置、盘符探测、路径校验
  hsr/                     客户端版本、服务端发现、端口探测、优雅停止
  lifecycle/               会话状态机
  proc/                    进程查询
  netenv/                  网络环境取证 + 无代理出网
  session/                 私服会话编排（服务端→代理→注入→等待→收尾）
  platform/win/            多 DLL 注入、UAC 自提权
  upstream/cyrene/         vendored Cyrene patch-proxy（MIT，见 THIRD_PARTY_NOTICES.md）
docs/                      设计与验收文档
main.go, launcher_windows.go, ui/   P0 时期的旧 Wails 面板，P5 会替换
```

---

## 文档

| 文档 | 内容 |
|---|---|
| [COMPLIANCE](docs/COMPLIANCE.md) | **任务书逐条对照、偏差与缺口、完成度** |
| [P0-REPORT](docs/P0-REPORT.md) | 环境、资产、许可证、复用划分、工时、风险 |
| [ARCHITECTURE](docs/ARCHITECTURE.md) | 分层、ADR、状态机、网络设计 |
| [TECHNICAL-INVENTORY](docs/TECHNICAL-INVENTORY.md) | 上游能力边界与可复用资产 |
| [UPSTREAM](docs/UPSTREAM.md) | 上游版本锁定与许可证义务 |
| [P2-PROBE](docs/P2-PROBE.md) | 可行性探针：被证伪的假设 |
| [P2-VERIFICATION](docs/P2-VERIFICATION.md) | 真机验证：完整登录证据链 |
| [P2-ACCEPTANCE](docs/P2-ACCEPTANCE.md) | P2 验收报告 |
| [ROADMAP](docs/ROADMAP.md) | 阶段计划与工时 |
| [CHANGELOG](CHANGELOG.md) | 变更记录 |

---

## 许可证

本项目自身代码：[MIT](LICENSE)。

vendored 的 Cyrene `pkg/patch-proxy` 同样为 MIT（`Copyright (c) 2025 Firefly Shelter`），修改点与义务见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

XXMI / SRMI / 3DMigoto（GPL-3.0）与 March7thHoney（AGPL-3.0）**不作为源码或二进制随本项目分发**，只在运行时按用户配置的外部路径调用。发布包不包含它们的任何文件。

游戏客户端、游戏素材、服务端程序均不在本仓库内，也不由本项目分发。



