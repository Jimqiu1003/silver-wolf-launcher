# Silver Wolf Launcher — 开发指南

日期：2026-11-28
适用：P1 及以后

---

## 1. 环境准备

### 1.1 Go

本机 Go 是便携安装，**不在 PATH**：

```powershell
$env:GOROOT = 'D:\99_Temp\go\sdk\go'
$env:PATH   = "$env:GOROOT\bin;$env:PATH"
$env:GOPATH = 'D:\99_Temp\go\gopath'
$env:GOCACHE= 'D:\99_Temp\go\cache'
$env:GOPROXY= 'https://goproxy.cn,https://goproxy.io,direct'
$env:GOFLAGS= '-mod=mod'
$env:GOTOOLCHAIN = 'local'
```

版本：`go1.27.4 windows/amd64`。项目 `go.mod` 声明 `go 1.26.1`，兼容。

建议把上面五行写进 `scripts\env.ps1`，每次开新终端 `. .\scripts\env.ps1`。

### 1.2 前端

| 工具 | 版本 | 用途 |
|---|---|---|
| Node | v24.22.1 | 构建 |
| npm | 11.19.1 | 依赖 |
| pnpm | 可用 | 可选 |

当前 UI 是 vanilla（`ui/index.html` + `app.js` + `style.css`），**不需要构建**，直接被 `go:embed` 打进二进制。P5 迁 Svelte 后才需要 npm。

### 1.3 Wails CLI

**当前未安装**。两条路径：

- 不装：用 `go build -tags production -ldflags '-H=windowsgui'` 直接产出 exe（现有 README 的方式，已验证可行）。
- 装：`go install github.com/wailsapp/wails/v2/cmd/wails@latest` 是 v2，本项目是 **v3 alpha**，CLI 需对应 v3 版本；仅在做 `wails dev` 热重载时才需要。

P0/P1 不需要 Wails CLI。

---

## 2. 构建

```powershell
# 在项目根目录
go build -tags production -trimpath -ldflags '-H=windowsgui' -o .\bin\SilverWolf.exe .
```

产物：`bin\SilverWolf.exe`（`bin/` 已 gitignore）。

### 开发时看控制台输出

去掉 `-H=windowsgui`：

```powershell
go build -trimpath -o .\bin\SilverWolf-dev.exe .
```

---

## 3. 测试

```powershell
go test ./...
go vet ./...
```

现有 `launcher_windows_test.go`（112 行）覆盖路径校验与设置读写。P1 起新增模块各自带表驱动测试。

不启动真实游戏做自动化测试。涉及注入的集成测试用无害 exe（如 `C:\Windows\System32\hostname.exe`）验证「创建 → 注入 → 恢复线程」链路。

---

## 4. 目录与包约定

P1 起新增的代码放在 `internal/`，按职责分包：

```
internal/core/lifecycle   会话状态机
internal/core/processes   进程发现、互斥、等待
internal/core/events      向 UI 推送
internal/platform/win     提权、注册表、证书、DLL 注入
internal/network          代理编排与日志
internal/server           服务端管理
adapters/cyrene           引 Cyrene 的 patch-proxy
adapters/srmi             SRMI 定位与配置读取
adapters/march7           服务端目录与版本
```

根目录现有的 `main.go` / `launcher_windows.go` **暂不移动**，等新模块稳定后再迁（避免连带改 112 行测试）。

包内规则：

- `internal/core` 不 import `adapters/*`。
- `adapters/*` 不 import `internal/app`。
- 所有系统调用集中在 `internal/platform`，业务层不直接 `syscall`。

---

## 5. 编码约定

- 错误信息用中文（面向本机用户），日志字段名用英文。
- 所有对外部路径的假设都来自配置，不硬编码盘符。
- 任何写系统状态（注册表、证书、代理）的操作必须成对实现 `apply` / `restore`，且 `restore` 幂等。
- 不用 `panic` 处理运行期错误。
- 日志用 `log/slog`，字段：`phase`、`component`、`path`、`result`、`err`。

---

## 6. 风险操作清单（需要显式确认或专门测试）

| 操作 | 风险 | 前置 |
|---|---|---|
| 改系统代理 | 崩溃残留导致断网 | 先备份原值；提供"恢复系统代理"手动入口 |
| 装根证书 | 影响 TLS 信任链 | 只装用户级（`-user Root`），不动机器级 |
| DLL 注入 | 目标进程崩溃 | 先在无害 exe 上验证 |
| 启动真实游戏 | 影响当前会话 | 单独一轮，不在批量测试里做 |
| 修改 XXMI 配置 | XXMI 退出时会回写覆盖 | **必须在 XXMI 未运行时改**，改后立即读回校验 |

---

## 7. Git

分支：

| 分支 | 用途 |
|---|---|
| `main` | 稳定 |
| `develop` | 日常集成 |
| `feature/*` | 独立功能 |
| `fix/*` | 修复 |

提交粒度：一个 Phase 内按"可独立回滚的最小单元"提交，提交信息写"做了什么 + 为什么 + 验证方式"。

**当前有 5 个文件未提交修改**（`README.md`、`launcher_windows.go`、`launcher_windows_test.go`、`ui/app.js`、`ui/index.html`，+49 -8）。P1 开始前应先确认这批改动是否要保留并提交，不要直接覆盖。

---

## 8. 常见问题

**Q：`go build` 报 wails 依赖下载失败？**
设 `GOPROXY=https://goproxy.cn,direct` 后重试。`go.sum` 已锁定 `v3.0.0-alpha.74`。

**Q：双击 exe 没反应？**
用不带 `-H=windowsgui` 的构建看输出；或检查 `%AppData%\SilverWolfLauncher\settings.json` 是否是合法 JSON。

**Q：改了 `ui/` 但界面没变？**
`ui/` 是 `go:embed` 进二进制的，必须重新 `go build`。

**Q：XXMI 配置被改回去了？**
XXMI Launcher 退出时会用内存里的配置覆盖磁盘。改配置前先确认它没在运行。

**Q：注入成功但游戏进官服？**
见 `docs/ARCHITECTURE.md` 第 4 节。这是 P2 要解决的问题：注入 ≠ 网络重定向。
