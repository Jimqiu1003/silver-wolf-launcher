# Silver Wolf Launcher — 上游依赖与许可证（P0）

核对时间：2026-11-28（初版）／**2026-11-29（复核，全部许可证以 GitHub raw LICENSE 原文逐条重验）**
数据来源：GitHub API `license.spdx_id` + 各仓库 LICENSE 原文 + 本机实测版本。

### 复核记录（2026-11-29）

| 组件 | 校验方式 | 结果 |
|---|---|---|
| CyreneLauncher | 本机 `LICENSE` + raw | MIT（首行 `MIT License`） |
| XXMI-Launcher | raw `LICENSE` HTTP 200 | **GPL-3.0**（`GNU GENERAL PUBLIC LICENSE / Version 3`） |
| SRMI-Package | raw `LICENSE` HTTP 200 | **GPL-3.0** |
| March7thHoney | GitHub API + raw `LICENSE` | **AGPL-3.0**（`GNU AFFERO GENERAL PUBLIC LICENSE / Version 3`） |
| 3DMigoto | 二进制字符串扫描 | 仅见 `3Dmigoto`，**未见 GPL 标记**；维持 NOASSERTION，分发前须逐条读原作者条款 |

上一版结论全部成立，无需要推翻的条目。

---

## 1. 依赖总表

| 组件 | 仓库 | 锁定版本 | 许可证 | 集成方式 |
|---|---|---|---|---|
| CyreneLauncher | `Mar7thDev/CyreneLauncher` | **v1.3.0** | **MIT** | **Go 库引入**（`pkg/patch-proxy`、`pkg/injector`） |
| XXMI Launcher | `SpectrumQT/XXMI-Launcher` | 2.5.0 | **GPL-3.0** | 外部进程 + 只读配置 |
| SRMI | `SpectrumQT/SRMI-Package` | 2.4.3（manifest） | **GPL-3.0** | 外部资源（DLL + ini） |
| 3DMigoto | `bo3b/3Dmigoto`（SRMI 分发分支） | d3d11.dll v1.3.3.0 | **NOASSERTION / Other** | 同上，作为 SRMI 的一部分 |
| March7thHoney | `Mar7thDev/March7thHoney` | **prod-4.7.0**（`d729daba96`） | **AGPL-3.0** | 外部进程 |
| Clash Verge / mihomo | 用户既有安装 | 运行中（7897） | GPL-3.0（mihomo） | 外部进程，仅作上游代理 |
| Wails | `wailsapp/wails/v3` | `v3.0.0-alpha.74` | MIT | Go 依赖（现有） |

### 1.1 许可证纠错（相对早期文档）

早期交接文档曾把 Cyrene 记为 GPLv3。**实测两份 LICENSE 原文均为 MIT**：

```
v1.2.6  LICENSE  →  MIT License / Copyright (c) 2025 Firefly Shelter
v1.3.0  LICENSE  →  MIT License / Copyright (c) 2025 Firefly Shelter
```

本文件以 MIT 为准。这一条直接决定"能否把 patch-proxy 编译进本项目"——MIT 允许。

---

## 2. 逐项义务分析

### 2.1 CyreneLauncher（MIT）— 链接进本项目

- 允许商业/非商业使用、修改、分发、再许可。
- 义务：保留版权声明与许可文本。
- 做法：
  - `THIRD_PARTY_NOTICES.md` 列出 `Mar7thDev/CyreneLauncher v1.3.0, MIT, Copyright (c) 2025 Firefly Shelter`。
  - 引用到的源文件顶部保留原始版权头。
  - 记录上游 commit，便于回溯。

### 2.2 XXMI Launcher（GPL-3.0）— 只作为外部程序

