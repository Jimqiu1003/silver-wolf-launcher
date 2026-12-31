# P5 验收报告 — 桌面 UI

日期：2026-11-30
版本：`0.6.0`
范围：删掉 P0 时期的旧 Wails 面板，重写一套干净的 Wails v3 + Svelte + TS 界面。

---

## 1. 删掉了什么

| 文件 | 原状 |
|---|---|
| `main.go`（69 行） | Cyrene v1.2.6 衍生的 Wails 壳，服务于已失效的 `Launcher/Start-Cyrene.cmd` |
| `launcher_windows.go`（343 行） | 旧运维面板：AstaPS、Mongo 探测、Cyrene 快捷方式 |
| `launcher_windows_test.go`（88 行） | 上述的测试 |
| `ui/`（13 KB） | vanilla 前端，绑定旧逻辑 |

删除理由：旧面板的核心入口（`Start-Cyrene.cmd`）早已随目录删除而失效，它读的是另一套路径假设。留着只会让人误以为那是产品。

## 2. 现在的结构

```
main.go                       GUI 引导 + --private 无界面分支
internal/app/launcher.go      Wails 服务层（快照 + 动作）
frontend/                     Svelte 4 + TS + Vite
  src/App.svelte              外壳：左侧导航 + 内容区
  src/pages/Home|Network|Servers|Settings.svelte
  src/lib/api.ts              绑定调用与类型
  src/app.css                 设计令牌
internal/platform/win/        新增 version_windows.go、udp_windows.go
```

### 2.1 一个二进制两种运行方式

```
silverwolf.exe              打开界面
silverwolf.exe --private    无界面跑一次私服会话
```

GUI 的「启动私服」不是在自己进程里跑会话，而是拉起 `自身 --private`。原因是会话需要管理员权限，而提权只能来自新进程。这样一来不必额外依赖一个命令行二进制，`--private` 分支复用同一份 `internal/session`。

界面用轮询（2 秒）观察结果，不做事件推送——状态量小，轮询的实现和排障成本都更低。

### 2.2 绑定名

Wails v3 的绑定名格式是 `<包导入路径>.<类型>.<方法>`（见 `pkg/application/bindings.go`）。
服务在 `internal/app`，所以是 `silver-wolf-launcher/internal/app.Launcher.Snapshot`。
旧面板是 `main.Launcher.*`，只因为它在 `package main`——这个差异写在 `api.ts` 的注释里，避免下次再踩。

---

## 3. 四个页面（已逐页实测）

| 页面 | 内容 | 数据来源 |
|---|---|---|
| 总览 | 客户端/服务端版本、兼容判断、运行态、会话日志尾部 | `Snapshot` + `SessionLog` |
| 网络 | 环境结论、端口占用、本次 redirect/tunnel 统计、逐条请求表 | `Snapshot` + `ProxyLog` |
| 服务端 | 版本列表（可切换）、当前运行配置、私服链路就绪情况 | `Snapshot` + `ServerUse` |
| 设置 | 五条路径、三个端口、模型注入开关 | `Snapshot` + `SaveSettings` |

设计约束：单色阶 + 一个强调色，靠留白与字号建立层级；无粒子、无霓虹、无满屏半透明。

---

## 4. T0 事故报告：每两秒弹一个控制台窗口

这是本阶段最严重的问题，单独记。

### 4.1 现象

界面开着时，控制台窗口不断弹出，关掉还会继续出现新的。

### 4.2 根因

界面每 2 秒调用一次 `Snapshot()`，而 `Snapshot()` 的调用链里有**三处 shell out**：

| 位置 | 调用 | 每次快照的次数 |
|---|---|---|
| `internal/proc.FindByName` | `exec.Command("tasklist", ...)` | 2 次（StarRail + March7thHoney） |
| `internal/hsr.Server.ProductVersion` | `exec.Command("powershell.exe", ...)` | 1 次 |
| `internal/hsr.UDPListening` | `exec.Command("netstat", ...)` | 1 次 |

合计**每次刷新 spawn 4 个控制台进程**，每 2 秒一轮。只要界面在，就永远在弹。

命令行版本从未暴露这个问题：`status` 只调用一次，用完就退出。

### 4.3 修复（换 API，不是隐藏窗口）

