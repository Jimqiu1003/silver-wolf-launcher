# 第三方声明

本项目自身代码以 MIT 许可发布（见 `LICENSE`）。下列第三方代码或二进制被**引入或调用**，各自的许可与义务记录在此。

---

## 1. CyreneLauncher `pkg/patch-proxy`（MIT）— 已 vendored 进源码

- 来源：<https://github.com/Mar7thDev/CyreneLauncher>，锁定 **v1.3.0**
- 许可：MIT，`Copyright (c) 2025 Firefly Shelter`
- 位置：`internal/upstream/cyrene/patchproxy/`
- 引入方式：**复制源码**。原因：上游 `go.mod` 声明 `module cyrene-launcher`，与仓库路径不一致，`go get` 会因 module path 不匹配而失败；`replace` 到本机路径会破坏可复现性。MIT 允许复制。

| 文件 | 与本项目的关系 |
|---|---|
| `cert.go` | 已修改：根证书目录由写死的 `./patch` 改为可配置（`SetCADir`） |
| `proxy.go` | 已修改：`fmt.Printf` 换成结构化事件（`event.go`），补齐状态码/字节数/耗时 |
| `trust_windows.go` | 已修改：只写 `CurrentUser` 根存储，不再写机器级 |
| `event.go` | **新增**，非上游代码 |
| `ec2b.go` `options.go` `redirect.go` `rsa.go` | 与上游逐字节相同 |

**义务**：保留上述版权声明；修改过的文件在文件头注明改动点。上游升级时按本表逐项合并。

---

## 2. CyreneHook.dll（随 CyreneLauncher 分发）

- 位置：外部路径 `...\HSR\Tools\dlls\CyreneHook.dll`，sha256 `C8D749150F0D15208611A8CD18519B14D61F89BE824B062678E9431B137CF7F2`
- 本项目**不打包、不分发**该 DLL，只在运行时按用户配置的路径注入。

## 3. XXMI Launcher / SRMI / 3DMigoto（GPL-3.0）

- XXMI Launcher：<https://github.com/SpectrumQT/XXMI-Launcher>，GPL-3.0
- SRMI：<https://github.com/SpectrumQT/SRMI-Package>，GPL-3.0
- 本项目**不链接、不复制其源码，发布包不含其二进制**。P3 若接入，只作为外部资产被注入，由用户自行安装。

## 4. March7thHoney（AGPL-3.0）

- <https://github.com/Mar7thDev/March7thHoney>
- 本项目只把它当外部进程启停、读配置与日志，**不链接、不修改、不分发**。

## 5. Wails v3（MIT）与 Go 标准库依赖

见 `go.mod` / `go.sum`。
