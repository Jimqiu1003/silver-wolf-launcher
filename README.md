# 银狼 · Silver Wolf Launcher

## 当前状态

| 阶段 | 状态 |
|---|---|
| P0 盘点 | 完成（2026-11-29 复核） |
| P1 启动引擎 CLI | 完成，commit `3e2a373` |
| P2 网络重定向 | 未开始，最高风险 |

先读 [`docs/P0-REPORT.md`](docs/P0-REPORT.md)：环境、资产、许可证、复用划分、工时与风险都在里面。

CLI 构建（Go 不在 PATH，需先设 `GOROOT`）：

```powershell
$env:GOROOT='D:\99_Temp\go\sdk\go'
$env:PATH="$env:GOROOT\bin;$env:PATH"
go build -trimpath -o .\bin\silverwolf-cli.exe .\cmd\launcher
.\bin\silverwolf-cli.exe status
```

> 下面这一段描述的是 P0 之前的旧运维面板，P5 会整体替换。它依赖的 `Launcher/Start-Cyrene.cmd` 已随目录删除而失效。


Windows 本地私服面板。桌面入口基于 [CyreneLauncher v1.2.6](https://github.com/Mar7thDev/CyreneLauncher/tree/v1.2.6) 的 Go + Wails 写法，保留原 MIT 许可。客户端流程继续由现有 Cyrene 提供。本项目只接入本地运维任务，不分发客户端、服务端包或游戏素材。

界面沿用 Cyrene 的全屏背景、游戏切换和半透明面板。主题文件仅用于本机，放在忽略提交的 `art/` 目录（`bg-17.jpg`、`bg-columbina.jpg`、`appicon.png`）。未提供本机主题时会显示纯色底图。

- **崩铁**：打开已有公共 Cyrene，调用现有 Sandbox 启停脚本。21000 可达仅说明有本地 TCP 服务响应。
- **AstaPS**：检查 MongoDB 健康和两个 Dispatch 的 HTTP 状态，调用既有启停和备份脚本，显示不含账号与原始错误内容的启动日志摘要。客户端接入仍待验证。
- **配置隔离**：工作根目录保存到当前用户的 SilverWolfLauncher 配置。官方 Cyrene、客户端文件和数据库由原环境管理。

## 运行

打开 `bin/SilverWolf.exe`。面板默认检查与程序同盘的 `06_Game-Lab`，可在「本地路径设置」里改用其他本机绝对目录。工作根目录应包含：

- `Launcher/Start-Cyrene.cmd` 与 `Launcher/Cyrene/cyrene-launcher.exe`，即已有公共启动入口。
- `PrivateServers/HSR/Ops/Scripts`，原崩铁 Sandbox 运维脚本。
- `PrivateServers/Genshin/AstaPS-Operations/scripts`，原 AstaPS 运维脚本。

AstaPS 启停与备份需要 Docker 和 PowerShell 7。优先使用与项目同目录的 `tools/PowerShell/pwsh.exe`，也支持系统安装的 PowerShell 7。构建产物、本地工具和运行数据不提交。GitHub 更新与原有代理设置仍由公共 Cyrene 入口管理。

## 构建与回退

在 Windows 上使用 Go 1.26.1 或兼容工具链和 Edge WebView2。源码自带小型前端，无需另装 npm 依赖。

```powershell
go test ./...
go build -tags production -trimpath -ldflags '-H=windowsgui' -o .\bin\SilverWolf.exe .
```

如需回退，关闭银狼并直接使用原 Cyrene 和原运维快捷方式。银狼不需要成为任何服务的唯一启动入口。
