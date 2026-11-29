# P2 真机验证报告

日期：2026-11-29 18:00–18:02（Asia/Shanghai）
条件：**Clash 保持 TUN + `mode: global` 全程未动，未改系统代理，未装任何新证书**
结论：**私服链路在真实客户端上完整打通，登录成功。**

---

## 1. 一次登录的完整证据链

服务端日志原文，按时间：

```
[18:00:53][DispatchServer]  Client request: query_dispatch
[18:01:27][ComboLoginV2]     Combo login validated. uid=10002 token_type=dispatch token_len=64
[18:01:27][GatewayServer]    Client request: query_gateway
[18:01:44][GameServer]       New connection from 127.0.0.1:55557.
[18:01:44][GameServer]       Accepting game handshake from 127.0.0.1:55557. conv_id=1 enet=255
[18:01:44][GameServer]       PlayerGetToken requested. remote=127.0.0.1:55557 account_uid=10002 token_len=64
[18:01:44][GameServer]       PlayerGetToken accepted. remote=127.0.0.1:55557 uid=10002 token_type=combo
[18:01:44][GameServer]       127.0.0.1:55557 key exchange successful
[18:01:44][DailyActive]      uid 10002: daily window 20261128 -> 20261129 (nonce 0)
[18:01:45][<OnHandle>d__0]   FiveDim response: cmd=2254, payload=0805
```

这是一条**完整登录**：dispatch → 账号校验 → gateway → KCP 连接 → 令牌通过 → 密钥交换成功 → 开始下发游戏数据。

客户端侧对应连接：

```
游戏 UDP   127.0.0.1:55557  →  服务端 UDP 127.0.0.1:23301
```

KCP 走的是 loopback。**TUN 全程开着，没有碰到它。**

---

## 2. 代理侧统计

```
CONNECT 总数        32
MITM 成功           27
tunnel（redirect=false）  5
转发到 127.0.0.1:21000   86
```

正式运行参数：

```
CYRENE_PROXY      127.0.0.1:58191
CYRENE_WEB_TARGET http://127.0.0.1:21000
注入             仅 CyreneHook.dll
系统代理          未改动（ProxyEnable=0，全流程）
```

---

## 3. 观察到的真实 host 清单

任务书要求「不得根据猜测编写 Dispatch 域名」。现在有了实测值，**不需要猜**：

| host | 路由 | 说明 |
|---|---|---|
| **`globaldp-prod-cn01.bhsr.com`** | MITM | **真实 dispatch 域名**，对应 `redirectDomains` 的 `bhsr.com` |
| `hkrpg-sdk-os.hoyoverse.com` | MITM | SDK 主接口 |
| `hkrpg-sdk-os-static.hoyoverse.com` | MITM | SDK 静态资源 |
| `sdk-os-static.hoyoverse.com` | MITM | |
| `webstatic.hoyoverse.com` | MITM | 网页静态资源 |
| `sg-public-data-api.hoyoverse.com` | MITM | |
| `abtest-api-data-sg.hoyoverse.com` | MITM | |
| `sg-hkrpg-announcement-api.hoyoverse.com` | MITM | 公告 |
| `sdk-log-upload-os.hoyoverse.com` | MITM | 日志上报 |
| `hkrpg-log-upload-os.hoyoverse.com` | MITM | 日志上报 |
| `apm-log-upload-v6.mihoyo.com` | MITM | APM 上报 |
| `h5log-api-dualstack.mihoyo.com` | MITM | H5 日志 |
| `ngx.download.nvidia.com` | **tunnel** | NGX/DLSS，与游戏无关，正确地未被改写 |

`redirectDomains` 的 `bhsr.com` / `hoyoverse.com` / `mihoyo.com` 三条后缀全部命中，**说明 Cyrene 那份域名表是对的**，无需增补。

日志上报类域名（`*-log-upload-*`、`apm-log-*`）也被转发进了 21000。服务端对它们返回错误但不影响登录。P2 落地时可以选择把这些 host 改为 tunnel，减少噪声——**这是优化项，不是阻塞项**。

---

## 4. 过程中发现的实际行为

- **客户端会重试 dispatch**：一次登录里 dispatch 被请求了 2 次（18:00:53、18:01:27 前后），gateway 1 次。日志层要把重试当成常态，不能当成异常。
- **有 `HEAD` 请求**：`HEAD https=true globaldp-prod-cn01.bhsr.com`。这与 `hsr-launcher` 注释里提到的「HEAD/405 类错误请求」吻合，说明客户端确实会用 HEAD 探活。
- **仍有流量出 public**：游戏进程有 2 条到 `2001:2::102/104` 的 IPv6 连接。属于非目标流量，在 TUN 下被 Clash 接管。**这是预期的**——loopback-only 约束只覆盖私服链路，不覆盖游戏自身的公网访问。

---

## 5. 对 P2 的结论

| P2 验收门槛 | 结果 |
|---|---|
| 服务端日志出现 `query_dispatch` 与 `query_gateway` | **通过** |
| 客户端进到登录画面并完成一次登录 | **通过**（uid 10002，令牌与密钥交换均成功） |
| Clash 全程保持开启（TUN + global 不变） | **通过**，未改任何设置 |
| 非目标流量不被改写 | **通过**（nvidia tunnel，`redirect=false`） |
| 系统代理恢复原值 | **不适用**——全程未修改 |

**方案 E（`CYRENE_PROXY` + CyreneHook）确认为主方案，无需退到方案 A。**
系统代理一次都没碰，浏览器在整个过程中不受影响。

---

## 6. 剩余工作（属于实现，不属于验证）

验证已完成，剩下的都是把已验证的东西接进产品：

1. **结构化日志层**（六字段）——上游只有 printf，本次统计就是我从 printf 里数的
2. 代理生命周期接进状态机（`ProxyStarting` 起、`Cleaning` 停）
3. 崩溃残留检测（虽然本方案不写注册表，但要防代理进程僵死）
4. 可选：把 `*-log-upload-*` / `apm-log-*` 加入 tunnel 名单，减少噪声
5. 端口从随机改为可配置（本次 `58191` 是随机的）

---

## 7. 现场清理

见下一节操作记录。本次试验产生的全部副作用：

```
服务端进程    由探针外部启动，试验后停止
游戏进程      试验后结束
代理进程      探针退出时自动 Stop，无残留
系统代理      ProxyEnable=0，全程未改（试验前即为 0）
证书          使用已装的 53BFFA96…（试验前已在），未新增
环境变量      仅存在于此进程的子环境，随进程结束消失
```
