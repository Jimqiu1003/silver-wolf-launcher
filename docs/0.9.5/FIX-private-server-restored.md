# 私服回落官服：已修复（2026-12-02 冻结）

## 结论

客户端 4.7.0 能重新进入本地私服，**根因是我们自己代码里的两处回归**，不是客户端变严、也不是服务端缺路由。

服务端日志已走完全部七个环节，并进入游戏数据层：

```
18:03:37  [DispatchServer] query_dispatch
18:03:37  [ComboLoginV2]   Combo login validated. uid=10002 token_type=dispatch token_len=64
18:03:37  [GatewayServer]  query_gateway
18:08:44  [GameServer]     New connection from 127.0.0.1:55383
18:08:44  [GameServer]     Accepting game handshake. conv_id=1 enet=255
18:08:44  [GameServer]     PlayerGetToken accepted. uid=10002 token_type=combo
18:08:45  [GameServer]     127.0.0.1:55383 key exchange successful
18:08:45  [DailyActive]    uid 10002: daily window 20261130 -> 20261202 (nonce 0), quests [...]
```

## 两处修复

### 1. 移除 HEAD→GET 补偿（决定性）

`internal/upstream/cyrene/patchproxy/proxy.go`

曾把 `HEAD /query_gateway` 改写成 `GET` 发出去，理由是「`MapGet` 不映射 HEAD，405 会被读成服务不可用」。**这个判断是错的**：

- 客户端把 405 当作「HEAD 不支持，请走正式 GET」的信号，随后发出带 `version` 的正式请求；
- 改成 200 之后，客户端认为探活已拿到结果，**不再发正式 GET**，于是拿不到 gateway 数据、不发起 UDP 握手；
- 现场证据：失败时服务端只收到一次 `No local hotfix found for version: `（version 为空 = HEAD 特征），且 `ComboLoginV2` 完全没有出现。

反证：回滚到 `175aa47`（11-30，无任何 HEAD 处理），用**同一份客户端、同一份服务端**走完了全部七环节。

### 2. `security_file` 本地缓存（消除外部依赖）

- 客户端在 `query_dispatch` 之前必须先拿到 `/query_security_file?file_key=<版本>`，拿不到就中止整条登录流程（连 SDK 登录页都不请求）；
- March7thHoney 4.7.0 没有该路由，只能回 404；
- 官方该接口返回 30021 字节签名 blob。**实测同一 file_key 连续三次请求字节完全一致**（`sha256=84A5EECC2BEEC328...`），即按版本固定、无 nonce，可以安全缓存重放。

缓存位置：`%AppData%\SilverWolfLauncher\cache\security\<file_key>.json`，文件名即 `file_key`，代理按 `file_key` 查表后直接应答，不再访问上游。

> 附带结论：Clash 打开系统代理时，连代理自己的 Go 客户端请求该接口都会被重置；关闭后立刻恢复 200。缓存化之后，启动私服不再依赖这个外部前提。

## 已否决的做法（勿重犯）

| 做法 | 为什么错 |
|---|---|
| `tunnelOnlyHosts` 让 `globaldp` 整主机透传 | dispatch 与 security_file 同主机，透传会把 dispatch 也送去官方，客户端拿到官方 gateway 并进官服 |
| 本地返回 `200 + 空 body` | 客户端不继续也不退出，它校验内容而非状态码 |
| HEAD→GET 补偿 | 见上，破坏 gateway 正式请求 |
| 删除 `config.ini` 的 `plugin_*` 行 | 游戏进程完全起不来，已回滚 |

## 冻结基线

| 项 | 值 |
|---|---|
| `bin\silverwolf-cli.exe` | 18382336 字节，2026-12-02 18:02:34，sha256 前缀 `1BDD1966DC3008B5` |
| `bin\SilverWolf.exe` | 24798720 字节，2026-12-02 18:02:35，sha256 前缀 `9A8565C676431E8D` |
| 安全文件缓存 | 30021 字节，sha256 前缀 `84A5EECC2BEEC328`，file_key `CNPRODWin4.7.0` |
| 相对 `57c134a` 的改动 | 29 files changed, 1891 insertions(+), 535 deletions(-) |

未提交到 git（项目规则：无明确要求不提交）。

## 复现步骤

1. 确认 `%AppData%\SilverWolfLauncher\cache\security\CNPRODWin4.7.0.json` 存在（30021 字节）；
2. `bin\silverwolf-cli.exe start --mode private`（会请求提权）；
3. 等 dispatch / ComboLogin / gateway 出现；
4. 在客户端界面点「点击进入」，随后应出现 `New connection` + `key exchange successful`。

## 未覆盖

- 仅在 `CNPRODWin4.7.0` + March7thHoney `prod-4.7.0` 上验证过；
- `cache-through` 的端到端（游戏实际进服）需要管理员权限，本机 UAC 被取消过两次，因此只用 `TestLiveCacheThroughWrites` 对真官方验证了「转发 → 落盘」，未在同一轮里跑完整的游戏进服。

## 自动抓取（cache-through）

缓存不再是"必须预先准备好"的东西：命中直接重放，**未命中就转发上游，成功后自动落盘**。

这样不必猜 `file_key` 的命名规则（前缀可能随渠道变）——客户端升级后新 key 的第一次请求会顺手把内容抓下来，下次启动直接命中。

实现要点：

| 项 | 说明 |
|---|---|
| 落盘位置 | `<AppData>/SilverWolfLauncher/cache/security/<file_key>.json`，文件名即 file_key |
| 原子写入 | 先写 `.tmp` 再 `rename`，避免下次启动读到半截文件 |
| 只缓存 200 | 错误页/重定向落盘会让下次拿着假内容当真清单重放，比没有缓存更糟 |
| 路径安全 | `safeCacheKey` 只允许字母数字点下划线连字符且不得以点开头，防 `../` 写到目录外 |
| 失败不影响主流程 | 缓存写不进去只是"这次没缓存上"，响应照常返回客户端 |
| 诊断 | 缓存动作写到缓存目录下的 `silverwolf-security-cache.log`（目录未设时落到 `%TEMP%`） |

### 踩过的坑（第二条容易重犯）

第一条修复时，`cacheThrough` 只加进了「删除 Accept-Encoding」的条件，**没加进真正读取 body 的那个块**：

```go
// 错：body 被流式转发出去，从没进过内存，自然无法落盘
if (patching && isTextContent(ct)) || capture {
// 对：
if (patching && isTextContent(ct)) || capture || cacheThrough {
```

表现是「请求成功、日志显示 200、但缓存文件永远不出现」，且因为不进入该块，连诊断日志都不会写——排查时容易误判成权限或路径问题。`security_through_test.go` 已用 httptest 覆盖这条链路（MISS→转发→落盘→命中，非 200 不落盘，无目录时行为不变）。

### 不需要提权的验证方式

```powershell
$env:SILVERWOLF_LIVE_PROBE='1'
go test ./internal/upstream/cyrene/patchproxy/ -run TestLiveCacheThroughWrites -v
```

对真官方请求一次，断言自动落盘且内容是合法 JSON（实测 30021 字节、`retcode=0`）。
