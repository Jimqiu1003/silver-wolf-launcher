# 银狼开发指南

从仓库根目录的 `main` 开始。桌面版与 CLI 共用 Go 后端，界面由 Svelte 构建后嵌入桌面程序。发布记录见 [CHANGELOG](../CHANGELOG.md)，旧版计划和阶段验收见[历史归档](archive/README.md)。

## 第一次构建

在 Windows x64 使用 PowerShell 7。Go 版本按 [go.mod](../go.mod) 选择，最低 1.26.1。CI 使用 Node.js 20。桌面运行需要 WebView2，生成安装包还需要 NSIS 3。Go 和 Node.js 放在当前终端的 PATH 中即可。便携工具路径因机器而异。

```powershell
git status --short --branch
git worktree list
go version
node --version
npm --prefix frontend ci
pwsh -File .\build.ps1
```

桌面端位于 `bin/SilverWolf.exe`，会按系统策略请求管理员权限。命令行入口是 `bin/silverwolf-cli.exe`。两者都依赖 Windows。Rust 仅用于[网络探测对照测试](RUST-NETWORK-ARCHITECTURE.md)，不随启动器分发。

只改前端时，可先运行以下命令。桌面程序要重新构建才能显示新界面，浏览器里的 Vite 页面没有 Wails 运行时。

```powershell
npm --prefix frontend run check
npm --prefix frontend test
npm --prefix frontend run build
```

`frontend/public/.gitkeep` 随 Vite 静态资源复制，保留与 `frontend/dist/.gitkeep` 一致的空占位文件。Go 的嵌入指令依赖该目录。发布包另外核对 JS 和 CSS 确实嵌入了可执行文件。

## 改动从哪里开始

| 任务 | 入口和边界 | 优先验证 |
| --- | --- | --- |
| 桌面交互与导航 | `frontend/src/App.svelte`、`shell/`、`pages/`，操作经 `lib/api.ts` 进入 `internal/app` | 组件测试、切换游戏与页面、窄窗口和错误状态 |
| 新游戏与能力 | `internal/core` 定义接口，`internal/adapters/registry.go` 汇总适配器，`internal/uiview` 映射界面状态 | `go test ./internal/adapters/... ./internal/uiview/...`，核对不支持的操作被拒绝 |
| GameLab 版本与启动 | `internal/gamelab/catalog.go` 声明布局，`editions.go` 选择版本，`actions.go` 在交接前复查，`host.go` 管理服务 | `go test ./internal/gamelab`，覆盖缺文件、切换、进程和端口归属 |
| 崩铁会话 | `internal/hsr`、`internal/session`、`internal/lifecycle` | 分开核对服务就绪、本地响应、握手和实际进场 |
| MOD、预设与封面 | `internal/mods`、`internal/xxmi`、`internal/artwork` | 临时目录测试，覆盖错配、磁盘离线、导入冲突与回退 |
| 更新和打包 | `internal/update`、`internal/version`、`scripts/` | 用本次构建的包执行校验和集成测试 |

完整目录约定见 [GameLab](game-lab.md)。新增入口时，先检查对应适配器声明的能力和桌面端显示条件。前端只传已知游戏、通道和动作，后端复核所选版本与进程归属。保持本地探测与系统代理设置独立。修改上游副本时同步 [第三方说明](../THIRD_PARTY_NOTICES.md)。

## 合并前验证

在干净工作树中先运行上面的前端检查和完整构建，再从仓库根目录运行下列命令。每一步都应成功，`gofmt -l` 应无输出。生成包前先移走要保留的旧产物，打包脚本会更新 `dist/`。

```powershell
gofmt -l cmd internal main.go selfupdate_main.go
go vet ./...
go build ./...
pwsh -File .\scripts\package.ps1 -SkipBuild
pwsh -File .\scripts\verify-release.ps1 -SkipRebuild
pwsh -File .\scripts\installer\test-installer.ps1 -CheckOnly
go test -count=1 ./...
git diff --check
git status --short
```

- 安装器预检只检查当前用户是否适合验收。完整安装、升级、占用阻断和卸载在干净的 Windows 测试用户或 [Windows CI](../.github/workflows/ci.yml) 中执行，位于打包之后、Go 测试之前。保留现有用户配置、快捷方式和安装。
- Go 更新集成测试会读取 `dist/`，缺少包时可能跳过。用 `go test -count=1 -v ./internal/update` 核对真实产物用例。其他依赖本机安装的可选检查见 [GameLab](game-lab.md)。
- 更新版本时同步 `internal/version/version.go`、前端的 `package.json` 和 `package-lock.json`、README 及 CHANGELOG。运行 `go test ./internal/version` 检查三处 npm 版本字段。
- ZIP 里的 `MANIFEST.txt` 列出包内文件，两份外部校验文件分别核对 ZIP 和安装器。正式自更新还要核验 Ed25519 清单。推送 `main` 只运行 CI，推送 `v*` 标签才会触发[发布流程](../.github/workflows/release.yml)。签名和恢复边界见[更新信任模型](UPDATE-TRUST.md)。

## 工作树与恢复

从已验证的提交创建功能分支。并行开发可用独立工作树，先用 `git worktree list` 确认分支归属。提交源代码和测试，构建产物放在 `bin/`、`dist/`，本地证据、备份与临时数据放在被忽略的 `.local/`。不要把用户配置、私钥、游戏文件或 MOD 放进提交。

合并后先核实分支尖端已包含在目标历史中，再检查工作树的已跟踪、未跟踪及忽略文件。归档需保留的本地资料后才移除工作树。遇到新提交或未确认的改动时保留该分支。应用更新中断时先保留安装目录、事务记录与日志，按更新记录和已验证的备份处理。
