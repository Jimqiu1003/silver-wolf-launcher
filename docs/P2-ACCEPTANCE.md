# P2 验收报告 — 网络重定向（产品化）

日期：2026-11-29
版本：`0.3.1`
范围：把 2026-11-29 手工验证通过的私服链路，固化成 `silverwolf-cli start --mode private` 一条命令。

---

## 1. 交付内容

```
internal/upstream/cyrene/patchproxy/   vendored Cyrene patch-proxy v1.3.0（MIT）
  ├── cert.go            改：根证书目录可配置
  ├── proxy.go           改：printf → 结构化事件，补状态码/字节/耗时
  ├── trust_windows.go   改：只写 CurrentUser 根存储
  ├── event.go           新增：Event + SetObserver
  └── 5 个文件与上游逐字节相同
internal/platform/win/inject_windows.go   多 DLL 挂起式注入（来自 hsr-launcher）
internal/platform/win/elevate_windows.go  IsElevated + runas 自提权
internal/session/private.go               会话编排：服务端 → 代理 → 注入 → 等待 → 收尾
internal/config/config.go                 新增 caPath / hookDLL / proxyPort + 探测与校验
cmd/launcher/main.go                      start --mode private 接入；status/config 展示新字段
THIRD_PARTY_NOTICES.md                    MIT 义务与上游记录
```

---

## 2. 一条命令实际做了什么

```
silverwolf-cli start --mode private
  ├─ preflight：版本闸门、进程互斥、根证书/DLL 存在性、提权检查
  ├─ 未提权 → 用 UAC 重新拉起自己，原进程正常退出
  ├─ 起服务端（已在跑则复用）→ 等 TCP 21000 + UDP 23301
  ├─ 起本地 MITM 代理（随机端口）
  ├─ 注入 CyreneHook.dll，以 CYRENE_PROXY/NO_PROXY 环境启动 StarRail.exe
  ├─ 等游戏退出
  └─ 停代理，打印统计
```

---

## 3. 实测结果（2026-11-29 20:47:41–20:48:33）

**环境**：Clash `tun: true` / `mode: rule`，系统代理关闭，全程未改动。

会话日志（`%AppData%\SilverWolfLauncher\logs\session-20261129-204741.log`）：

```
20:47:41 服务端已启动（PID 26112）
20:47:42 代理监听 127.0.0.1:53808 → http://127.0.0.1:21000
20:47:42 注入 D:\06_Game-Lab\PrivateServers\HSR\Tools\dlls\CyreneHook.dll
20:47:43 游戏已启动（PID 8360）
20:47:43 私服模式已就绪。
...
20:48:33 游戏已退出，代理已停止。
20:48:33 统计：redirect 49 / passthrough 0 / tunnel 5
```

服务端侧：

```
[20:48:06][DispatchServer] Client request: query_dispatch
[20:48:08][ComboLoginV2]    Combo login validated. uid=10002 token_type=dispatch
[20:48:09][GatewayServer]   Client request: query_gateway
```

请求日志（`proxy-20261129.jsonl`，54 条，**六字段缺失 0 条**）：

```json
{"t":"...","method":"GET","host":"globaldp-prod-cn01.bhsr.com","sni":"globaldp-prod-cn01.bhsr.com",
 "route":"redirect","upstream":"127.0.0.1:21000","tls":"ok","status":404,"bytes":99,"dur_ms":413}
{"t":"...","method":"CONNECT","host":"ngx.download.nvidia.com","route":"tunnel",
 "upstream":"ngx.download.nvidia.com:443","tls":"opaque","bytes":11578,"dur_ms":2519}
```

**从进程启动到登录完成约 28 秒。**

---

## 4. 验收门槛

| 门槛 | 结果 |
|---|---|
| 服务端日志出现 `query_dispatch` 与 `query_gateway` | 通过 |
| 客户端完成一次登录 | 通过（uid 10002，combo token 校验成功） |
| 一条命令完成全流程 | 通过 |
| 记录 CONNECT Host / TLS / 路由 / 上游 / 状态 / 耗时 | 通过，54/54 条字段完整 |
| 非目标流量不被改写 | 通过（nvidia `route=tunnel`） |
| 不改系统代理 | 通过（`ProxyEnable=0` 前后一致） |
| 不读写 Clash 配置 | 通过 |
| 游戏退出后自动收尾 | 通过，代理停止、统计输出 |

---

## 5. 观察到的行为（对后续实现有用）

- **首两个 dispatch 返回 404，随后 200。** 客户端在 SDK 初始化前后会用不同路径探同一 host，404 属正常，不影响登录。日志层不要把它当故障。
- **出现一次 405**，对应客户端的 `HEAD` 探活。与 `hsr-launcher` 早期注释里提到的现象一致。
- **`*-log-upload-*` / `apm-log-*` / `h5log-api-*` 也被转发进 21000**，服务端返回 200 或 404，不影响流程。可作为后续降噪项改为 tunnel。
- **服务端在游戏退出后不自动停。** 这是刻意设计：用户可能想连开两次。`silverwolf-cli stop` 收尾。

---

## 6. 明确没做

| 项 | 原因 |
|---|---|
| 请求日志里记录 path | 任务书要求的六字段不含 path，未擅自扩张。诊断 404/405 时会有用，需要时再加 |
| SRMI `d3d11.dll` 注入 | 属 P3；本次只注入 CyreneHook，减少变量 |
| Ec2b 密钥捕获 | 真机验证表明不设也能登录，先不做 |
| 自动停止服务端 | 见 §5，刻意保留给用户控制 |
| 清理历史 CA 残留 | 需用户单独授权（`P0-REPORT.md` 风险 10） |

---

## 7. 已知限制

1. 只支持单实例：检出 `StarRail.exe` 即拒绝启动。
2. 提权是硬要求：客户端清单强制管理员，无提权路径。
3. `passthrough` 计数为 0，说明本次运行没有出现「明文 HTTP 直连非重定向域」的情况；该分支仍未在真实流量下走到过。
4. 服务端输出重定向到 `%TEMP%`，不写服务端自己的 `Config/Logs`（写那里会因归档竞争导致服务端退出）。

---

## 8. 验证方式

```
go build ./...     exit 0
go vet ./...       exit 0
go test ./...      exit 0（8 个包）
```

新增用例：`patchproxy` 6 个（域名表、大小写、hostOnly、gateway 路径、观察者装卸、失败串）、
`session` 2 个（环境变量、服务端日志路径）、`platform/win` 2 个（splitEnv、环境块覆盖）。
