# P1 验收报告 — 核心启动引擎（CLI）

日期：2026-11-28
版本：`0.2.0-dev`
范围：配置、客户端/服务端探测、进程互斥、服务端起停与就绪等待。
**不含**：网络重定向（P2）、DLL 注入（P3）、游戏本体启动。

---

## 1. 交付内容

```
cmd/launcher/main.go                CLI 入口（status / start / stop / config / version）
internal/config/config.go           配置读写、路径校验、盘符探测
internal/config/config_test.go
internal/hsr/client.go              客户端版本读取、版本兼容判断
internal/hsr/ports.go               TCP/UDP 监听探测与等待
internal/hsr/server.go              服务端发现、版本、启动、优雅停止
internal/hsr/hsr_test.go
internal/lifecycle/machine.go       会话状态机
internal/lifecycle/machine_test.go
internal/proc/proc_windows.go       进程查询（tasklist CSV）与存活判断
internal/proc/proc_test.go
```

构建：

```powershell
go build -trimpath -o .\bin\silverwolf-cli.exe .\cmd\launcher
```

---

## 2. 验收结果（均为本机实测）

| 项 | 期望 | 实测 | 结论 |
|---|---|---|---|
| 自动识别客户端 | 找到并读出版本 | `D:\02_Game\miHoYo Launcher\games\Star Rail Game`，版本 `4.7.0` | ✅ |
| 自动识别服务端 | 选版本最高的 | `March7thHoney-4.7.0`，ProductVersion `1.0.0+d729daba96` | ✅ |
| 服务端声明版本 | 从 Hotfix.json 推断 | `4.7.0` | ✅ |
| 兼容判断 | 4.7 vs 4.7 → 是 | `是（4.7 线）` | ✅ |
| 进程检测 | 报告运行状态 | `StarRail 未运行 / March7thHoney 未运行 / 启动器 运行中` | ✅ |
| 端口检测 | TCP 与 UDP | 起服后 `TCP 21000 监听中`、`UDP 23301 监听中` | ✅ |
| 官方模式 | 拉起官方启动器 | `launcher.exe` 交棒给 `HYP.exe`（PID 记录），窗口出现 | ✅ |
| 私服模式 | 起服务端并等端口 | PID 36772 → 3 秒内 TCP+UDP 就绪 | ✅ |
| dispatch 可达 | 服务端真实响应 | `HTTP 200`，返回 `March7th_Honey` / `Jim HSR 4.7 Sandbox` / `http://127.0.0.1:21000/query_gateway` | ✅ |
| 优雅停止 | 不丢存档地退出 | `CTRL_BREAK` → `PID 36772 已退出`，端口释放 | ✅ |
| 版本闸门 | 不匹配则拒绝 | 切到 4.6 服务端后：`错误: 版本不匹配：客户端 4.7.0，服务端声明 4.6.0`，且未启动任何进程 | ✅ |
| 单元测试 | 全绿 | config / hsr / lifecycle / proc 四个包 `ok` | ✅ |
| go vet | 无告警 | 无输出 | ✅ |

---

## 3. 过程中发现并修复的三个问题

### 3.1 日志文件冲突导致服务端秒退

第一次 `start --mode private` 时服务端启动后立即退出。日志：

```
Unhandled exception. System.IO.IOException: The process cannot access the file
'...\Config\Logs\cli-start.log' because it is being used by another process.
   at March7thHoney.Program.Program.EntryPoint.Main(...) in EntryPoint.cs:line 91
```

原因：服务端启动时会把 `Config/Logs` 整目录打包成 zip，而 CLI 把 stdout 重定向到了该目录下的文件并持有句柄。

修复：CLI 的捕获日志改到 `%LocalAppData%\SilverWolfLauncher\logs\server.log`，避开服务端自己的日志目录。

### 3.2 `taskkill` 停不掉控制台程序

```
ERROR: The process with PID 32704 could not be terminated.
Reason: This process can only be terminated forcefully (with /F option).
```

原因：控制台程序不接受 WM_CLOSE。用 `/F` 又会跳过服务端的数据库保存。

修复：启动时加 `CREATE_NEW_PROCESS_GROUP`，停止时 `GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT, pid)` 精确发给该进程组。实测服务端正常保存并退出。

### 3.3 `launcher.exe` 不是常驻进程

第一次验证官方模式时用 `Get-Process launcher` 找不到进程，误以为启动失败。

实际：`launcher.exe` 是引导器，把窗口交给 `HYP.exe` 后自身退出。

修复：CLI 改为启动后等待 2 秒再查 `HYP.exe`，并把它纳入 `status` 的进程列表。

---

## 4. 已知限制

| 限制 | 说明 | 归属 |
|---|---|---|
| 互斥未做真实测试 | 代码里有 `StarRail` 进程检查，但要触发拒绝必须真的开游戏；本轮没有启动游戏 | P2 联调时补测 |
| 不做游戏本体启动 | 私服模式停在"服务端就绪"，不启动 `StarRail.exe` | P3 接入注入后 |
| 官方模式不判断登录结果 | 只确认启动器窗口起来（`HYP.exe`），不代表账号登录成功 | 无需处理 |
| `stop` 只对 CLI 启动的服务端有效 | 服务端若是手动开的，没有 `CREATE_NEW_PROCESS_GROUP`，CTRL_BREAK 会失败并提示 | 可接受，提示明确 |
| 配置与 GUI 面板分离 | CLI 用 `silverwolf.json`，旧面板用 `settings.json` | P5 统一 |
| 未做 Svelte 前端 | UI 仍是旧 vanilla 面板 | P5 |

---

## 5. 与计划的偏差

计划 P1 含"UAC 提权"。实测结论：

- 启动**服务端**不需要提权（普通权限已验证可跑通）
- 启动**游戏**需要（`StarRail.exe` 要求 `requireAdministrator`，`CreateProcess` 返回 740）

因为 P1 不启动游戏，提权逻辑推迟到 P3 随注入一起实现，避免写不会被调用的代码。

---

## 6. 下一步（P2）

P2 的目标只有一个：**让客户端的 dispatch/gateway 请求真的到达 21000**。

现状证据（2026-11-27 实测）：注入成功、代理在监听、代理有到 21000 的连接，但客户端仍有 10~32 条连接走 Clash 7897，服务端零请求。

P2 要对比四种重定向方案（系统代理 / Clash 规则 / hosts / WinHTTP），选定一种并做出逐条 CONNECT 日志。P2 结束必须停下来评估：如果四种都不成，就要重新讨论是否回到独立客户端副本。
