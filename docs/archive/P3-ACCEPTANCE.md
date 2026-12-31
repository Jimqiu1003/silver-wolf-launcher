# P3 验收报告 — SRMI / 3DMigoto 注入整合

日期：2026-11-29
版本：`0.4.0`
范围：把 SRMI 的 `d3d11.dll` 与本项目的注入链路接起来，并回答「`loader = XXMI Launcher.exe` 会不会挡住自行注入」这个前置问题。

---

## 1. 核心问题：`[Loader] loader` 挡不挡自行注入

**结论：不挡。** 这是本次最重要的一条，先给证据。

`SRMI\d3dx.ini` 里那段配置原文写着：

```ini
; Settings used by the external 3DMigoto Loader
[Loader]
; Allow 3dmigoto DLL to be loaded by following .exe:
loader = XXMI Launcher.exe
```

实机注入后，3DMigoto 正常初始化，**没有任何告警**：

```
D3D11 DLL starting init - v 1.3.3.0 - Sun Nov 29 22:00:11 2026
Game path:     D:\02_Game\miHoYo Launcher\games\Star Rail Game\StarRail.exe
3DMigoto path: D:\06_Game-Lab\XXMI-Launcher\SRMI\d3d11.dll

> Reloaded config in 0.358s
```

游戏 22:00:09 启动，3DMigoto 22:00:11 完成初始化（+2 秒）。`d3dx.ini` 与 `Core/SRMI/main.ini` 全部加载成功。

原因与注释一致：`[Loader]` 段是**给外部 3DMigoto Loader 可执行文件**用的约定，决定 DLL 能否从游戏目录之外被那个 loader 加载。我们直接把 DLL 注入进游戏进程，走的是另一条路，不受它约束。

**因此不需要改 `d3dx.ini`，也不需要经过 XXMI Launcher。**

---

## 2. 交付内容

```
internal/srmi/srmi.go          SRMI 定位、校验、枚举（只读）
internal/srmi/srmi_test.go     8 个用例
internal/platform/win/inject_windows.go   注入失败时带上是哪个 DLL
internal/session/private.go    模型注入接入会话；3DMigoto 日志增量校验
internal/config/config.go      新增 srmiDir / enableMods + 盘符探测
cmd/launcher/main.go           config --srmi / --enable-mods；status 展示 SRMI
```

能力：

| 能力 | 实现 |
|---|---|
| 从 XXMI 配置解析 SRMI 位置 | `srmi.FromXXMIConfig`（读 `Importers.SRMI.Importer.importer_folder`） |
| 从目录直接定位 | `srmi.Locate` |
| 校验可用性 | `Validate`（要求 `d3d11.dll` + `d3dx.ini`） |
| 只读枚举 | `Mods()` / `ShaderFixes()` / `IniLoader()` / `LogSize()` |
| 注入顺序 | CyreneHook 先，`d3d11.dll` 后 |
| 注入结果自检 | 会话结束时比对 `d3d11_log.txt` 增量 |

**不修改 SRMI 目录里的任何文件。**

---

## 3. 实测（2026-11-29 22:00:07–22:01:10）

环境：Clash `tun: true`，系统代理关闭，未改动。

会话日志：

```
22:00:07 服务端已启动（PID 22148）
22:00:08 代理监听 127.0.0.1:54563 → http://127.0.0.1:21000
22:00:08 模型注入 D:\06_Game-Lab\XXMI-Launcher\SRMI\d3d11.dll
22:00:08   d3dx.ini [Loader] loader = XXMI Launcher.exe（仅外部 Loader 使用）
22:00:08   mods 0 个
22:00:08 注入 ...\Tools\dlls\CyreneHook.dll
22:00:08 注入 ...\XXMI-Launcher\SRMI\d3d11.dll
22:00:09 游戏已启动（PID 31596）
...
22:01:10 游戏已退出，代理已停止。
22:01:10 统计：redirect 76 / passthrough 0 / tunnel 5
22:01:10 3DMigoto 日志 +936 字节，注入已生效
```

网络与注入在同一次运行里同时成立：

```
[22:00:27][DispatchServer] Client request: query_dispatch
[22:00:28][ComboLoginV2]    Combo login validated. uid=10002
[22:00:28][GatewayServer]   Client request: query_gateway
```

请求日志 81 条，字段缺失 0 条。

---

## 4. 验收门槛

| 门槛 | 结果 |
|---|---|
| `d3d11_log.txt` 出现新的 init 记录 | **通过**（22:00:11，v1.3.3.0） |
| 配置加载无告警 | **通过**（`Migoto.log_level=WARNING`，日志无任何告警） |
| 注入失败能指出是哪一步 | **通过**（错误信息带 DLL 名；会话日志逐条打印注入目标） |
| 与网络重定向共存 | **通过**（同一次运行里登录成功） |
| 不改 SRMI 目录 | **通过**（全部只读） |
| 游戏内 mod 可见 | **未验证**，见 §5 |

---

## 5. 明确未验证的一项：mod 可见性

`SRMI\Mods` 当前是**空目录（0 个 mod）**，所以「装一个 mod 能看见」这件事本次无法证明。已验证的是注入链路的**上游全部环节**：

- DLL 进了进程（LoadLibraryW 成功）
- 3DMigoto 接管了 D3D11（日志有 init，配置 0.358s 加载完成）
- 内置的 `Core/SRMI/main.ini` 与着色器加载无告警

缺的只是「有 mod 时它会不会被渲染」这一步。装任一 SRMI 格式的 mod 到 `SRMI\Mods\<名字>\` 后重跑即可确认，不需要改代码。

---

## 6. 顺带发现的冲突：XXMI 的 prelaunch 起的是 4.6

`XXMI Launcher Config.json` 里 SRMI 的 `run_pre_launch` 指向 `D:\06_Game-Lab\hsr-prelaunch.cmd`，而那个脚本内部写的是：

```powershell
$sandbox = Join-Path $root 'PrivateServers\HSR\Sandbox\March7thHoney-4.6'
```

也就是说：**从 XXMI 启动游戏会拉起 4.6 服务端**，而本项目的私服模式起 4.7.0。

处置（ROADMAP 里「与 XXMI 的 run_pre_launch 归属二选一」）：**本项目拥有启动权**。我们直接启动 `StarRail.exe`，不经过 XXMI，因此该脚本不会执行，冲突在正常路径下不成立。若用户改用 XXMI 启动，会拿到 4.6 —— 这属于两条并行路径，文档写清即可，不在代码里强行接管 XXMI 的配置。

---

## 7. 已知限制

1. 3DMigoto 会在 `SRMI\d3dx.ini` 所在目录写 `d3d11_log.txt` 与 `d3dx_user.ini`。这是它自身行为，本项目不干预。
2. 若 XXMI Launcher 同时运行并点了启动，会出现两个注入源；本项目只检测 `StarRail.exe` 是否已存在，检测不到「XXMI 即将启动」。
3. 模型注入默认关闭（`enableMods: false`），需显式 `config --enable-mods on --save`。理由是它会拖慢启动，且 3DMigoto 出问题时的日志噪声很大。

---

## 8. 验证方式

```
go build ./...     exit 0
go vet ./...       exit 0
go test ./...      exit 0（9 个包）
gofmt -l cmd internal   空
```

新增 8 个用例：定位校验、相对路径拒绝、`IniLoader` 跳过注释、Mods 排序、缺失目录返回空、日志增量、XXMI 配置解析、缺 importer 报错。