- 我们**不链接**它的代码，不复制其源码，只在磁盘上读取 `XXMI Launcher Config.json`、检查 `SRMI\` 目录、启动它的 exe。
- 结论：不构成衍生作品，不触发 GPL 传染。
- 红线：不把 XXMI 的 Python 代码拷进本项目；不修改它的安装目录内容。

### 2.3 SRMI / 3DMigoto（GPL-3.0 / 自定义）— 作为 DLL 资源

- 当前用法：把 `SRMI\d3d11.dll` 注入到游戏进程。**本机自用，不对外分发。**
- 若将来对外分发 Silver Wolf 且包内含 SRMI/3DMigoto 的二进制：
  - 需要履行 GPLv3 的分发义务（提供对应源码、许可证文本、修改说明）。
  - 3DMigoto 为自定义许可（NOASSERTION），分发前必须逐条读原作者条款。
- 缓解策略：**v1.0 不分发这些二进制**，只分发本项目自身代码，让用户自行安装 XXMI/SRMI。

### 2.4 March7thHoney（AGPL-3.0）— 外部服务端

- 只启动进程、读配置、读日志，不链接。
- AGPL 的"网络使用"条款针对**修改后的服务端对外提供网络服务**；本项目不分发服务端、不修改其源码。
- 红线：若将来打包分发服务端二进制，必须按 AGPL 提供源码。
- 版本锁定：`prod-4.7.0`，commit `d729daba9604e1e183e52519d0bc5590cb6f2bef`。

### 2.5 本项目自身

- 沿用现有 `LICENSE`（MIT）。**版权行已于 R6 更正**：本项目为
  `Copyright (c) 2026 Silver Wolf Launcher contributors`，并保留
  `Portions Copyright (c) 2025 Firefly Shelter (CyreneLauncher)` 以履行 MIT 的保留义务。
- 由于引入了 MIT 的 Cyrene 代码，保持 MIT 兼容，无冲突。
- 若将来引入 GPL 组件为库，需整体改 GPL-3.0 —— 当前无此需求。

---

## 3. 版本锁定记录（供 Update Manager 使用）

```json
[
  {
    "id": "cyrene-patch-proxy",
    "source": "github.com/Mar7thDev/CyreneLauncher",
    "version": "v1.3.0",
    "commit": "v1.3.0 tag",
    "license": "MIT",
    "integration": "go-module",
    "notes": "pkg/patch-proxy + pkg/injector；injector 需本地改造为多 DLL"
  },
  {
    "id": "cyrene-hook-dll",
    "source": "github.com/Mar7thDev/CyreneLauncher",
    "path": "assets/CyreneHook.dll",
    "version": "v1.3.0",
    "sha256": "C8D749150F0D15208611A8CD18519B14D61F89BE824B062678E9431B137CF7F2",
    "license": "MIT",
    "integration": "binary-injected"
  },
  {
    "id": "xxmi-launcher",
    "source": "github.com/SpectrumQT/XXMI-Launcher",
    "version": "2.5.0",
    "license": "GPL-3.0",
    "integration": "external-process",
    "notes": "不链接、不复制源码；仅读取配置与目录"
  },
  {
    "id": "srmi",
    "source": "github.com/SpectrumQT/SRMI-Package",
    "version": "2.4.3",
    "license": "GPL-3.0",
    "integration": "external-assets",
    "notes": "d3d11.dll v1.3.3.0 + d3dx.ini + Mods/ShaderFixes"
  },
  {
    "id": "march7thhoney",
    "source": "github.com/Mar7thDev/March7thHoney",
    "version": "prod-4.7.0",
    "commit": "d729daba9604e1e183e52519d0bc5590cb6f2bef",
    "license": "AGPL-3.0",
    "integration": "external-process"
  }
]
```

> 更正（2026-11-30，U0 盘点）：清单实际落在 `internal/components/components.json`
> （P6 已落地，嵌入二进制）。原文说的 `internal/updates/versions.json` 从未存在。
> 另：Cyrene 仓库为 `Mar7thDev/CyreneLauncher`；`Firefly-Shelter/CyreneLauncher` 是 404，
> 曾出现在 `THIRD_PARTY_NOTICES.md` 中，已修正。

---

## 4. 更新策略

| 组件 | 检查方式 | 更新方式 | 回退 |
|---|---|---|---|
| Cyrene（库） | 手动：对照 tag | 改 `go.mod` 版本 → 重新编译 | git revert |
| CyreneHook.dll | 对照 release asset 的 sha256 | 替换文件 + 更新版本记录 | 保留上一份 DLL |
| XXMI / SRMI | 读本地 `Manifest.json` vs GitHub API | **不自动更新**；提示用户在 XXMI 内更新 | XXMI 自带备份 |
| March7thHoney | 读 exe ProductVersion vs GitHub release | 下载 zip → 解压到新目录 → 切换 | 旧目录保留 |
| Silver Wolf 自身 | 自己的 release | 自更新（P6 再定） | 旧 exe |

原则：**不自动覆盖用户自定义配置**；不删除旧版本目录。

---

## 5. 风险

| 风险 | 影响 | 缓解 |
|---|---|---|
| Cyrene 上游重构，`pkg/` 路径变化 | 编译中断 | 锁定 tag；必要时 vendored 副本 + 记录 commit |
| XXMI 更新后 SRMI 目录结构变化 | 注入路径失效 | 运行时定位而非硬编码；失败时报明确路径 |
| 3DMigoto 自定义许可限制分发 | 无法对外发布打包版 | v1.0 不分发第三方二进制 |
| AGPL 误用 | 合规问题 | 服务端只作外部进程，不分发、不修改 |
| 便携 PowerShell 256 MB 进入仓库 | 仓库膨胀 | 已在 `.gitignore` 忽略；发布时作为可选资源 |

