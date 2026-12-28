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
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | v0.49.0 | BSD-3-Clause |
| [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) | v0.41.0 | BSD-3-Clause |
| [MongoDB Go Driver](https://github.com/mongodb/mongo-go-driver) | v2.11.0 | Apache-2.0 |
| [Svelte](https://svelte.dev) | 4.2.20 | MIT |
| [Vite](https://vitejs.dev) | 5.4.21 | MIT |
| [TypeScript](https://www.typescriptlang.org) | 5.9.3 | Apache-2.0 |

GameLab 配套的 Java、MongoDB 服务进程、AstaPS、Cecilia、zizzy 和 XXMI 导入器均由用户独立安装。可选的本机物品名称表也不随包分发。

Go 的间接依赖（`go.mod` 中标记为 indirect 的模块，含 `go-git`、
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
| [CyreneLauncher](https://github.com/Mar7thDev/CyreneLauncher) | MIT | `internal/upstream/cyrene/patchproxy`（HTTPS MITM 代理）派生自其 `pkg/patch-proxy`；本项目的改动在文件内以 `SILVER-WOLF` 注释标出 |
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

---

## 五、依赖分类（R6-13）

区分清楚三件不同的事，避免把「开发时用到」误当成「随包分发」：

| 类别 | 含义 | 是否进发布包 |
|---|---|---|
| 分发依赖 | 被编译/打包进 `SilverWolf.exe` 的代码 | 是（见第一节） |
| 运行依赖 | 程序运行时会调用、但不内嵌的外部程序 | 否（见第二节） |
| 构建依赖 | 只在构建或测试时用到的工具 | 否 |

构建依赖（不随包分发）：Go 工具链、Node.js、Vite、TypeScript、svelte-check、vitest。
它们不出现在产物里，也不构成再分发。

## 六、发布包组成（0.8.1 起）

```
SilverWolfLauncher-<version>-win-x64.zip
  SilverWolf.exe          本程序
  MANIFEST.txt            包内各文件 SHA-256（仅供人工核对）
  LICENSE                 MIT
  THIRD_PARTY_NOTICES.md  本文件
  README.md

dist/checksums.txt        整包 SHA-256（发布校验契约，更新器读这个）
dist/installer-checksums.txt  安装包 setup.exe 的 SHA-256（独立清单，更新器不读）

SilverWolfLauncher-<version>-win-x64-setup.exe
                          Windows 安装包，内容与上面四个文件相同 + uninstall.exe
                          安装器本身由 NSIS 生成（zlib/lzma 压缩器，随 NSIS 分发）
```

补丁或正式发布时**同时**上传 zip、setup.exe 与 `dist/checksums.txt`；
缺一视为产物不完整。`installer-checksums.txt` 一并上传，供用户核对安装包。
若启用签名发布，还需上传 `manifest.json` 与 `manifest.sig`。

## 七、签名密钥管理

- 生成与保管由项目所有者负责，**不得**提交私钥、PAT 或其他凭据到仓库
- 生产公钥在编译期固定于 `internal/update/signature.go`，不随下载内容变化
- 测试密钥只在测试进程内临时生成，不作任何持久化
- 未配置生产公钥时，应用更新整体禁用（不是「跳过签名校验」）
- 轮换时 `Trust.Keys` 可同时保留新旧公钥；旧私钥应在所有旧版本停止分发后销毁

## 八、人工恢复

发布包被替换失败或回退异常时，按 `docs/DEVELOPMENT.md` §3.5 的步骤处理。
核心原则：`.old` 是最后一个已知可用版本，恢复完成前不要删除它。

