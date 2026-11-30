# 第三方组件声明

Silver Wolf Launcher 自身以 MIT 许可发布（见 `LICENSE`）。
本文件列出它使用、依赖或调用到的第三方组件，以及**哪些会随发布包一起分发**。

关键区别：**发布包里只有本程序自己的二进制**。XXMI / SRMI / 3DMigoto / March7thHoney
都是外部程序，由用户自行安装、各自按原许可分发，本项目不分发也不代为下载。

---

## 一、随发布包分发（编译进二进制）

这些以 Go 模块或前端依赖的形式被编译/打包进 `SilverWolf.exe`，属于分发行为。

| 组件 | 版本 | 许可 |
|---|---|---|
| [Wails](https://github.com/wailsapp/wails) | v3.0.0-alpha.74 | MIT |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | v0.40.0 | BSD-3-Clause |
| [Svelte](https://svelte.dev) | 4.2.19 | MIT |
| [Vite](https://vitejs.dev) | 5.4.10 | MIT |
| [TypeScript](https://www.typescriptlang.org) | 5.6.3 | Apache-2.0 |

Wails 的间接依赖（`go.mod` 中标记为 indirect 的 40 余个模块，含 `go-git`、
`go-webview2`、`golang.org/x/crypto` 等）随二进制一同分发，其许可以各自仓库为准。
完整清单见 `go.mod`；构建时可用 `go list -m all` 复核。

## 二、被调用但不分发

本程序会启动或与之交互，但**不包含、不重新分发**它们的任何文件。

| 组件 | 许可 | 说明 |
|---|---|---|
| [XXMI Launcher](https://github.com/SpectrumQT/XXMI-Launcher) | 见其仓库 | 模型 MOD 注入宿主，用户自行安装 |
| SRMI（XXMI 的 HSR 变体，含 3DMigoto） | 见其仓库 | 同上 |
| [March7thHoney](https://github.com/Mar7thDev/March7thHoney) | 见其仓库 | 私服服务端，用户自行安装 |
| Honkai: Star Rail 客户端 | 米哈游所有 | 本程序不修改、不包含任何客户端文件 |

## 三、代码派生

| 来源 | 许可 | 范围 |
|---|---|---|
| [CyreneLauncher](https://github.com/Firefly-Shelter/CyreneLauncher) | MIT | `internal/upstream/cyrene/patchproxy`（HTTPS MITM 代理）派生自其 `pkg/patch-proxy`；本项目的改动在文件内以 `SILVER-WOLF` 注释标出 |
| [hsr-launcher](https://github.com/Firefly-Shelter) 系列 | MIT | `internal/platform/win/inject_windows.go` 的挂起启动 + DLL 注入骨架，改造为多 DLL 注入 |

派生部分的原始版权声明保留在 `LICENSE` 中。

## 四、证书

本程序在本地生成一张自签根证书用于 HTTPS 中间人转发，仅用于把游戏流量重定向到
本地回环地址上的私服。该证书：

- 由本程序生成，不来自任何第三方
- 只安装到**当前用户**的根证书存储（不写机器级存储）
- 可在「组件」页看到指纹、有效期与信任状态

---

## 更新这份声明

新增 Go 模块或前端依赖时，如果它会被编译进二进制，需要在第一节补一行。
只用于开发（构建脚本、测试框架）的依赖不需要列入——它们不进发布包。
