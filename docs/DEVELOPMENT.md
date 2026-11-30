# Silver Wolf Launcher — 开发指南

日期：2026-11-29（P2 完成后更新）
适用：P3 及以后

---

## 1. 环境

### 1.1 Go

本机 Go 是便携安装，**不在 PATH**，新终端必须先设：

```powershell
$env:GOROOT = 'D:\99_Temp\go\sdk\go'
$env:PATH   = "$env:GOROOT\bin;$env:PATH"
```

其余走默认即可（`GOPATH=C:\Users\Jim\go`，`GOMODCACHE` 同处，`GOPROXY=proxy.golang.org,direct` 已验证可达）。
`go.mod` 声明 `go 1.26.1`，本机实测 `go1.27.4 windows/amd64`，兼容。

首次构建会拉 Wails v3 依赖（约 30 个模块），之后走本地缓存。

### 1.2 其他工具

| 工具 | 版本 | 用途 |
|---|---|---|
| Node / npm / pnpm | 24.22.1 / 11.19.1 / 12.11.2 | P5 迁 Svelte 后才需要 |
| WebView2 Runtime | 158.0.4370.45 | 旧 Wails 面板与未来 UI 的前提 |
| Wails CLI | **未安装** | CLI 构建不需要它 |
| MSVC / gcc | **未安装** | `CGO_ENABLED=0`，不影响构建 |

---

## 2. 构建

### 2.0 用构建脚本（推荐）

```powershell
pwsh -ExecutionPolicy Bypass -File .\build.ps1
```

一次产出 `bin\silverwolf-cli.exe` 与 `bin\SilverWolf.exe`。前端依赖装过就顺带构建前端。
脚本处理了两件手敲命令容易漏的事：便携版 Go 不在 PATH 时自动补，以及下面的 Defender 问题。

### 2.1 CLI

```powershell
go build -trimpath -o .\bin\silverwolf-cli.exe .\cmd\launcher
```

### 2.2 桌面界面

前端必须先构建，产物由 `//go:embed all:frontend/dist` 嵌入：

```powershell
cd frontend
npm install
npm run build      # 产出 frontend/dist
cd ..
go build -tags production -trimpath -ldflags '-H=windowsgui' -o .\bin\SilverWolf.exe .
```

`frontend/dist/` 除 `.gitkeep` 外都被 gitignore。没构建前端时 `go build` 仍能通过，
运行时显示「前端尚未构建」提示页。

`npm run dev` 不能独立预览界面：`/wails/runtime.js` 只在 WebView 内存在（构建时已 `external` 掉）。

### 2.2.1 Windows Defender 会删除桌面端（必读）

`SilverWolf.exe` 含 DLL 注入实现（`VirtualAllocEx` → `WriteProcessMemory` →
`CreateRemoteThread`），Defender 的行为启发式会判为
`Behavior:Win32/DefenseEvasion.A!ml` 并隔离。**连链接阶段在 `%TEMP%` 里的临时产物也会被删**，
报错形如：

```
go build ...: open C:\Users\...\Temp\go-build...\a.out.exe:
Operation did not complete successfully because the file contains a virus
```

必须同时满足两件事，缺一不可：

1. **输出目录在排除列表里**
   ```powershell
   Add-MpPreference -ExclusionPath 'D:\01_MyProjects'   # 需管理员
   ```
2. **构建临时目录也在排除区内** —— 用 `GOTMPDIR` 指到项目内
   ```powershell
   $env:GOTMPDIR = '<repo>\.local\tmp'
   ```

只做 1 不做 2，构建仍然失败。`build.ps1` 已把第 2 条固化。

被删后不必从隔离区恢复，重新构建即可（源码不受影响）。另外，覆盖正在运行的 exe 时
Windows 会把旧映像重命名为 `SilverWolf.exe~` 并锁住——先关掉程序再构建。

### 2.3 旧 Wails 面板

已删除（P5）。旧命令 `go build -tags production -ldflags '-H=windowsgui' -o bin\SilverWolf.exe .`
现在构建的是新界面。

---

## 2.4 发布包

```powershell
pwsh -File .\scripts\package.ps1            # 含构建
pwsh -File .\scripts\package.ps1 -SkipBuild # 复用 bin/
```

产物 `dist\SilverWolfLauncher-<ver>-win-x64.zip`，内含：

```
SilverWolf.exe
LICENSE
THIRD_PARTY_NOTICES.md
README.md
checksums.txt        ← 每个文件的 sha256
```

三条约定：

1. **不打第三方二进制**。XXMI / SRMI / 3DMigoto / March7thHoney 都是外部程序。
2. **版本号只从 `internal/version` 读**，不在脚本里另写一份。
3. **checksums.txt 是自更新的校验依据**，发布时必须一并上传；缺失会被拒绝下载替换。

---

## 3. 测试

### 3.1 后端

