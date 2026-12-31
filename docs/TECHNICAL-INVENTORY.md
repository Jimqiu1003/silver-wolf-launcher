# Silver Wolf Launcher — 技术资产盘点（P0）

清点时间：2026-11-28 13:5x（Asia/Shanghai）
方式：只读检查。未修改任何现有文件。

---

## 1. 现有项目状态

工作区 `D:\01_MyProjects\Silver Wolf Launcher` **已存在**，是一个已初始化的 git 项目。

```
git HEAD     59ea765 "Build Silver Wolf local launcher with Cyrene themes"（origin/main）
未提交修改   README.md, launcher_windows.go, launcher_windows_test.go, ui/app.js, ui/index.html
             （diff: 5 files, +49 -8）
```

| 文件 | 行数 | 作用 |
|---|---|---|
| `main.go` | 69 | Wails v3 引导；embed `ui/`；主题图映射（`/art/rail.jpg` → `art/bg-17.jpg` 等） |
| `launcher_windows.go` | 356 | 运维面板服务：状态探测 + 脚本调用 + AstaPS 日志摘要 |
| `launcher_windows_test.go` | 112 | 现有测试 |
| `ui/index.html` | 72 | 单页：崩铁卡 / 原神卡 / 路径设置 / 日志面板 |
| `ui/app.js` | 136 | 调 Go 方法、主题切换 |
| `ui/style.css` | 52 | 深色背景 + 半透明卡片 |
| `README.md` | 30 | 说明这是 Cyrene v1.2.6 的 Go+Wails 写法衍生物 |
| `LICENSE` | — | MIT，Copyright (c) 2025 Firefly Shelter |

`tools/PowerShell/` 是一个 **256 MB 便携 pwsh 7.7.0**（已在 `.gitignore` 中忽略）。
`art/` 与 `bin/SilverWolf.exe` 同样被忽略。

`go.mod`：`module silver-wolf-launcher`，`go 1.26.1`，唯一直接依赖 `github.com/wailsapp/wails/v3 v3.0.0-alpha.74`。

### 1.1 现有代码的真实能力

| 能力 | 实现位置 | 状态 |
|---|---|---|
| 工作根目录配置（JSON 持久化到 `%AppData%\SilverWolfLauncher\settings.json`） | `LoadSettings` / `SaveSettings` | 可用 |
| 路径校验（绝对路径、存在性、EvalSymlinks） | `validateRoot` | 可用 |
| 状态探测：AstaPS HTTP、Mongo（docker inspect）、HSR 21000 端口、脚本存在性、PowerShell 7 | `Status` | 可用，但探测项绑定旧架构 |
| 打开 Cyrene（`Launcher/Start-Cyrene.cmd`） | `Run("hsr","launcher")` | **已失效**：`D:\06_Game-Lab\Launcher` 目录 2026-11-24 已删除 |
| 启动/停止 HSR Sandbox 脚本 | `Run` + `scriptFor` | 脚本仍在，可执行 |
| AstaPS start/stop/backup | `Run` | 依赖 `PrivateServers/Genshin/AstaPS-Operations/scripts` |
| AstaPS 日志摘要（128 KB 尾部 + 关键词映射） | `AstaLog` / `logSummary` | 可用 |
| 启动原版原神 | `Run("asta","client")` | 可用（仅客户端，不接私服） |

### 1.2 现有代码缺什么（对照 PRD）

| PRD 能力 | 现状 |
|---|---|
| 双模式（官方 / 私服） | **完全没有**；只有"打开 Cyrene"这一条旧路径 |
| 客户端路径识别与版本读取 | **没有**；原神有路径，HSR 没有客户端概念 |
| DLL 注入 | **没有** |
| 网络代理 / 重定向 | **没有** |
| 服务端版本与服务端-客户端兼容检查 | **没有**；只探测 21000 端口是否可连 |
| 系统代理接管与恢复 | **没有** |
| 组件版本管理 / 更新检查 | **没有** |
| 结构化日志 | **没有**；只有 AstaPS 日志摘要 |
| Svelte 前端 | 没有；当前是 vanilla + Wails 资源服务 |

结论：现有代码是一个**围绕 Cyrene 的运维面板壳**，其核心入口已随 Cyrene 目录删除而失效。P1 不复用它作为核心，但保留其 UI 骨架、路径校验与设置持久化思路。

---

## 2. 工具链

