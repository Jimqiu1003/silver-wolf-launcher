# P4 验收报告 — 服务端管理收尾

日期：2026-11-29
版本：`0.5.0`
范围：P1 之后剩下的服务端管理缺口——多版本切换、日志流、端口一致性守卫、运行配置展示。

---

## 1. P1 已经覆盖的（本次不重做）

`FindServers` 扫描、`ProductVersion`、`DeclaredVersion`（读 `Config/Hotfix.json`）、
`Start` / `StopGraceful`（`CREATE_NEW_PROCESS_GROUP` + CTRL_BREAK）、
`WaitTCP` / `WaitUDP`、客户端-服务端版本闸门。

---

## 2. 本次新增

```
internal/hsr/runtime.go       解析服务端 Config.json（只读）
internal/hsr/server.go        新增 ServerLogPath（从 session 迁来，唯一定义）
internal/session/private.go   preflight 增加端口一致性守卫
cmd/launcher/server.go        server list / use / info、logs [-f]
cmd/launcher/main.go          status 展示监听地址与可选版本
```

### 2.1 端口一致性守卫（本次最值钱的一项）

**问题**：私服会话会「等 TCP `<配置端口>` 就绪」。如果配置与实际绑定端口不一致，
等待会一直挂到超时（5 分钟），而现象只是「服务端没起来」——归因成本极高。

**做法**：启动前读服务端自己的 `Config.json`，比对 `HttpServer.Port` / `GameServer.Port`。
不一致直接拒绝启动，并给出带具体数字的修复命令。

实测（把配置改成 21001）：

```
$ silverwolf-cli start --mode private
错误: 端口不一致：配置里 dispatch/gateway 是 21001，服务端 Config.json 实际是 21000。
  改用 `silverwolf-cli config --http-port 21000 --save` 对齐，或修改服务端配置
```

拒绝发生在提权之前——不会弹 UAC 才发现问题。

### 2.2 多版本切换

```
$ silverwolf-cli server list
服务端目录  D:\06_Game-Lab\PrivateServers\HSR\Sandbox

    目录                       声明支持       端口                       数据库
    March7thHoney-4.7.0      4.7.0      HTTP 21000 / UDP 23301   sqlite  ← 当前
    March7thHoney-4.6        4.6.0      HTTP 21000 / UDP 23301   sqlite
```

`server use` 接受三种写法：完整目录名、去前缀版本号（`4.6`）、声明版本前缀（`4.7`）。

**切换时会把端口对齐到目标服务端的 `Config.json`**，这不是顺手而为——切到一个端口
不同的服务端却不更新配置，下一次启动就会撞上 §2.1 那个挂起。

切换后版本闸门立刻反映：

```
$ silverwolf-cli server use 4.6
已切换到 March7thHoney-4.6
客户端声明支持 4.6.0

$ silverwolf-cli status
  声明支持  4.6.0
  兼容      否（客户端 4.7 vs 服务端 4.6）
```

### 2.3 日志流

```
$ silverwolf-cli logs -n 6
[22:00:46][GameServer] New connection from 127.0.0.1:51103.
[22:00:46][GameServer] PlayerGetToken accepted. remote=127.0.0.1:51103 uid=10002 token_type=combo
[22:00:46][GameServer] 127.0.0.1:51103 key exchange successful
[22:00:49][<OnHandle>d__0] FiveDim response: cmd=2254, payload=0805
```

`-f` 持续跟随（4 Hz 轮询 + 偏移量续读）。实测追加两行后 1 秒内出现在输出里。

日志路径复用 `hsr.ServerLogPath`：`%TEMP%\silverwolf-<目录名>.out.log`。
**不能落在服务端自己的 `Config/Logs`** —— 它启动时会打包该目录，父进程持有句柄会导致它退出（P1 踩过）。

### 2.4 运行配置展示

```
$ silverwolf-cli server info
  监听      127.0.0.1:21000  UseSSL=false
  对外宣告  127.0.0.1  （loopback，客户端无需改写地址）
  游戏端口  23301
  服务器    March7th_Honey / Jim HSR 4.7 Sandbox
  数据库    sqlite / March7thHoney.db
端口与配置一致（HTTP 21000 / UDP 23301）
```

`对外宣告` 那一行是有意做进 UI 的：`PublicAddress` 是否 loopback 直接决定客户端要不要
改写地址（见 `docs/archive/P2-PROBE.md`）。它不是装饰性信息，是链路成立的前提。

---

## 3. 验收门槛

| 门槛 | 结果 |
|---|---|
| 面板能列出多个服务端版本并标出当前 | 通过（2 个，`← 当前`） |
| 能切换版本且版本闸门随之变化 | 通过（4.7.0 ↔ 4.6，兼容性判断同步更新） |
| 日志可查看、可跟随 | 通过（tail + `-f`，实测跟随生效） |
| 端口不一致时明确拒绝而非挂起 | 通过 |
| 运行配置可见（端口 / 服务器 ID / 数据库） | 通过 |
| 不改服务端目录下任何文件 | 通过（全部只读） |

---

## 4. 明确没做

| 项 | 原因 |
|---|---|
| 编辑服务端 `Config.json` | 服务端退出时会回写，改它等于和它抢文件；需要改配置应改服务端自己的入口 |
| SQLite 数据浏览 | 属于另一个功能面，且涉及写库风险 |
| 备份 / 还原 | `Ops\Scripts` 已有成熟脚本，本项目不重复实现 |
| 日志按级别过滤 | `--log-level` 之类由服务端自身控制，CLI 只做展示 |

---

## 5. 已知限制

1. 端口守卫依赖 `Config.json` 存在。缺失时启动会失败并报错（而不是带着未知端口继续等）。
2. `logs` 读的是 CLI 捕获的那份 stdout。若服务端由别的方式启动，这个文件不含内容——
   此时应看服务端自己的 `Config/Logs`。
3. 版本列表只扫 `cfg.ServerPath` 的父目录。服务端装到别处时，`config --server` 指过去后列表才完整。

---

## 6. 验证方式

```
go build ./...     exit 0
go vet ./...       exit 0
go test ./...      exit 0（10 个包）
gofmt -l cmd internal   空
```

新增 5 个用例：`Config.json` 解析、缺失配置报错、端口比对（一致 / HTTP / UDP 三路 + 0 表示不检查）、
`LoopbackPublic` 六种取值、日志路径不落在服务端目录内。