```powershell
go test ./...
```

Windows 专属用例需要真实环境，其中两个用环境变量开启：

| 变量 | 用途 |
|---|---|
| `SW_CA_DIR` | 用真实证书目录跑 `TestLoadRealCA` / `TestDiagnoseRealCA` |

### 3.2 前端

```powershell
cd frontend
npm test          # vitest，纯函数单测
npm run check     # svelte-check 类型检查
```

前端测试只覆盖 `src/lib/session.ts` 这类纯函数（会话判定与展示映射）。
组件渲染与 Wails 绑定调用不在覆盖范围内——那需要 jsdom 与 `/wails/runtime.js` 的 mock。

### 3.3 CI

`.github/workflows/ci.yml`，Windows runner，顺序是：

```
npm ci → check → test → build   （桌面端 embed 前端产物，必须先构建）
  → gofmt → vet → test → build  → 产出两个二进制
```

gofmt 未通过会直接失败，不接受「格式问题下次再说」。

---


```powershell
go test ./...
go vet ./...
gofmt -l cmd internal      # 输出为空即合规
```

当前 8 个包：

| 包 | 覆盖内容 |
|---|---|
| `internal/config` | 配置读写、盘符探测、路径校验 |
| `internal/hsr` | 版本解析、兼容判断、端口探测 |
| `internal/lifecycle` | 状态机全部合法/非法转换 |
| `internal/netenv` | 隧道识别、CGNAT 兜底、loopback 判定、`Direct()` 无代理断言 |
| `internal/platform/win` | 环境块解析与覆盖语义 |
| `internal/proc` | 进程查询 |
| `internal/session` | 环境变量契约、服务端日志路径 |
| `internal/upstream/cyrene/patchproxy` | 域名表命中、hostOnly、gateway 路径、观察者装卸 |

**不启动真实游戏做自动化测试。** 需要验注入链路时用无害 exe（如 `C:\Windows\System32\hostname.exe`）。

---


### 3.5 更新失败的人工恢复

替换与回退都在程序内做了事务保护，但文件系统层面的意外仍可能留下需要人工处理的状态。
按下面的顺序处理，**不要**先删文件：

1. 看日志
   - 替换：`%LocalAppData%\SilverWolfLauncher\apply.log`
   - 回退：`%LocalAppData%\SilverWolfLauncher\rollback.log`
2. 看事务记录：程序目录下的 `selfupdate.txn.json`，`state` 与 `detail` 会写明停在哪一步
3. 常见情形

| 现象 | 文件状态 | 处理 |
|---|---|---|
| 新版本起不来 | `SilverWolf.exe` 是新版，`SilverWolf.exe.old` 是旧版 | 删掉 `SilverWolf.exe`，把 `.old` 改名回 `SilverWolf.exe` |
| 替换到一半中断 | 只有 `.old`，`SilverWolf.exe` 不在 | 把 `.old` 改名回 `SilverWolf.exe` |
| 回退后仍异常 | `SilverWolf.exe` 与 `.bad` 同时存在 | `.bad` 是刚被换下的版本，可改名回去再试 |
| 记录状态不明 | 记录里 `state=failed` 且 `detail` 提到哈希不符 | 备份仍在，按上表恢复；不要直接删 `.old` |

4. 恢复后删掉 `selfupdate.txn.json`，下次启动就不会再按旧记录判断。

### 3.6 发布签名流程（当前未启用）

真实性依赖 Ed25519 签名清单。**仓库里没有生产私钥，也不应该放**。

```powershell
# 1. 生成签名密钥（所有者本人执行，私钥离机保管）
go run ./cmd/sign-release -key <私钥文件> -asset dist/SilverWolfLauncher-<ver>-win-x64.zip -out dist
# 2. 工具会打印公钥，把它填进 internal/update/signature.go 的 productionPublicKeyHex
# 3. 重新构建——公钥在编译期固定，不随下载内容变化
```

公钥为空时 `update.DefaultTrust().Configured()` 为 false，应用更新被拒绝，
这是刻意的 fail-closed。测试用的密钥只在测试进程内生成，不得写进仓库。
---

## 4. 目录与包约定

```
cmd/launcher/                    CLI 入口（唯一的用户入口）
internal/config/                 配置、盘符探测、校验
internal/hsr/                    客户端版本、服务端发现、端口、优雅停止
internal/lifecycle/              会话状态机（只存状态，不做系统操作）
internal/proc/                   进程查询
internal/netenv/                 网络环境取证 + 显式无代理出网
internal/session/                私服会话编排
internal/platform/win/           注入、UAC（所有 syscall 集中在此）
internal/upstream/cyrene/        vendored 上游（MIT，带来源头）
docs/                            设计与验收文档
main.go, launcher_windows.go, ui/  P0 遗留面板，P5 替换
```

约定：

