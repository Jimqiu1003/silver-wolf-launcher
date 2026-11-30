# R1 验收报告 — 会话生命周期

日期：2026-11-30
分支：`stabilization/0.7.0`
范围：跨进程会话互斥、可观察会话状态、双模式互斥、异常路径处理。

---

## 1. 审查发现的缺口

| R1 要求 | 改前状态 |
|---|---|
| 跨进程会话互斥 | **不存在**。唯一的检查是「StarRail.exe 是否在跑」，而那要等游戏起来 |
| 可观察的会话状态 | **不存在**。`lifecycle.Machine` 只在会话进程的内存里 |
| `Running.Session` 反映真实状态 | 字段存在但**从未被赋值**，永远是 `false` |
| UI 启动按钮依赖会话状态 | 只看 `running.game`，即「游戏已经在跑」才禁用 |
| 官方服与私服互斥 | 只在游戏启动后靠进程名，启动前有竞态窗口 |
| UAC 取消 | 无感知，界面照常显示「未运行」 |
| 子进程异常退出 | 无感知 |
| 会话结束释放锁 | 没有锁 |

具体后果：连点两次「启动私服」会拉起两个会话进程；GUI 点私服、同时开 CLI，
两边都会往下跑，直到抢同一个端口才失败，而失败信息是「等待服务端就绪超时」。

---

## 2. 改动

### 2.1 跨进程独占锁（`internal/session/lock.go`）

对 `%AppData%\SilverWolfLauncher\session.lock` 以**共享模式 0** 打开，
第二个进程拿到 `ERROR_SHARING_VIOLATION` → `ErrSessionBusy`。

选文件锁而不是命名互斥体的理由：

- 进程被杀、崩溃、注销时由内核自动释放，不会留下要人工清理的僵尸锁
- 句柄关闭即释放，`defer` 就能覆盖所有返回路径

### 2.2 共享状态文件（同文件）

`session.state.json` 记录 `{mode, phase, pid, since, message, gamePid}`，
由会话进程写、界面读。

- 写入是原子的：先写 `.tmp` 再改名，读者不会看到半截 JSON
- 读到损坏文件按「没有状态」处理，不打断界面刷新

### 2.3 官方模式也走会话进程（`internal/session/official.go`）

原实现是界面直接 `exec launcher.exe`，界面自己不持有任何会话状态。
后果：官方服开着的时候再点「启动私服」不受任何阻拦。

现在官方模式通过 `--official` 子进程运行，与私服**共用同一把锁**：

```
silverwolf.exe --private   私服会话（会自己再提权一次）
silverwolf.exe --official  官方会话（不需要提权）
```

官方会话在启动器退出后继续持锁，直到 `StarRail.exe` 也消失——
否则点完「开始游戏」就关掉启动器，会话就提前结束了。

### 2.4 锁的取得时机

放在**提权检查之后**。原因：未提权时进程会把工作交给提权后的自己并立即退出
（`ErrRelaunching`），那时拿锁没有意义，反而会和真正干活的进程抢。

### 2.5 界面

- `Running` 增加 `sessionMode` / `sessionPhase` / `sessionPid` / `sessionMsg`
- `activeSession()` 的判据是「状态文件存在 **且** 其中 PID 还活着」——
  只信文件不行，会话被强杀会留下陈旧状态，会把界面永久锁死在「有会话」
- 首页在有会话时显示一条状态带（模式 · 阶段 · 说明 · PID）
- 两个启动按钮都依赖 `running.session`

---

## 3. 测试

新增 8 个用例：

| 用例 | 断言 |
|---|---|
| `TestLockExclusive` | 同进程连续取锁，第二次必须 `ErrSessionBusy`；释放后可再取 |
| `TestLockReleaseIsIdempotent` | 重复释放、空指针释放都不 panic |
| `TestLockAcrossProcesses` | **真起一个子进程持锁**，父进程必须取不到 |
| `TestStatusRoundTrip` | 写入 / 覆盖写 / 读取 / 清除，`Since` 自动填充 |
| `TestReadStatusToleratesCorruptFile` | 半截 JSON 按「无状态」处理 |
| `TestActiveSessionIgnoresDeadPID` | 状态文件里的 PID 已死 → 判为无会话并清除 |
| `TestActiveSessionRecognizesLivePID` | 活着的 PID → 判为有会话，字段正确 |
| `TestActiveSessionWithoutStatus` | 无文件 → 无会话 |

`TestLockAcrossProcesses` 的做法：用 `os.Args[0]` 起自己的测试二进制，
子进程持锁后写一份 `phase=holding` 的状态当标记，父进程等到标记再断言。

---

## 4. 真机验收

### 4.1 锁被占用时，提权后的会话必须被拒绝

持锁探针（`.local/holdlock`，非产品代码）占住锁后，以提权方式启动 CLI：

```
探针持锁 pid=2860
提权 CLI → 耗时 2.6s，退出码 1
输出：错误: 已有会话在运行
March7thHoney 被启动: False
StarRail 被启动: False
```

**关键点：拒绝发生在任何副作用之前**——没有起服务端、没有起游戏，
而不是像以前那样跑到端口冲突才失败。

### 4.2 失败要快

2.6 秒，其中大部分是 UAC 与进程启动开销。锁检查本身在 preflight 之后立即执行。

### 4.3 陈旧状态不会锁死界面

探针被强杀后状态文件残留（`phase=holding`，PID 已死）。
`activeSession()` 会把它判为陈旧并清除——由 `TestActiveSessionIgnoresDeadPID` 覆盖。

---

## 5. 已知限制

1. **界面与子进程之间有约 1 秒的空窗**：界面拉起子进程后立刻写一份占位状态
   （`phase=starting`，PID 为子进程），子进程接管后再覆盖。若 UAC 被取消，
   占位状态的 PID 会失效，界面下一轮刷新就会判为无会话。窗口内再点一次，
   两个子进程会各自去抢锁，仍只有一个能成功——**锁是最终保证，占位状态只影响提示**。
2. **锁是「登录会话」级的**：同一用户的不同会话（比如快速用户切换）共享同一份
   `%AppData%`，因此会互相排斥；不同用户各有一份，互不影响。这是期望行为。
3. 官方模式等待的是「启动器退出 + 游戏退出」。若用户既不开游戏也不关启动器，
   会话会一直占着锁，界面显示「官方服 · 运行中」。这是真实状态，不是卡死。

---

## 6. 验证命令

```
gofmt -l cmd internal .        空
go build ./...                 exit 0
go vet ./...                   exit 0
go test ./...                  exit 0（12 个包）
npx svelte-check               0 errors, 0 warnings
pwsh -File .\build.ps1         两个产物均生成
```