| 工具 | 版本 | 位置 | 备注 |
|---|---|---|---|
| Go | **1.27.4** | `D:\99_Temp\go\sdk\go\bin\go.exe`（便携，不在 PATH） | 项目 `go.mod` 声明 1.26.1，1.27.4 兼容 |
| Node | v24.22.1 | PATH | 前端构建用 |
| npm | 11.19.1 | PATH | |
| pnpm | 可用 | `%APPDATA%\npm\pnpm.ps1` | |
| Git | 2.55.0 | PATH | |
| Wails CLI | **未安装** | — | PATH 中无 `wails`；构建 GUI 需要，或直接用 `go build`（现有 README 的方式） |
| 便携 PowerShell | 7.7.0 | 项目 `tools/PowerShell/pwsh.exe` | 256 MB，被 git 忽略 |
| Visual Studio C++ | **未安装** | — | 影响：无法本地编译 C/C++ 组件（当前不需要） |

`go env` 缓存已预热：`D:\99_Temp\go\gopath`、`D:\99_Temp\go\cache`（2026-11-27 编译过 6.91 MB 的启动器）。

---

## 3. 可复用资产清单

### 3.1 直接可用的本地产物

| 资产 | 路径 | 版本 / 规格 | 可用性 |
|---|---|---|---|
| 自建启动器源码 | `D:\99_Temp\hsr-launcher` | Go module `hsrlauncher`；含改造后的 `injector`（多 DLL）与 `proxy`（Cyrene patch-proxy 副本 + 日志） | **高**：P1/P2 的起点 |
| 自建启动器 exe | `D:\06_Game-Lab\PrivateServers\HSR\Tools\hsr-launcher.exe` | 6.91 MB | 可用（已实测提权 + 双注入） |
| CyreneHook.dll | `...\Tools\dlls\CyreneHook.dll` | 2.37 MB，`1.0.0+466de35c` | 可用（网络 hook） |
| 自建 CA | `...\Tools\patch\cyrene-ca.pem` + `-key.pem` | ECDSA P-256，已装用户根证书 | 可复用 |
| 3DMigoto DLL | `D:\06_Game-Lab\XXMI-Launcher\SRMI\d3d11.dll` | 3.1 MB，内部版本 v1.3.3.0 | 可用 |
| SRMI 包 | `D:\06_Game-Lab\XXMI-Launcher\SRMI` | manifest 2.4.3 | 可用 |
| Cyrene 上游源码 | `D:\99_Temp\cyrene\src\CyreneLauncher-1.3.0` | v1.3.0，MIT | **高**：可直接取包 |
| Cyrene 发布包 | `D:\99_Temp\cyrene\cyrene-launcher-v1.3.0.exe` | 24.07 MB，sha256 `f8d542a2…22860c` 已核对 | 可用 |

### 3.2 游戏与服务端

| 资产 | 路径 | 版本 | 备注 |
|---|---|---|---|
| 官方客户端 | `D:\02_Game\miHoYo Launcher\games\Star Rail Game` | **4.7.0**（`config.ini`） | 111.504 GiB / 13,712 文件；唯一一份 |
| 服务端 4.7 | `...\HSR\Sandbox\March7thHoney-4.7.0` | `1.0.0+d729daba96`，`GAME_VERSION=4.7.0` | 当前主用；自带 `Resource.bin` 8.72 MB |
| 服务端 4.6 | `...\HSR\Sandbox\March7thHoney-4.6` | `1.0.0-gacha-preview-r6+4b28724` | 保留，未删 |
| 旧运维脚本 | `...\HSR\Ops\Scripts` | `Start-Sandbox.ps1`、`Stop-SandboxGracefully.ps1`、`Backup-Sandbox.ps1` 等 | 现有面板在用 |
| 旧启动脚本 | `D:\06_Game-Lab\hsr-start.ps1`、`hsr-prelaunch.ps1`、`_lib\prelaunch-common.ps1` | — | 现有面板未用，但可参考端口等待逻辑 |

### 3.3 已失效 / 需注意

| 项 | 状态 |
|---|---|
| `D:\06_Game-Lab\Launcher`（Cyrene 安装目录） | **不存在**（2026-11-24 删除）；现有面板的"打开 Cyrene"因此失效 |
| `...\HSR\Client\Private`（私服客户端副本） | 空目录；已改为共用客户端 |
| `...\HSR\Docs\*` 审计报告 | 存在（Phase 1 / 2A / 3A / 使用说明 / 交接文档），可作为需求背景 |
| XXMI 的 `game_folder` | 当前指向官方客户端，`unlock_fps=false`（2026-11-27 改，已被 XXMI 回写过一次，需在 P3 接管） |

---

## 4. 运行时状态（盘点时）

```
进程      无 StarRail / March7thHoney / hsr-launcher 运行
端口      仅 127.0.0.1:7897（Clash Verge）在听
系统代理  ProxyEnable=1, ProxyServer=127.0.0.1:7897
```

