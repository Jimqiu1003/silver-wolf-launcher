# R3 验收报告 — 网络可靠性

日期：2026-11-30
分支：`stabilization/0.7.0`
目标：**代理停止不能因为空闲连接或上游超时永久阻塞。**

约束：不重写 Cyrene patchproxy。以下改动都是定点修复，文件结构与调用关系未变。

---

## 1. 审查发现的缺口

| R3 要求 | 改前状态 |
|---|---|
| 校验 HTTP BindAddress / PublicAddress | **不校验** |
| 校验 GameServer BindAddress / PublicAddress | **不校验**，且 `Runtime` 根本没读 `GameServer.PublicAddress` |
| 全部符合 Loopback-only | 只在文档里写着，代码里没有任何检查 |
| 删除 UI 中硬编码 `LoopbackOnly=true` | 界面永远显示「符合设计」，哪怕配置指向 LAN IP |
| 改进 `Proxy.Stop` | 只关监听器，然后 `wg.Wait()` |
| 跟踪并关闭活跃连接 | **不跟踪** |
| Dial / HTTP / 连接超时 | `net.Dial` 无超时；`http.Transport` 无任何超时 |
| TCP half-close | 双向 `io.Copy` 后直接等对方，不传 EOF |
| WaitGroup 生命周期竞态 | `wg.Add(1)` 在 `Stop` 可能已 `Wait` 之后执行 |
| 8 MiB 响应体截断 | `io.ReadAll(LimitReader(body, 8<<20))` 超限**静默截断**后当完整响应发回 |
| TCP/UDP 就绪共用 deadline | 两次独立超时，最坏等 2×timeout |

最严重的一条是 `Stop`：

```go
func (p *Proxy) Stop() {
	p.stopOnce.Do(func() { p.ln.Close() })
	p.wg.Wait()      // ← 空闲 keep-alive 连接的 handler 卡在 ReadRequest 上
}
```

只关监听器不会影响已经建立的连接。游戏/浏览器的 keep-alive 连接发完握手就不说话，
对应 handler 一直阻塞在 `http.ReadRequest`，`wg.Wait()` 永远返回不了 ——
会话卡死在「正在收尾」，`--private` 进程不退出，会话锁也不释放。

---

## 2. 改动

### 2.1 连接跟踪 + Stop 主动关闭（R3.7 / R3.8）

`Proxy` 增加 `conns map[net.Conn]struct{}`、`mu`、`closed`。

- accept 时登记连接；handler 返回时注销
- `Stop` 在锁内：置 `closed`、关监听器、**逐个关闭所有连接**，然后才 `wg.Wait()`
- `wg.Wait()` 外包一层 `stopTimeout`（5s）：万一某个 handler 卡在不可中断的系统调用上，
  不能让整个进程陪着等

### 2.2 WaitGroup 竞态（R3.11）

`wg.Add(1)` 与 `closed` 检查放进**同一把锁**。`Stop` 也在这把锁内置 `closed`，
因此 Add 不可能发生在 Wait 之后——这正是 `sync.WaitGroup` 文档禁止的用法。

### 2.3 超时（R3.9）

| 位置 | 改前 | 改后 |
|---|---|---|
| 隧道 `net.Dial` | 无超时 | `DialTimeout(10s)` |
| `http.Transport.DialContext` | 未设置 | `Dialer{Timeout: 10s}` |
| TLS 握手 | 未设置 | 10s |
| 等上游响应头 | 未设置 | 20s |
| 空闲连接 | 未设置 | 30s |

### 2.4 TCP half-close（R3.10）

隧道两个方向 `io.Copy` 结束后调用 `CloseWrite()`，把 EOF 传给对端。
`bufferedConn` 增加 `CloseWrite()` 透传——否则 CONNECT 路径上的半关闭拿不到底层连接。

### 2.5 8 MiB 截断（R3.12）

原来读 `LimitReader(body, 8<<20)`：超过 8 MiB 就**截断**，然后照样把
`ContentLength` 设成截断后的长度发回客户端——静默产出损坏的 JSON/HTML。

改为读 `maxPatchBody+1`，超限时明确返回 502 并记录事件。
**宁可失败，不可静默损坏。**

### 2.6 Loopback 校验（R3.1–R3.5）

`Runtime` 新增 `GamePublicAddress` 字段（原来没读），并新增 `ValidateLoopback()`：
四个地址必须都是 `127.0.0.1` / `localhost` / `::1` 之一，否则报错并列出是哪几项不合格。

`StartPrivate` 在 `rt.Validate()` 之后调用它——这是**硬校验**，不是提示：
配成 LAN IP 时客户端会被指到那个地址，本地代理不在路径上，ADR-006 的链路设计直接失效。

### 2.7 去掉硬编码（R3.6）

`Net.LoopbackOnly` 改为读服务端配置算出来，并新增 `LoopbackMsg` 说明不合格原因。
网络页的标签会跟着变色。

### 2.8 共用 deadline（R3.13）

新增 `hsr.WaitPorts(ctx, httpPort, gamePort, timeout)`：算一个 deadline，两个端口共用。
原来的两次独立调用最坏要等 2×timeout，而且第一个超时后第二个还会再等满一轮。

---

## 3. 测试

新增 6 个用例：

| 用例 | 断言 |
|---|---|
| `TestStopClosesIdleConnections` | 建立一条不发数据的连接，`Stop` 必须在其后 `stopTimeout+3s` 内返回 |
| `TestStopIsIdempotent` | 重复 `Stop` 不 panic、不再等一轮 |
| `TestAcceptRejectsAfterStop` | Stop 后的新连接不会 panic 或挂住 |
| `TestValidateLoopback` | 全 loopback 通过；LAN IP / 空 / `0.0.0.0` / 域名均报错 |
| `TestWaitPortsSharesDeadline` | 两个端口都没监听时，总耗时必须显著小于两次独立超时之和 |
| `TestWaitPortsContextCancel` | 已取消的 context 立即返回 |

实测：`TestStopClosesIdleConnections` 耗时 **0.02s**——空闲连接被立刻关闭。
旧实现下这条用例会挂死（这正是它要防的）。

---

## 4. 已知限制

1. **`stopTimeout` 是兜底而不是保证**：超时后 `Stop` 返回，但极端情况下仍可能有
   goroutine 残留在不可中断的调用里。这类调用（如某些内核态 TLS 操作）无法从 Go 侧打断，
   只能保证**不阻塞会话**。
2. **`ResponseHeaderTimeout` 是 20s**：上游私服卡死时，单个请求最多挂 20s 才失败。
   对游戏登录流程来说这个值偏保守，但比无限等待好。
3. **loopback 校验只覆盖服务端 `Config.json` 的四个地址**，不校验客户端侧是否被改过。
4. **`maxPatchBody` 仍是 8 MiB**：只改了超限时的行为（失败而非截断），没有提高上限。
   提高上限意味着更大的内存峰值，而这类接口的响应远小于 8 MiB。
