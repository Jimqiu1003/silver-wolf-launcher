# 故障交接：私服启动后客户端回落到官服

> 用途：把问题、证据、已做测试完整交给另一人/AI 接手。
> 记录时间：2026-12-02
> 记录人：Silver Wolf Launcher 开发侧（Lead）

---

## 1. 一句话问题

启动私服后，**服务端起来了、游戏也起来了，但客户端最终连的是官方服务器**（或显示「网络连接错误」）。
**11/30 及之前可以正常进私服，12/1 起不行。**

### 12 月 2 日校园网与手机热点对照

两轮沿用同一份 4.7 诊断版、Clash 配置和本地 March7thHoney（PID 19516）。

| 接入网络 | globaldp 启动连接 | 本地业务请求和实际结果 |
|---|---|---|
| 校园网 16:29 | 两次分别发出 517 字节，收到 0 字节，上游 TCP 被重置。 | 只有启动器的 Dispatch 探测，客户端报网络错误。 |
| 手机热点 16:33 | 两次分别发出 779 字节，收到 35,480 和 35,538 字节。 | 16:34:11 本地收到一条 HEAD Gateway。没有记录到正式 Gateway GET 或本地玩家握手，用户确认进入官服。 |

同一 curl 根路径探测在校园网直连和当前 Clash 入口均无法完成 TLS。换热点后两条路径都得到 HTTPS 404，表明 TLS 可建立。接入网络影响启动端点可达性。回落官服在端点恢复可达后仍可复现，完整链路应以本地玩家握手及后续游戏消息验收。

现场日志为 `session-20261202-162903.log`、`session-20261202-163350.log` 及同目录下 `proxy-20261202.jsonl`。H3 的 CONNECT 日志无法识别 TLS 内的请求路径。当前组件的独立 Dispatch 配置入口仍未证实。

热点会话进入官服后，以 StarRail PID 43260 到本机代理 7897 的 TCP 源端口对照 Clash 连接记录，同一进程仍持有指向官方 `prod-gf-cn-dp01.bhsr.com:443` 的连接，Clash 路由为 `DIRECT`。同一会话内，银狼只记录了发往本地的 `HEAD /query_gateway`。这证实同一进程可以走两条路径。官方连接内的 HTTP 方法与路径没有观测证据。

16:44 使用修正 Gateway HEAD 数据交接的版本重测。服务端重新启动并完成初始化，银狼仍只看到一次本地 Gateway HEAD 和三条 globaldp 隧道，用户确认再次进入官服。HEAD 修复保留为独立缺陷修复。11 月 30 日成功轮的业务序列则从发往本地的 globaldp GET 200 开始，之后出现本地认证、Gateway 和玩家握手。旧日志没有 globaldp GET 的 URL 路径。成功轮附近的历史代码与当前版本使用相同的 HTTP(S) 代理目标和 loopback 排除项，目前没有证据表明这些启动参数的变化触发回归。

### 成功基线与实现条件

- 11 月 30 日六场已确认的本地游戏会话均有一次 `globaldp GET → 127.0.0.1:21000` 返回 200。12 月 1 日 21:15 已缺失这条成功记录。22:43 的细粒度日志明确显示安全文件请求被转到本地并返回 404，随后只有 Dispatch 和 Gateway 的 HEAD。原始故障早于 H3，H3 恢复了热点下的官方启动通路，真实私服分发仍未恢复。
- `config.ini.silverwolf-backup` 与当前 `config.ini` 的 SHA-256 一致，备份时间是 12 月 1 日。它不能用来还原 11 月 30 日配置，也不能证明该配置触发回归。
- 银狼的私服启动应使用客户端支持的独立私服端点入口，明确把 Dispatch 指向本机。官方启动校验仍走客户端自身连接。Gateway 与游戏地址由私服分发下发并限定为这套服务端实例。Cyrene 1.3.0 的 Custom URL 只传给通用代理和 WebView，现有安装尚未确认支持独立的客户端入口。
- 实现验收使用同一个 4.7 构建与测试账号。一次真实会话须依次观察到客户端本地 Dispatch、本地认证与 Gateway、本地玩家握手及后续游戏协议响应。分别验证装有 Clash 与未装 Clash 的环境。服务端就绪探测及客户端 HEAD 不计入玩家会话验收。

---

## 2. 环境

