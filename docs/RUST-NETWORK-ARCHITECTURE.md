# 银狼网络架构 · Rust 第一阶段

## 1. 回归基线

11 月 30 日的成功会话在本地 Dispatch 之后记录了认证、Gateway 和玩家握手。12 月 2 日的热点测试恢复了官方启动 TLS，本地只有启动器的 Dispatch 探测与客户端的 Gateway HEAD。仅监听端口、HTTP 探测应答和实际玩家接入是三个不同的状态。

## 2. 集成方式

0.14.2 桌面版沿用 Go 的 WaitDispatchReady，在端口归属校验之间只探测一次。发布包无需外置进程。Rust 工具作为独立参考实现，仅在测试中显式传入路径。两种实现只请求本机 /query_dispatch，拒绝重定向，要求 HTTP 200 且响应非空。探测不会修改系统代理或游戏路由。

## 3. 验证

先运行 cargo build --locked --manifest-path network/Cargo.toml 生成调试工具。

- `cargo test --locked --manifest-path network/Cargo.toml` 验证初始 404、空响应、分块传输及重定向。
- `cargo clippy --locked --manifest-path network/Cargo.toml --all-targets -- -D warnings` 校验 Rust 实现。
- 设定 `SILVERWOLF_TEST_NETWORK_HELPER` 指向已构建的助手，再运行 `go test ./internal/hsr -run TestDispatchReadinessContract -v`，对同一组 HTTP 场景运行 Go 与 Rust。
