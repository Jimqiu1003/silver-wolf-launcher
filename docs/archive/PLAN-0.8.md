# 0.7.1 / 0.8.0 规划

日期：2026-11-30
基线：`main` @ `1491919`（v0.7.0）
范围：R2.3 收尾（0.7.1）+ 更新器与发布系统（0.8.0）

两件事分开做：R2.3 是上一轮遗留的一条未完成项，独立成一个小版本；P6 是完整的新阶段。

---

# 第一部分 · 0.7.1：端口归属 PID（R2.3 收尾）

## 现状

R2 的其他项都做了，只有这一条留着：

> R2.3 检查 TCP/UDP 端口所属 PID —— 用「端口在监听 + 服务端进程存在」两条间接判据替代。

这两条判据能覆盖「复用了错版本的服务端」，但覆盖不了另一种情况：

**端口被一个我们不认识的进程占着。**

现象是 `WaitPorts` 认为「服务端就绪了」，代理把流量转过去，然后全线失败，
而日志里只有一堆 `tls=fail` 和 `502`。真正的原因是 21000 上坐着的根本不是我们的服务端。

## 设计

R3 已经把端点表的读取封装好了（`internal/platform/win/iptable_windows.go`），
只是丢掉了 PID 字段。改动很小：

| 文件 | 改动 |
|---|---|
| `internal/platform/win/iptable_windows.go` | `listenPorts` 返回值从 `map[uint16]bool` 改为 `map[uint16]uint32`（端口 → 持有者 PID）；新增 `ownerOff` 参数：TCP 20、UDP 8 |
| 同上 | 新增 `TCPOwner(port) (uint32, bool)` / `UDPOwner(port) (uint32, bool)`；`IsTCPListening` / `IsUDPListening` 改成对它们的薄封装 |
| `internal/hsr/ports.go` | 新增 `TCPOwner` / `UDPOwner` 转发 |
| `internal/session/private.go` | preflight 里校验端口持有者就是解析出来的服务端 PID |
| `internal/app/launcher.go` | `Ports` 增加 `httpOwner` / `gameOwner` / `ownerMismatch` |

行结构差异（写错过一次，注释里已经记着）：

```
MIB_TCPROW_OWNER_PID: state, addr, port, raddr, rport, pid   → pid 在偏移 20
MIB_UDPROW_OWNER_PID: addr, port, pid                        → pid 在偏移 8
```

## 判定规则

```
HTTP 端口在监听？
├─ 否 → 由会话自己去启动服务端（现状）
└─ 是 → 持有者 PID == 我们认定的服务端 PID？
         ├─ 是 → 复用（现状）
         └─ 否 → 拒绝启动，并打印：
                  「端口 21000 被 PID 1234（D:\...\March7thHoney.exe）占用，
                    不是当前配置的服务端（PID 5678）」
```

错误信息里带上持有者的 **exe 路径**——这正是 `proc.ImagePath` 已有的能力。
只报 PID 的话用户还得自己去查。

## 验收

- 另一个进程占住 21000 时，启动被拒，错误里能直接看出是哪个程序占的
- 服务端正常启动后，端口持有者 PID == 服务端 PID，启动照常
- 端口空闲时行为不变
- 单元测试：TCP/UDP 各绑一个监听，断言 `Owner()` 返回自身 PID

## 工时与风险

- 约 3 小时（含测试）
- 风险低。唯一的边界是「服务端刚启动、端口还没绑定」的瞬间——那种情况由 `WaitPorts` 兜底，
  不在归属检查范围内

---

# 第二部分 · 0.8.0：更新器与发布系统（P6）

## 目标

1. 让用户知道**有哪些组件可以更新**
2. 让**本程序自己**能安全地更新与回退
3. 产出一个**可分发的发布包**

明确不做：不自动下载第三方二进制，不静默更新，不做增量更新。

## P6-A 组件登记表

`configs/components.json` —— 单一事实来源，界面与打包都读它。

```json
{
  "schema": 1,
  "components": [
    { "id": "launcher",   "kind": "self",      "name": "Silver Wolf Launcher",
      "source": "github:Jimqiu1003/silver-wolf-launcher", "check": "release" },

    { "id": "cyrenehook", "kind": "external",  "name": "CyreneHook.dll",
      "source": "Cyrene 工具目录", "check": "none",
      "note": "随 Cyrene 分发，本项目不下载" },

    { "id": "ca",         "kind": "generated", "name": "根证书",
      "check": "self", "note": "由 DiagnoseCA 校验信任与配对" },

    { "id": "srmi",       "kind": "external",  "name": "SRMI / 3DMigoto",
      "source": "github:SpectrumQT/XXMI-Launcher", "check": "release" },

    { "id": "server",     "kind": "external",  "name": "March7thHoney",
      "source": "github:Mar7thDev/March7thHoney", "check": "release" }
  ]
}
```

界面新增「组件」页：每个组件一行——本地版本、上游最新、状态（最新 / 可更新 / 未知 / 不检查）。
**只显示，外部组件不提供下载按钮。**

## P6-B 自更新

新增 `internal/update`：

