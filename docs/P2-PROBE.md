# P2 可行性探针报告

日期：2026-11-29 12:29–12:32（Asia/Shanghai）
方式：起 M7H 4.7.0 + 临时 MITM 探针，用 curl 走完整链路。**未启动游戏，未改系统代理，未装证书。**
结论：**原「P2 核心是改写 gateway 地址」的推论被证伪；MITM 通路本身已验证可用。**

---

## 1. 环境

```
Clash Verge    enable_tun_mode=false / mode=rule / enable_system_proxy=true → 127.0.0.1:7897
               ProxyOverride 含 127.*
服务端         March7thHoney 4.7.0，1.0.0+d729daba96
               HttpServer 127.0.0.1:21000 / GameServer 127.0.0.1:23301
探针           %TEMP%\sw-probe，module swprobe + replace → D:\99_Temp\hsr-launcher
               调用 hsrlauncher/proxy（即 Cyrene patch-proxy 副本）
               CA 生成在探针自己的 ./patch/ 下，**未安装到任何证书存储**
```

服务端从进程启动到 21000 可连：**1.9 s**。

---

## 2. 实测结果

| # | 测试 | 结果 |
|---|---|---|
| 1 | 直连 `GET http://127.0.0.1:21000/query_dispatch` | 200，136 B base64 |
| 2 | 解码 dispatch | 101 B protobuf，`region.dispatch_url = http://127.0.0.1:21000/query_gateway` |
| 3 | 直连 `query_gateway` | 200，3892 B base64 → 2919 B protobuf |
| 4 | 解码 gateway | 含 `127.0.0.1`、varint `23301`、`March7th_Honey`、`http://127.0.0.1:21000/rpgsimulator/0/` |
| 5 | **经 MITM** `https://sdk.hoyoverse.com/query_dispatch` | 200，返回体**与直连逐字节相同** |
| 6 | 经 MITM `https://sdk.hoyoverse.com/query_gateway?...` | 200，3892 B，耗时 **16.5 ms** |
| 7 | 经 MITM `https://example.com/`（非白名单） | 200，2.0 s，`redirect=false`，纯 tunnel |
| 8 | 直连 `https://example.com/` 对照 | 200，2.3 s |

代理日志（实测原文）：

```
[req   ] CONNECT sdk.hoyoverse.com:443 redirect=true
[mitm  ] ok sdk.hoyoverse.com
[fwd   ] GET https=true sdk.hoyoverse.com -> 127.0.0.1:21000
[req   ] CONNECT example.com:443 redirect=false
```

服务端日志同步出现：

```
[DispatchServer] Client request: query_dispatch
[GatewayServer]  Client request: query_gateway
```

---

## 3. 被证伪的推论

上一版 `ARCHITECTURE.md` §4.2.1 写着：

> 推论（待 P2 验证）：私服链路的 HTTP 部分靠 MITM 改写 `query_gateway` 响应，把游戏服务器地址替换成 `127.0.0.1:23301`。

**不成立，也不需要。** M7H 的 `Config.json` 里 `HttpServer.PublicAddress` 与 `GameServer.PublicAddress` 都配成 `127.0.0.1`，所以：

- dispatch 返回的 `dispatch_url` **本来就是** `http://127.0.0.1:21000/query_gateway`
- gateway 返回的服务器地址**本来就是** `127.0.0.1` + `23301`
- 后续 KCP/UDP 直连 loopback，天然不进 Clash 的规则引擎

也就是说：**服务端已经把自己完整地宣告在 loopback 上，客户端不需要任何地址改写。** 这条线在 P2 里可以整段划掉。

---

## 4. P2 范围因此收窄

| 原工作项 | 修订 |
|---|---|
| 改写 gateway 地址 | **删除**，服务端已返回 loopback |
| MITM 转发 hoyoverse → 21000 | **已验证可用**，直接移植 |
| 出口直连不经 7897 | 已验证：`Transport.Proxy=nil` 生效，非白名单走 tunnel |
| 结构化日志六字段 | **仍需自建**，上游只有 5 条 printf，无 status/duration/bytes |
| 代理生命周期进状态机 | 仍需 |
| 系统代理残留检测 | 仍需（`ProxyEnable` 出现过 1→0 漂移） |

---

## 5. 唯一剩下的未知

**`StarRail.exe` 会不会真的走我们给的代理。**

11-27 的现象是游戏把 10~32 条连接送去 7897、本地代理只收到 3 条。本次实验证明代理本身没问题，那么剩下的解释只有一个：**CyreneHook 的覆盖面不足**，游戏有一部分请求没被 hook 住。

这一项**无法在不启动游戏的前提下验证**，需要用户批准一次真机测试。测试设计（待批准）：

1. 只起代理，系统代理**不动**，只设 `CYRENE_PROXY` 环境变量
2. 注入 `CyreneHook.dll`，不注入 SRMI 的 d3d11.dll（减少变量）
3. 观察代理日志与服务端日志：若 `query_dispatch` 出现在**服务端**，说明 hook 生效
4. 无论结果如何，退出时恢复全部环境

若 hook 覆盖不足，退到方案 A（系统代理接管），代价是游戏期间浏览器等应用也被带进 MITM。

---

## 6. 现场清理确认

```
March7thHoney   已停止，21000 已释放，无残留进程
系统代理        ProxyEnable=1 / ProxyServer=127.0.0.1:7897   （与实验前一致）
根证书          Cyrene 相关条目仍为 3，与实验前一致（探针 CA 未安装）
探针程序        %TEMP%\sw-probe\probe.exe，未进主仓
```

探针 CA 只存在于 `%TEMP%\sw-probe\patch\`，从未写入任何证书存储。
