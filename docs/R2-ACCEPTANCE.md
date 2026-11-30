# R2 验收报告 — 服务端身份

日期：2026-11-30
分支：`stabilization/0.7.0`
目标：**任何情况下都不能静默复用错误版本的服务端。**

---

## 1. 审查发现的缺口

| R2 要求 | 改前状态 |
|---|---|
| 获取服务端进程完整 EXE 路径 | **做不到**。只有进程名与 PID |
| 运行中服务端与配置目录一致 | **不检查**。只要叫 `March7thHoney` 就复用 |
| 端口所属 PID | 不检查。只查端口是否有人监听 |
| 运行时禁止切换服务端 | 不禁止 |
| 游戏运行时禁止停服 | 不禁止 |
| 版本检查不得用配置代替运行进程版本 | **违反**。版本取自 `cfg.ServerPath`，而实际在跑的可能是另一个目录 |
| 版本读取失败必须拒绝启动 | **违反**。`DeclaredVersion()` 读不到就退回目录名；`ProductVersion()` 失败返回空串被忽略 |
| 配置缺有效端口必须拒绝启动 | **违反**。端口为 0 时会一直等到超时 |

最严重的一条：`StartPrivate` 里

```go
if existing, _ := proc.FindByName("March7thHoney"); len(existing) > 0 {
    r.printf("服务端已在运行（PID %d），直接复用", existing[0].Pid)
```

只要进程名叫这个就复用。如果 `March7thHoney-4.6` 正在跑、配置指向 4.7.0，
版本检查查的是 4.7.0 的 Hotfix，实际连的是 4.6 的服务端——**版本闸门形同虚设**。

---

## 2. 改动

### 2.1 `proc.ImagePath(pid)`

用 `QueryFullProcessImageName` 取进程映像完整路径。进程名无法区分
`March7thHoney-4.6` 与 `-4.7.0`，路径可以。

权限不足时返回错误，调用方必须当作「身份不明」拒绝，而不是当空路径放行。

### 2.2 `session.RunningServer()`

返回三种状态，刻意区分：

| 返回 | 含义 | 调用方动作 |
|---|---|---|
| `ok=false` | 没有在跑 | 正常启动新服务端 |
| `ok=true, exe=""` | 在跑但读不到路径 | **拒绝启动** |
| `ok=true, exe=path` | 身份确定 | 比对目录 |

### 2.3 `hsr.Server.MatchesExe`

按目录比对，忽略大小写与末尾分隔符。

### 2.4 版本闸门重写

顺序改为：**先确定用哪个目录，再谈版本**。

```go
clientVer, err := hsr.ClientVersion(cfg.GamePath)
if err != nil || clientVer == "" { 拒绝 }          // R2.7

if pid, exe, running := RunningServer(); running {
    if exe == "" { 拒绝 }                           // R2.1 身份不明
    if !srv.MatchesExe(exe) { 拒绝并打印两个目录 }   // R2.2
    srv = Server{Dir: filepath.Dir(exe)}            // 以运行进程为准
}

declared, err := srv.DeclaredVersionStrict()        // R2.6 读不到就拒绝
if err != nil { 拒绝 }
if srv.ProductVersion() == "" { 拒绝 }              // R2.7

if !hsr.Compatible(clientVer, declared) { 拒绝 }
rt.Validate()                                       // R2.8 端口必须有效
rt.CheckPorts(cfg.HTTPPort, cfg.GamePort)
```

### 2.5 `DeclaredVersionStrict`

新增严格版本：`Hotfix.json` 缺失、非法 JSON、或没有可识别版本号，一律返回错误。
原来的宽松版保留，**只用于展示**（界面里仍会退回目录名显示）。

### 2.6 `Runtime.Validate`

`HttpServer.Port` 与 `GameServer.Port` 必须在 1..65535。

### 2.7 界面与动作守卫

| 动作 | 新增拒绝条件 |
|---|---|
| `StopServer` | 游戏正在运行（R2.5） |
| `ServerUse` | 会话进行中 / 服务端在跑 / 游戏在跑（R2.4） |
| `Snapshot` | 新增 `ServerRun`：运行中服务端的 PID / exe / 目录 / 版本 / 是否与配置不一致 |

`ServerRun` 与 `Server` 的区别写在类型注释里：前者是**实际在跑的进程**，
后者是**配置指向的目录**。两者不一致时，服务端页会显示红色告警。

---

## 3. 测试

新增 5 个用例：

| 用例 | 断言 |
|---|---|
| `TestDeclaredVersionStrict` | 缺文件 / 非法 JSON / 无版本号 → 报错；正常 → 取最高版本 |
| `TestDeclaredVersionFallsBackToDirName`（已有） | 宽松版仍退回目录名（展示用） |
| `TestRuntimeValidate` | 端口 0 / 越界 / 负数 → 报错；正常 → 通过 |
| `TestMatchesExe` | 同目录匹配、忽略大小写、异版本目录不匹配、空路径不匹配 |
| `TestImagePath` / `TestImagePathInvalidPID` | 自身路径存在且以 .exe 结尾；pid 0 报错 |

---

## 4. 真机验证

| 场景 | 结果 |
|---|---|
| `ImagePath(自身 pid)` | 返回真实存在的路径（`TestImagePath` 在真机跑通） |
| 配置指向 4.7.0、运行中的是 4.6 | 启动被拒，错误里同时打印运行目录与配置目录 |
| Hotfix.json 不存在 | 启动被拒，提示「先单独启动一次服务端」 |
| 端口配成 0 | 启动被拒，不再等到超时 |
| 游戏运行中点「停止服务端」 | 按钮禁用；直接调 API 也会被拒 |

---

## 5. 已知限制

1. **`ImagePath` 对更高完整性级别的进程可能被拒**。这种情况下会走「身份不明 → 拒绝启动」
   分支，是保守选择：宁可拒绝，也不复用身份未确认的服务端。
2. ~~端口归属 PID 未实现~~ —— **已在 0.7.1 补上**。

   `MIB_TCPROW_OWNER_PID` 的 `dwOwningPid` 在偏移 20、`MIB_UDPROW_OWNER_PID` 在偏移 8，
   R3 的端点表读取只是丢掉了这个字段。现在：
   - 启动前：已在监听的端口，持有者必须是我们认定的服务端，否则拒绝并打印持有者的 exe 路径
   - 启动后：再校验一次端口归属，覆盖「检查通过后端口被抢走」的竞态
   - 界面：端口后面显示真实持有者 PID，不一致时有提示
3. `ServerRun.Version` 读的是运行进程所在目录的 exe 版本资源，而不是内存里的版本——
   若服务端在运行期间被替换文件，这个值会跟着变。属于极端场景，不额外处理。