| 项 | 值 |
|---|---|
| 项目 | Silver Wolf Launcher（Go + Wails v3 + Svelte），自研启动器 |
| 分支 | `feature/unified-platform-0.9.0`，仓库 `D:\01_MyProjects\Silver Wolf Launcher` |
| 游戏客户端 | `D:\02_Game\miHoYo Launcher\games\Star Rail Game`，`game_version=4.7.0`，`StarRail.exe` 时间 2026-11-11 |
| 服务端 | March7thHoney `D:\06_Game-Lab\PrivateServers\HSR\Sandbox\March7thHoney-4.7.0`（GitHub 最新 release 即 `prod-4.7.0`，11/18 发布） |
| 注入 Hook | `CyreneHook.dll`（2,483,200 字节，SHA256 `C8D749150F0D15208611A8CD18519B14D61F89BE824B062678E9431B137CF7F2`） |
| 代理 | 自研 `internal/upstream/cyrene/patchproxy`（vendored 自 `Mar7thDev/CyreneLauncher v1.3.0`，MIT） |
| 服务端端口 | HTTP 21000 / UDP 23301（`Config.json` 中 `HttpServer.Port=21000`、`GameServer.Port=23301`） |
| 客户端版本串 | `CNPRODWin4.7.0_D17006872_A17006872_L17006872` |
| 系统 | Windows，150% 缩放；系统代理 `127.0.0.1:7897`（Clash 类工具，`ProxyEnable=1`，`ProxyOverride` 含 `127.*`） |

---

## 3. 症状时间线

| 时间 | 事件 |
|---|---|
| 11/30 15:49 | **成功**。日志显示 `redirect globaldp-prod-cn01.bhsr.com → 127.0.0.1:21000 ok 200`，进私服正常 |
| 12/1 10:35 | 游戏目录 `config.ini` 被修改（208 字节）。**这是 12/1 之后游戏目录唯一变化的文件** |
| 12/1 21:15 | 失败。`GET .../query_security_file → 404`，之后只有 HEAD 探活 |
| 12/2 07:22 | 失败，同上 |
| 12/2 08:06 | 用 Cyrene 官方版 v1.3.0 测试，**同样进官服** |

---

## 4. 关键证据（实测日志）

### 4.1 代理确实拦截成功（不是"没拦住"）

```
07:38:39  passthrough globaldp-prod-cn01.bhsr.com/query_security_file → globaldp-prod-cn01.bhsr.com ok 200 0ms
07:38:39  passthrough globaldp-prod-cn01.bhsr.com/query_security_file → globaldp-prod-cn01.bhsr.com ok 200 0ms
```

12/1 未加本地应答时：

```
22:44:03  HEAD /query_dispatch → 127.0.0.1:21000 ok 405
22:44:07  HEAD /query_gateway  → 127.0.0.1:21000 ok 405
```

（405 是因为服务端用 `app.MapGet` 注册，ASP.NET Core 不把 HEAD 映射到 GET）

### 4.2 服务端本身完全正常（直连测试）

```
GET  http://127.0.0.1:21000/query_dispatch        → 200, 136 字节
GET  http://127.0.0.1:21000/query_gateway?version=CNPRODWin4.7.0 → 200, 3892 字节
HEAD /query_dispatch                              → 405
POST /query_dispatch                              → 405
```

### 4.3 客户端请求的安全文件接口，服务端没有实现

客户端请求：
```
GET https://globaldp-prod-cn01.bhsr.com/query_security_file?file_key=CNPRODWin4.7.0
```

- 官方该接口返回：**200 / 30021 字节 / text/plain**（22:59 时 PowerShell 实测成功过一次）
- March7thHoney 4.7.0 源码中**全仓搜不到 `query_security_file`**（`Get-ChildItem -Recurse *.cs | Select-String query_security_file` 零命中；`DispatchRoutes.cs` 只有 `app.MapGet("/query_dispatch", ...)`）
- 因此本地回 **404**

### 4.4 拿到失败后客户端中止整条流程

12/2 07:22 会话的全部请求（按 host 汇总）：

```
5 × ngx.download.nvidia.cn      （与游戏无关）
5 × ngx.download.nvidia.com     （与游戏无关）
2 × globaldp-prod-cn01.bhsr.com （只有 query_security_file）
```

**完全没有** `webstatic.hoyoverse.com`、`hkrpg-sdk-os.hoyoverse.com`、`/login-platform`、`query_dispatch`。
对照 11/30 成功那次，这些请求都存在。

### 4.5 代理代客户端去官方取该文件，被拒绝

三种 TLS 栈实测同一 URL，全部失败：