| 函数 | 职责 |
|---|---|
| `Check(ctx)` | GET GitHub `releases/latest`，与 `internal/version.Version` 比 semver |
| `Fetch(ctx, rel)` | 下载 asset 到 `…\updates\<version>\`，校验 sha256 |
| `Prepare()` | 写 `.old` 备份清单，交给 updater 分支执行 |

### 校验是硬门槛

发布时必须带 `checksums.txt`（asset 内或 release 正文）。**没有校验和就拒绝更新**，
不提供「跳过校验」开关。

> 修正（R6）：这句话原文把结论说大了。校验和只证明**完整性**，不证明**真实性**——
> 摘要与产物走同一个通道时可以被一起替换。真实性需要签名清单，见 `docs/archive/R6-ACCEPTANCE.md`。

### 替换策略

Windows 不能覆盖运行中的 exe。方案：**同一次元程序里的 `--apply-update` 分支**。

```
SilverWolf.exe --apply-update <updates目录> <父进程PID>
  1. 等父进程退出（WaitForSingleObject）
  2. 旧文件 rename 成 SilverWolf.exe.old（保留，回退用）
  3. 新文件 move 到位
  4. 校验新文件能启动（至少 check PE 头 + 版本号）
  5. 拉起新版本
```

选这个方案而不是外部脚本：不引入新依赖、不需要额外分发一个 exe、错误处理都在同一套代码里。

### 回退

`…\updates\` 保留最近 3 个版本。界面上「回退到 0.7.x」一个按钮，走同一套替换流程。
`.old` 也保留，作为最后一层。

## P6-C 外部组件更新检测（只读）

| 组件 | 本地版本来源 | 上游 |
|---|---|---|
| March7thHoney | exe 的 `ProductVersion`（`1.0.0+<构建哈希>`） | release tag（如 `1.3.2`） |
| SRMI | `d3d11.dll` 的版本（3DMigoto 自己的号） | XXMI 启动器的 release tag（如 `2.5.0`） |

**只提示，不下载。** 理由：体积大（服务端 77MB）、许可证混杂（AGPL/MIT）、
且这些属于用户自己的资产，程序代劳替换风险不成比例。

### 实测修正：这两项做不了自动比对

原计划假设「本地哈希 = release 的 `target_commitish`」。实测**不成立**：

- M7H 的 release `target_commitish` 是 **`main`**，不是 commit hash
- SRMI 本地读的是 3DMigoto DLL 版本（1.3.3.0），上游 XXMI tag 是启动器版本（2.5.0），**不同源**

强行比对会让两者永远显示「有更新」——全是假阳性。因此最终实现是：
**展示上游版本号、给出可点击的发布链接、明确说明「未自动判断」并解释原因**，
状态标 `unknown` 而不是 `update`。宁可说「我不知道」，不说一句让人白忙的「有更新」。

真要比对，可行路径只有一条：下载 release 资产比对哈希——但那已经不是"只读检查"了。

## P6-D 发布包

`build.ps1 -Pack` 产出：

```
SilverWolfLauncher-<ver>-win-x64.zip
  SilverWolf.exe
  LICENSE
  THIRD_PARTY_NOTICES.md
  README.md
  components.json
  checksums.txt        ← 每项 sha256，更新时的校验依据
```

**不打包任何第三方二进制。** XXMI / SRMI / March7thHoney 都是外部程序，随各自渠道分发。

## 顺序与工时

| # | 内容 | 工时 | 依赖 |
|---|---|---|---|
| 1 | 组件登记表 + 组件页（只读） | 4h | — |
| 2 | 自更新检测（只提示，不下载） | 3h | 1 |
| 3 | 下载 + 校验 + `--apply-update` + 重启 | 6h | 2 |
| 4 | 回退 | 3h | 3 |
| 5 | 外部组件检测 | 3h | 1 |
| 6 | 发布包 + 文档 + CI 产物 | 3h | — |
| | **合计** | **约 22h** | |

建议按这个顺序做，每个小步都能单独验证；第 3 步风险最高，放在检测链路稳定之后。

## 需要你拍板的六件事

| # | 决策 | 我的建议 | 理由 |
|---|---|---|---|
| 1 | 更新方式 | **检测 → 提示 → 用户点确认 → 下载并替换** | 注入类工具静默换二进制太危险，且会被 Defender 拦 |
| 2 | 外部组件 | **只提示，不下载** | 体积、许可证、用户资产三条 |
| 3 | 校验和 | **必须有，缺失即拒绝** | 无签名的前提下这是唯一可信手段 |
| 4 | 代码签名 | **暂不做** | 证书成本与流程都不小；代价是 SmartScreen 会提示"未知发布者" |
| 5 | 回退保留 | **最近 3 个版本 + `.old`** | 磁盘占用约 50MB，换足够的安全边际 |
| 6 | 更新源 | **GitHub Releases** | 已经在用；自建镜像可后加 |

## 风险

1. **自替换失败可能导致程序起不来**。缓解：`.old` 一直在，`--apply-update` 失败时不删旧文件；
   文档写明手工恢复路径（把 `.old` 改回来）。
2. **no code signing → SmartScreen 拦截**。用户第一次运行会看到「Windows 已保护你的电脑」，
   需要点「更多信息 → 仍要运行」。这一点必须写进 README，不能装作没有。
3. **GitHub API 限流**（匿名 60 次/小时）。缓解：检查结果按 6 小时缓存，用 ETag 做条件请求。
4. **外部组件的版本判定可能失效**：上游若改变版本号格式，比对会退化成「未知」。
   设计上「未知」不等于「有更新」，避免误报。

## 验收标准

- 有更新时界面提示，无更新时明确显示「已是最新」
- 下载后校验和不匹配 → 明确拒绝，不替换
- 替换成功后新版本能启动，`.old` 仍在
- 回退能把上一版恢复并启动
- 外部组件显示本地版本与上游最新版本，且**没有下载入口**
- 发布包能解压即用，`checksums.txt` 与实际文件一致