---

## 5. 重复实现与冲突识别

| 潜在重复 | 处置 |
|---|---|
| 现有 `launcher_windows.go` 的端口探测 vs 未来 `internal/network` | 保留现有作为 AstaPS 兼容；HSR 的端口/进程检查迁到新模块 |
| `hsr-launcher` 的 `proxy` 包（Cyrene 副本）vs 直接引 Cyrene module | **P1 决策**：优先 `go mod` 引用 `cyrene-launcher/pkg/patch-proxy`（干净、可升级）；若 module path 不可导入，则维持 vendored 副本并记录 commit |
| 现有面板调 `Start-Sandbox.ps1` vs 新 `server manager` 直接起 exe | 新模块优先直接起 exe 并捕获 stdout；脚本保留为兼容入口 |
| 现有 `tools/PowerShell`（256 MB）vs 系统 pwsh | 保留；现有代码优先用它，新代码可继续复用 |

---

## 6. 与任务书目录结构的差异

任务书建议 `cmd/ internal/ adapters/ frontend/` 等。当前实际是**扁平的单包 Go 项目 + `ui/`**。

建议：

- **不立即重排目录**。P1 新增代码放 `internal/`，现有三个根级 `.go` 文件保留在原位，等 P1 结束、新模块稳定后再迁移。
- 理由：任务书"不覆盖现有文件""不为了目录完整创建空文件夹"；且现有 `launcher_windows_test.go` 与代码同包，搬移会连带改测试。

---

## 7. 盘点结论

1. 现有项目可用作 **UI 骨架与设置持久化参考**，但不是产品核心。
2. 真正的核心资产是 **2026-11-27 的自建启动器**（已解决提权、双 DLL 注入、MITM 代理起停），P1/P2 应在此基础上重构，而不是从零。
3. 三大缺口明确：**双模式状态机、网络重定向打通、服务端版本管理**。
4. 网络重定向是唯一"未验证能否做成"的部分，其余都是工程排期问题。

---

## 8. 2026-11-29 复核（P1 之后的重新定点）

本节修正上面已被时间改变的事实。详版见 `docs/archive/P0-REPORT.md`。

| 项 | 11-28 记录 | 11-29 实测 |
|---|---|---|
| git HEAD | `59ea765` + 5 文件未提交 | `3e2a373`，工作树干净，P1 已提交 |
| `internal/` 结构 | 计划 `core` / `platform` / `network` | 实际 `config` / `hsr` / `lifecycle` / `proc` |
| 构建 | 未验证 | `go build` / `go test` / `go vet` 全部 exit 0 |
| `ProxyEnable` | 1 | **0**（`ProxyServer` 仍为 7897）——需在 P2 做残留检测 |
| 客户端 | 4.7.0 / 111.504 GiB | 一致（13,724 文件 / 111.50 GiB） |
| 服务端 4.7 | `1.0.0+d729daba96` | 一致，已核实 |

### 8.1 新增硬结论

1. **Cyrene 无法 `go get` 引入。** 其 `go.mod` 声明 `module cyrene-launcher`，与仓库路径 `Mar7thDev/CyreneLauncher` 不一致，Go 会报 module path 不匹配。结论：**必须 vendored**（MIT 允许，7 文件 23.6 KB）。
2. **`hsr-launcher/proxy` 是 Cyrene `patch-proxy` 的复制。** 7 个文件中 6 个 SHA-256 完全相同，只有 `proxy.go` 差 303 B（仅增加了 `fmt.Printf`）。历史选择正确，但当时未记录原因。
3. **`hsr-launcher/injector` 与上游 DIFFERS**，是单 DLL → 多 DLL 的实质改造。ADR-002 成立，只取本地版。
4. **`CyreneHook.dll` 哈希与 UPSTREAM.md 记录一致**（`C8D7491…37CF7F2`）。
5. **日志能力缺口具体化**：上游代理只有 5 条 `fmt.Printf`，**无 HTTP 状态码、无耗时、无字节数**，不满足任务书的六字段要求。P2 必须自建日志层。
6. **SRMI 约束浮现**：`d3dx.ini` 的 `[Loader] loader = XXMI Launcher.exe`，与"自行注入"存在语义冲突，P3 须先验证。
7. **`hsr-launcher` 目录不是 git 仓库**，源码无版本保护，P2 前需纳管。
8. **存在 Clash 路由改造的历史备份**（`Ops\Backups\Clash-CDN-20261116-*`、`Clash-HSR-20261011\`），P2 方案 B 应先读这些脚本再动手。