| 位置 | 改为 | 说明 |
|---|---|---|
| `proc.FindByName` | `CreateToolhelp32Snapshot` + `Process32First/Next` | 工具帮助快照，纯内存 |
| `Server.ProductVersion` | `version.dll` 的 `GetFileVersionInfo` / `VerQueryValue` | 读 PE 版本资源；先查 `\VarFileInfo\Translation` 再取对应语言块，避免写死 `040904b4` 在部分 exe 上读不到 |
| `hsr.UDPListening` | `iphlpapi.dll` 的 `GetExtendedUdpTable` | 两段式调用；`UDP_TABLE_OWNER_PID`=1（与 TCP 的 3 不同），`dwLocalPort` 低两字节为网络字节序 |

**没有选「加 `CREATE_NO_WINDOW` 隐藏窗口」**：那只是把症状藏起来，每次刷新仍然要创建四个进程、付出进程创建开销。读内核数据结构是零进程开销的正解。

### 4.4 回归测试

| 用例 | 断言 |
|---|---|
| `TestFileProductVersionSpawnsNothing` | 连续调用 50 次，`conhost/tasklist/powershell/wmic` 数量不增加 |
| `TestUDPProbeSpawnsNothing` | 同上 |
| `TestFindByNameFindsSelf` | 快照能读到自身 PID（守住「只调 `Process32Next` 会漏第一条」这个坑） |
| `TestIsUDPListening` | 自己绑一个 UDP 端口再查，关闭后应判定为未监听 |

### 4.5 现场验证

用 WMI 进程创建事件（`__InstanceCreationEvent`）追踪 30 秒：

```
界面 pid=24468，捕获全机 41 个进程创建事件
父进程 = 24468 的进程：0 个
tasklist / netstat / powershell / wmic：0 个
界面 CPU：0.9 s
```

对照组（界面关闭）同样有 38 个进程创建事件（git.exe × 17、link.exe、TiWorker、TrustedInstaller 等）。**机器本身很吵，因此「A/B 数差值」不可靠，必须看父进程归属。**

教训：**轮询路径上不允许出现任何 `exec.Command`。** 以后往 `Snapshot` 里加东西前先问一句「它会不会创建进程」。

---

## 5. 验收门槛

| 门槛 | 结果 |
|---|---|
| 四页面可用 | 通过（逐页截图确认，数据来自真实环境） |
| 界面不再产生控制台窗口 | 通过（父进程归属为 0） |
| 启动/停止/切换/保存可用 | 通过（`StartPrivate` 走 `--private` 子进程，其余直接调用） |
| 路径错误时拒绝保存并说明原因 | 通过（`TestSaveSettingsRejectsInvalidPaths` 五条） |
| 无前端构建时程序仍可启动 | 通过（嵌入占位提示页，`go build` 不依赖 npm） |
| 旧面板完全移除 | 通过（`main.go` 重写、其余删除） |

---

## 6. 已知限制

1. **前端需要单独构建**：`npm install && npm run build` 之后 `go build` 才会嵌入真实界面。仓库里只保留 `frontend/dist/.gitkeep` 占位，所以 `go build` 在没有前端时仍能通过，运行时会显示「前端尚未构建」提示页。
2. **`npm run dev` 不能独立预览**：`/wails/runtime.js` 只在 WebView 里存在，Vite dev server 下调用会失败（构建时已 `external` 掉）。
3. 界面按 2 秒轮询，不是事件推送；游戏启动瞬间的状态可能滞后最多 2 秒。
4. `--private` 子进程由界面拉起，若用户在 UAC 弹窗点取消，界面只会在下一轮快照里看到「游戏未运行」，不会主动提示被拒。
5. 服务端启动时仍会显示它自己的控制台窗口——这是刻意的：`StopGraceful` 依赖给该进程组发 CTRL_BREAK，没有控制台就发不出去。

---

## 7. 验证方式

```
gofmt -l cmd internal .   空
go build ./...            exit 0
go vet ./...              exit 0
go test ./...             exit 0（11 个包）
```

新增用例 12 个：`internal/app`（tailFile ×3、设置校验 ×1）、`internal/proc`（×5）、`internal/platform/win`（版本 ×3、UDP ×3 中的新增部分）。

前端无自动化测试：验收方式是四个页面逐页真机截图 + 与 Go 侧数据比对。