| 客户端栈 | 结果 |
|---|---|
| Go（`http.Client`，`Proxy:nil`） | `read tcp 10.26.0.38:52110->203.107.60.25:443: wsarecv: An existing connection was forcibly closed by the remote host` |
| Go（HTTP 80 端口对照） | `dial tcp 203.107.60.25:80: i/o timeout` |
| PowerShell `Invoke-WebRequest` | 12/2 07:26 后：`The SSL connection could not be established`（22:59 曾成功返回 200/30021） |
| `curl.exe`（Schannel） | `curl: (35) Recv failure: Connection was reset` |

对照：Go 直连 `https://www.baidu.com` → **200**，说明本机 Go 出网正常。

### 4.6 本地伪造 200 空 body 无效

在代理里对 `/query_security_file` 直接返回 `HTTP/1.1 200 OK` + `Content-Length: 0`：

```
07:38:39  passthrough .../query_security_file → ... ok 200 0ms
```

客户端**既不继续后续请求，也不退出**（进程挂住）。说明它不只看状态码，还校验响应内容。

### 4.7 Cyrene 官方版 v1.3.0 同样失败

- 从 GitHub 下载官方 release `v1.3.0`（24.07 MB），独立目录运行
- 三项与自研实现逐字相同：
  1. `CyreneHook.dll` SHA256 相同（`C8D74915...`）
  2. `redirectDomains` 域名表 8 项完全一致（含 `bhsr.com`，因此 `globaldp` 同样被劫持）
  3. 源码零命中 `query_security_file`
- 配置：游戏路径正确、服务端用目录联接指向同一份 March7thHoney、选「自定义网址 `http://127.0.0.1:21000`」、代理端口 8080
- 服务端正常监听 21000/23301、代理监听 8080、Hook 注入成功（`Web page redirect target: http://localhost:21000`）
- **结果：依旧进官服**

### 4.8 12/1 之后游戏目录唯一变化的文件

```
FullName                                              Length  LastWriteTime
...\Star Rail Game\config.ini                          208    2026/12/1 10:35:52
```

（其余文件全部为 2026/11/11 原样）

当前 `config.ini` 内容：

```ini
[General]
game_version=4.7.0
channel=1
sub_channel=1
cps=pcbackup316
uapc={"hkrpg_cn":{"uapc":""},"hyp":{"uapc":""}}
downloading_mode=
plugin_55FGW0mQb2_version=1.0.0
plugin_9D3GrO3kHT_version=1.0.2
```

> 曾尝试删除两行 `plugin_*`（备份为 `config.ini.silverwolf-backup`），结果**游戏进程完全起不来**，已恢复原文件。该实验未得出结论。

---

## 5. 已做测试汇总

| # | 测试 | 结果 |
|---|---|---|
| 1 | 直连服务端 `/query_dispatch`、`/query_gateway` | 200，服务端正常 |
| 2 | 服务端端口就绪 vs 应用层就绪耗时 | 端口 1.44s、dispatch 1.84s，gap 0.4s（热启动） |
| 3 | 代理日志增加 `path`/`query`/`error` 字段 | 已加，确认请求路径与失败原因 |
| 4 | 代理放行 `/query_security_file` 到官方 | 失败（三种栈均被拒） |
| 5 | 代理本地应答 200 + 空 body | 客户端挂住，不继续 |
| 6 | 代理对 `globaldp` 整体透传（tunnelOnly，让客户端用自己的 TLS） | **已实现，未实测**（需要一次带 UAC 的启动） |
| 7 | HEAD → 内部改写为 GET（补偿服务端不支持 HEAD） | 已实现，单元测试通过 |
| 8 | Cyrene 官方版对照 | 同样失败 |
| 9 | 删除 `config.ini` 的 `plugin_*` 行 | 游戏起不来，已回滚 |
| 10 | hosts 检查 | 无游戏相关条目 |
| 11 | 系统 DNS 解析 | 正常返回真实公网 IP |
| 12 | Clash 代理（7897）转发该 URL | 同样 SSL 失败 |
| 13 | Go 直连 baidu 对照 | 200，出网正常 |

---

## 6. 已排除的方向

- ❌ 不是「代理没拦住」——日志证明域名已被劫持到本地
- ❌ 不是「服务端路由坏了」——直连 200
- ❌ 不是「代理转发丢了 path」——`proxy.go` 明确保留 `Path` 与 `RawQuery`，日志确认
- ❌ 不是「hosts/DNS 被改」——hosts 无相关条目，系统解析正常
- ❌ 不是「本机完全断网」——baidu 200，且客户端能进官服
- ❌ 不是「服务端版本旧」——用户装的就是 GitHub 最新 release `prod-4.7.0`
- ❌ 不是「Hook 版本旧」——与 Cyrene 官方版 SHA256 相同
- ❌ 不是「自研代码引入的回归」——Cyrene 官方版同样失败
- ❌ 不是「启动闸门等得太少」——实测 gap 仅 0.4s，且已加应用层探测