- **系统调用只在 `internal/platform/win`**，业务层不直接 `syscall`。
- `internal/lifecycle` 不 import 任何具体实现包，保持可单测。
- `internal/upstream/*` 是上游副本，改动必须写在 `THIRD_PARTY_NOTICES.md` 的对照表里。
- 不预先创建空目录；目录随代码落地。

---

## 5. 编码约定

- 面向用户的错误信息用中文，日志字段名用英文。
- 所有外部路径来自配置或探测，不硬编码盘符。
- 写系统状态的操作必须成对实现 apply / restore，且 restore 幂等。
- 不用 `panic` 处理运行期错误。
- 结构化日志用 `Event`（`patchproxy/event.go`），字段固定为任务书要求的六项。
- **轮询路径上禁止 `exec.Command`。** 界面的 `Snapshot()` 每 2 秒跑一次，里面只要有一处
  shell out，就是每 2 秒弹一个控制台窗口。P5 踩过：`tasklist` + `powershell` + `netstat`
  三处，每次刷新创建四个进程。需要系统信息时读内核数据结构，`internal/platform/win`
  已有封装：
  - 进程列表 → `CreateToolhelp32Snapshot`
  - 文件版本 → `version.dll` 读 PE 资源
  - UDP 端点 → `iphlpapi.GetExtendedUdpTable`

  加东西进 `Snapshot()` 之前先问一句：它会不会创建进程？

- **判定「画面有没有渲染」不能只看一次窗口截图。** `PrintWindow` 抓 D3D 窗口、且窗口不在
  前台时会返回全黑，而 3DMigoto 之类的覆盖层走独立绘制路径，于是出现「只有覆盖层、其余全黑」
  的假象。P5 之后我曾据此误判「私服登录后黑屏」，实际游戏完全正常。

  可靠做法：屏幕区域采样（`Graphics.CopyFromScreen`）算平均亮度，看它是否随时间变化；
  或先把窗口切前台再截。**同一结论至少用两种独立方法交叉验证**，尤其是「什么都没发生」
  这类否定性结论——否定性结论最容易是测量工具的错。

---

## 6. 风险操作清单

| 操作 | 风险 | 前置 |
|---|---|---|
| 装根证书 | 影响 TLS 信任链 | **只装 `CurrentUser`**，不动机器级（已固化在 `InstallTrust`） |
| DLL 注入 | 目标进程崩溃 | 先在无害 exe 上验证 |
| 启动真实游戏 | 影响当前会话 | 单独一轮，需用户批准，不在批量测试里做 |
| 改系统代理 | 崩溃残留导致断网 | **当前方案不碰系统代理**，改成这样是为了消灭这个风险 |
| 改 XXMI 配置 | XXMI 退出时会回写覆盖 | 必须在 XXMI 未运行时改，改后立即读回校验 |

---

## 7. Git

分支策略：功能与修复走 `stabilization/*` 或 `feat/*` 分支，通过 PR 合入 `main`。
CI 在 push 与 PR 上都会跑，gofmt 与测试任一失败即红。

```
main          稳定分支，唯一长期分支
tag v0.3.1    P2 完成（一条命令跑通登录）
remote        https://github.com/Jimqiu1003/silver-wolf-launcher.git（私有）
```

提交粒度：一个阶段内按「可独立回滚的最小单元」提交，信息写「做了什么 + 为什么 + 怎么验证的」。

阶段结束时同步更新：`CHANGELOG.md`、`docs/ROADMAP.md`、对应的验收报告。

---

## 8. 常见问题

**Q：`go` 命令找不到？**
本机是便携安装，先执行 §1.1 的两行。

**Q：`go build` 拉依赖失败？**
设 `GOPROXY=https://goproxy.cn,direct` 重试。

**Q：`start --mode private` 报「需要管理员权限」然后窗口关了？**
正常行为：它用 UAC 重新拉起自己了。在 UAC 弹窗点「是」，新窗口会继续跑完。

**Q：游戏起来了但没连私服？**
先看 `%AppData%\SilverWolfLauncher\logs\session-*.log` 里有没有 `私服模式已就绪`，
再看 `proxy-*.jsonl` 里 `globaldp-prod-cn01.bhsr.com` 的 `route` 是否为 `redirect`。
两者都对但进不去，去服务端日志找 `Combo login validated`。

**Q：`status` 报「隧道网卡 Meta 处于 Up」要不要紧？**
不要紧。这是 Clash 开着 TUN 的正常现象，私服链路走 loopback，不受影响。报出来是为了排障时不用猜。

**Q：改了 `ui/` 但界面没变？**
`ui/` 是 `go:embed` 进二进制的，必须重新 `go build`。（当前 CLI 不使用 `ui/`。）

**Q：XXMI 配置被改回去了？**
XXMI Launcher 退出时会用内存配置覆盖磁盘。改之前先确认它没在运行。





