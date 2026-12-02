# 银狼网络架构 · Rust 第一阶段

## 1. 回归基线

11 月 30 日的成功会话在本地 Dispatch 之后记录了认证、Gateway 和玩家握手。12 月 2 日的热点测试恢复了官方启动 TLS，本地只有启动器的 Dispatch 探测与客户端的 Gateway HEAD。仅监听端口、HTTP 探测应答和实际玩家接入是三个不同的状态。

## 2. 模块边界

Go 负责进程和端口归属校验、服务端生命周期、启动取消及既有 Windows 接口。Rust 负责启动前的本地 HTTP 就绪探测。两者通过同目录的 `silverwolf-network.exe probe-dispatch PORT TIMEOUT_MS` 交接，退出码 0 表示本地 HTTP 200 且响应非空。纯 Go 构建在同目录缺少助手时使用等价回退，已存在的助手失败会直接返回错误。构建脚本将助手与两个启动器二进制放入同一个 `bin` 目录。

## 3. 网络路径与配置

就绪探测固定请求 `http://127.0.0.1:PORT/query_dispatch`，始终直连并拒绝重定向。原有 `globaldp` 启动域名以端到端 TLS 透传处理。后续客户端接线需要使用客户端明确支持的独立私服入口，由本地 Dispatch 发布 Gateway 和游戏地址，并让官方启动校验继续使用客户端自身连接。

## 4. 迁移边界与预期差异

工作树基于原仓库已提交的 `57c134a`。用户工作区的未提交内容留在原处。原提交仅有 TCP/UDP 端口闸门，本分支增加应用层就绪闸门。Go 调用 Rust 子进程以避免把 Windows 会话、回调和取消语义塞进 cgo 函数桥。Go 回退也使用相同的 HTTP 判定；进程启动成本在每次私服启动中只发生一次。

## 5. 验证与交付

- `cargo test --locked --manifest-path network/Cargo.toml` 验证初始 404、空响应、分块传输及重定向。
- `cargo clippy --locked --manifest-path network/Cargo.toml --all-targets -- -D warnings` 校验 Rust 实现。
- 设定 `SILVERWOLF_TEST_NETWORK_HELPER` 指向已构建的助手，再运行 `go test ./internal/hsr -run TestDispatchReadinessContract -v`，对同一组 HTTP 场景运行 Go 与 Rust。

## 6. 后续接线与验收条件

这一阶段没有可用的 4.7 客户端独立 Dispatch 配置入口，Rust 组件只能验证服务端就绪。最终验收需要同一真实会话依次出现客户端发出的本地 Dispatch、本地认证与 Gateway、玩家握手及游戏消息，并分别覆盖有 Clash 和无 Clash。性能测量应使用含子进程启动和网络往返的代表性工作负载。当前阶段没有发布 PGO、SIMD 或分支覆盖率数字。