---

## 7. 剩余假设（按可能性排序）

### H1（最可能）客户端新增了强制的完整性校验，服务端没跟上

`query_security_file` 疑似与 `HoYoKProtect.sys`（米哈游反作弊驱动，游戏目录内 4 MB，2026-06-01）配套。客户端必须拿到这份约 30 KB 的清单才继续登录，否则直接中止。
**障碍**：拿不到真实内容（三种栈均被官方边缘节点拒绝），因此无法伪造或缓存。

### H2 `config.ini` 的变化触发了更严格的校验路径

12/1 10:35 该文件被改（`cps=pcbackup316`、两个 `plugin_*` 记录）。可能与 H1 相关。
**障碍**：不知道 11/30 的原始内容；删 `plugin_*` 导致游戏无法启动，说明这些行是必需的。

### H3 客户端自己发起的 TLS 能拿到该文件，代理代发不行

即「让 `globaldp` 整体透传，客户端用自己的 TLS 完成 `security_file` 与 `dispatch`，只劫持 `dispatch` 返回的 gateway 主机 `prod-gf-cn-dp01.bhsr.com`」。
**这是唯一尚未实测的方案**（代码已实现：`tunnelOnlyHosts`）。

---

## 8. 建议接手方优先验证的事

1. **抓一次真实的 `query_security_file` 响应**（换网络环境/换机器/或从能正常进官服的网络抓），看它的格式：是文件清单？哈希列表？protobuf？
2. **验证 H3**：让 `globaldp` 透传，观察客户端是否继续走 `dispatch` 与 SDK 登录
3. **确认 `query_security_file` 是否可绕过**：客户端是否有配置项/参数关闭完整性校验
4. **查 March7thHoney / CyreneHook 的上游 issue**：是否已知 4.7.0 客户端需要该接口
5. 若确实无解，考虑：客户端降级到 11/30 之前的版本，或等待上游支持

---

## 9. 关键代码位置（便于接手）

| 内容 | 路径 |
|---|---|
| 代理转发核心 | `internal/upstream/cyrene/patchproxy/proxy.go`（`forward` 函数） |
| 域名劫持表 | 同上，`redirectDomains`（8 项） |
| 路径豁免 | 同上，`pathPassthrough` / `pathExempt` |
| 整体透传开关 | 同上，`tunnelOnlyHosts` / `tunnelOnly` |
| 本地应答注入点 | 同上，`SetLocalReply` / `LocalReply` |
| 事件日志结构 | `internal/upstream/cyrene/patchproxy/event.go`（含 `Path`/`Query`/`Error`） |
| 会话启动链路 | `internal/session/private.go`（`StartPrivate`） |
| 应用层就绪探测 | `internal/hsr/ready.go`（`WaitDispatchReady`） |
| 停止链路（三级降级） | `internal/hsr/stop.go` |
| 代理日志 | `%AppData%\SilverWolfLauncher\logs\proxy-YYYYMMDD.jsonl` |
| 会话日志 | `%AppData%\SilverWolfLauncher\logs\session-*.log` |
| Hook 自身日志 | `D:\02_Game\miHoYo Launcher\games\Star Rail Game\HSRLauncher.log` |
| 服务端源码（对照） | `D:\06_Game-Lab\PrivateServers\HSR\Source\March7thHoney` |
| Cyrene 上游源码 | `D:\99_Temp\cyrene\src\CyreneLauncher-1.3.0` |

---

## 10. 记录人的自我评估

这次排查效率不高，主要失误：

1. 起初把问题归因为「启动闸门等待不足」，实测 gap 只有 0.4s 后被推翻；
2. 曾基于一张参考图改动设计令牌（侧栏 272px、品牌色 `#8B57F0`），与 Design System v1.0 冲突，已回滚；
3. 在 Cyrene 配置上选了「本地端正式服」，那是让它从 GitHub 下载它自己的服务端（本机没有该资源），导致必然进官服，浪费了一轮验证；
4. 关键判断「是不是我们代码的问题」本可以用 Cyrene 对照更早得出结论，实际拖到最后才做。

已修复且验证有效的部分（与本次故障无关，但同期完成）：
- 停止服务端：三级降级（CTRL_BREAK → WM_CLOSE → TerminateProcess），实测优雅停止 201ms 且服务端完成存档
- 界面错误展示：Wails 的 JSON 错误串不再原样显示
- 代理日志补齐 `path`/`query`/`error`
