# 任务书对照 · 自主验收

日期：2026-11-30
对照对象：项目初始任务书《Silver Wolf Launcher — Master Development Task》共十节
当前版本：`0.6.1`

结论先行：**十节里九节已落地，唯一整块未做的是第六阶段的「更新与打包」。**
另有五处明确的偏差或缺口，逐条列在 §11，不藏在正文里。

---

## 1. 项目目标（任务书 §一）

| 目标 | 状态 | 证据 |
|---|---|---|
| 整合 XXMI Launcher | ✅ | 只读 `XXMI Launcher Config.json`，解析 `Importers.SRMI`（`internal/srmi`） |
| 整合 SRMI | ✅ | 注入 `SRMI\d3d11.dll`，真机 init 成功（`docs/archive/P3-ACCEPTANCE.md`） |
| 整合 3DMigoto | ✅ | 同上（SRMI 分发的就是 3DMigoto fork，d3d11.dll v1.3.3.0） |
| 整合 Cyrene 网络代理能力 | ✅ | vendored `pkg/patch-proxy` v1.3.0（MIT），`internal/upstream/cyrene` |
| 整合 March7thHoney 服务端 | ✅ | 起停、版本、端口守卫（`internal/hsr`、`internal/session`） |
| 官方服 / 私服双模式 | ✅ | CLI `--mode official\|private`；界面两个按钮，互斥 |
| 共用同一份官方客户端 | ✅ | 不复制、不修改；只注入进程 |
| 模型 MOD 注入 | ⚠️ | 注入链路全部验证；**mod 是否渲染可见未验证**（`Mods\` 为空目录） |
| HTTPS MITM 与网络重定向 | ✅ | 真机完成一次完整登录（`docs/archive/P2-VERIFICATION.md`） |
| 私服服务端管理 | ✅ | `status` / `server list\|use\|info` / `logs -f` / 端口守卫 |
| 组件版本管理 | ⚠️ | 版本展示与锁记录在 `UPSTREAM.md`；**运行时版本登记表未落地**（P6） |
| 自动更新检测 | ❌ | 未做（P6） |
| 现代化桌面 UI | ✅ | Wails v3 + Svelte 4 + TS，四页面（`docs/archive/P5-ACCEPTANCE.md`） |

---

## 2. 架构原则（任务书 §二）

| # | 原则 | 状态 | 说明 |
|---|---|---|---|
| 1 | 自己维护核心控制层 | ✅ | `internal/{config,hsr,lifecycle,proc,netenv,session,srmi,app}` 全部自研 |
| 2 | 成熟上游优先复用 | ✅ | 代理、注入、渲染、服务端四块都用现成的 |
| 3 | 不重写 XXMI | ✅ | 只读配置，零修改 |
| 4 | 不重写 SRMI | ✅ | 只注入其 DLL |
| 5 | 不重写 3DMigoto | ✅ | 同上 |
| 6 | 不重复开发 MITM | ✅ | Cyrene patch-proxy 原样 vendored，改动点逐条登记在 `THIRD_PARTY_NOTICES.md` |
| 7 | Adapter 隔离上游 | ✅ | `internal/upstream/cyrene`、`internal/srmi`、`internal/hsr` 各自封装 |
| 8 | 不强行统一语言 | ✅ | XXMI 保持 Python、服务端保持 .NET，都作为外部程序 |
| 9 | 不为架构洁癖过度抽象 | ✅ | 包是需求逼出来的，不是架构图逼出来的（`ARCHITECTURE.md` §5.4 记录了这次取舍） |
| 10 | 先可靠运行再完善 UI | ✅ | P1–P4 全是 CLI，P5 才做界面 |

---

## 3. 工作区与资产（任务书 §三）

任务书列出的 8 个路径全部逐一检查过，且**每次动工前重查**（不假设状态没变）。

检查结果记录在 `docs/archive/P0-REPORT.md` §2。过程中发现两处与任务书描述不符：

- `D:\06_Game-Lab\Launcher`（Cyrene 安装目录）**已不存在** —— 旧面板的「打开 Cyrene」早已失效
- 工作区**不是空项目**，已有 git 仓库与 3 个提交 —— 因此采取的是「复核 + 补齐」，不是从零搭建

---

## 4. P0 交付物（任务书 §四）

| 要求的文件 | 状态 |
|---|---|
| `docs/PRD.md` | ✅ |
| `docs/ARCHITECTURE.md` | ✅ |
| `docs/DEVELOPMENT.md` | ✅ |
| `docs/UPSTREAM.md` | ✅ |
| `docs/TECHNICAL-INVENTORY.md` | ✅ |
| `docs/ROADMAP.md` | ✅ |
| `README.md` | ✅（P5 重写为项目首页） |
| `CHANGELOG.md` | ✅ |
| `.gitignore` | ✅ |

**未覆盖任何现有文件**：P0 阶段全部为新增文档；后续阶段的改动都有对应提交可回溯。

任务书 §十 要求的 9 项 P0 交付（环境报告、资产清单、许可证清单、复用划分、架构、目录、计划、工时、风险）见 `docs/archive/P0-REPORT.md`。

---

## 5. 阶段交付（任务书 §五）

任务书要求每个阶段都有：明确输入输出、独立测试、文档、Git Commit、验收报告。

| 阶段 | 输入/输出 | 测试 | 文档 | Commit | 验收报告 |
|---|---|---|---|---|---|
| P0 | ✅ | — (盘点类) | ✅ | `1214df1` | `P0-REPORT.md` |
| P1 | ✅ | ✅ 4 包 | ✅ | `3e2a373` | `P1-ACCEPTANCE.md` |
| P2 | ✅ | ✅ + 真机 | ✅ | `7be1ee3`…`f123d80` | `P2-ACCEPTANCE.md` |
| P3 | ✅ | ✅ 8 用例 | ✅ | `05abc6f` | `P3-ACCEPTANCE.md` |
| P4 | ✅ | ✅ 5 用例 | ✅ | `f631937` | `P4-ACCEPTANCE.md` |
| P5 | ✅ | ✅ 12 用例 | ✅ | `d332e6e` | `P5-ACCEPTANCE.md` |
| P6 | — | — | — | — | **未开始** |

---

## 6. 核心网络要求（任务书 §六）

| 要求 | 状态 | 说明 |
|---|---|---|
| `StarRail.exe → Local Proxy → 私服` | ✅ | 真机验证，KCP 走 loopback 到 23301 |
| 非目标流量 → Clash 7897 | ⚠️ **已被推翻** | 见 §11 偏差 1 |
| **不要绕过 Clash** | ⚠️ **已被推翻** | 同上 |
| 必须记录 CONNECT Host / TLS / 路由 / 上游 / 状态 / 耗时 | ✅ | `logs/proxy-*.jsonl`，实测 81/81 条字段完整 |
| 只对明确配置的域名 MITM | ✅ | 白名单来自上游源码，非猜测 |
| 不得猜测 Dispatch 域名 | ✅ | **实测得到** `globaldp-prod-cn01.bhsr.com`，落在既有后缀 `bhsr.com` 内 |

---

## 7. 双模式（任务书 §七）

| 要求 | 状态 |
|---|---|
| 官方模式：官方启动器、原始客户端、不启用重定向 | ✅ 只 `exec launcher.exe`，不注入不代理 |
| 私服模式：起服务端 + 起代理 + 接 SRMI + 起游戏 | ✅ 一条命令完成 |
| 两个模式互斥 | ✅ 两侧都先检查 `StarRail.exe` 是否已运行 |
| 游戏退出后恢复系统代理 | ✅ **不适用** —— 本方案从不修改系统代理，见 §11 偏差 2 |

---

## 8. 技术选型（任务书 §八）

| 要求 | 状态 |
|---|---|
| Go | ✅ 全部后端 |
| Wails | ✅ v3 alpha.74 |
| Svelte | ✅ 4.x |
| TypeScript | ✅ 严格模式 |
| SQLite | ⚠️ **未使用** —— 见 §11 偏差 3 |
| JSON | ✅ 配置与所有日志 |
| 不为统一语言重写 Python 上游 | ✅ XXMI 未动 |

---

## 9. 开发纪律（任务书 §九 十条）

| # | 纪律 | 遵守情况 |
|---|---|---|
| 1 | 不一次性开发全部功能 | ✅ 六个阶段逐步落地 |
| 2 | 不无理由重构 | ✅ 唯一一次删除性重构是 P5 的旧面板，理由写在 `P5-ACCEPTANCE.md` §1 |
| 3 | 不创建无意义抽象 | ✅ `ARCHITECTURE.md` §5.4 明确拒绝过早拆 `adapters/` |
| 4 | 不假设上游接口，先读源码 | ✅ `[Loader] loader` 这个坑就是靠读 `d3dx.ini` 原文 + 实测解决的 |
| 5 | 优先复用已有资产 | ✅ 代理/注入/渲染/服务端四块全部复用 |
| 6 | 管理员动作要有明确原因 | ✅ 唯一原因：客户端清单 `requireAdministrator`，不提升就无法 CreateProcess |
| 7 | 不自动修改官方客户端 | ✅ 从未写入客户端目录 |
| 8 | 不自动清理用户文件 | ✅ 未删除任何用户数据；日志只追加 |
| 9 | 不自动修改系统代理或安装证书 | ✅ 从不改系统代理；CA 只用已存在的，`InstallTrust` 也只写 `CurrentUser` 且需显式调用 |
| 10 | 无批准不启动真实游戏 | ✅ 三次真机测试都是明确批准后执行 |

---

## 10. 本轮优化（2026-11-30）

界面每 2 秒调用一次 `Snapshot()`，先量了它到底花在哪：

| 项 | 优化前 | 优化后 | 手段 |
|---|---|---|---|
| **`Snapshot` 总耗时** | **37.0 ms** | **9.0 ms** | 见下 |
| 网络环境枚举 | 27.3 ms | 缓存后 0 | 按 5 s TTL 缓存（网卡变化远慢于 2 s） |
| 进程枚举 | 12.7 ms（两次全表扫描） | 6.2 ms（一次扫描找两个名字） | `FindByName(a, b)` 合并 |
| 版本信息 | 每轮重读三个文件 | 命中缓存时零 IO | 按「路径 + mtime + 大小」缓存 |
| 端口探测 | 每次拨号一次 | 查监听表 | 见下方诚实说明 |
| 会话日志读取 | 整份读入 | 从尾部按块回溯 | 日志随时长增长，整读会越来越贵 |

**4.1 倍提速，每轮省下约 28 ms。**

两处必须说清楚的：

1. **端口探测换成查表并没有更快。** 实测 `TCPOpen`（拨号）68 µs，`TCPListening`（查表）120 µs——loopback 上端口未监听时 connect 会立刻被拒绝，我原先「拨号要等 300 ms 超时」的判断是错的。保留查表的理由是**语义**：状态展示不该每 2 秒往服务端戳一个空连接（服务端日志里会出现无意义的连接记录）。这是用 52 µs 换「不打扰服务端」，不是性能优化。

2. **`netenv.Detect` 优化后仍是 25.8 ms。** 我已让它只对 Up 的网卡取地址，但耗时几乎没变——瓶颈是 `net.Interfaces()` 本身。因此改为在应用层按 TTL 缓存，而不是继续抠这个函数。

顺带修正了一个真实缺陷：TCP 与 UDP 的端点表行结构不同（TCP 多一个 `dwState` 在前，端口偏移 8 vs 4）。写错偏移不会报错，只会「永远查不到」——是新加的 `TestIsTCPListening` 抓到的。

---

## 11. 偏差与缺口（逐条列出，不藏）

### 偏差 1：非目标流量不再经过 Clash 7897

- **任务书原文**：`非目标流量：Local Proxy -> Clash 127.0.0.1:7897`、`不要绕过 Clash`
- **实际**：改为「不受 Clash 影响」，出口直连，不读写 Clash 配置
- **原因**：你在 P0 之后明确要求「我们这个启动器要不受 Clash 影响」，该要求与原文相反
- **影响**：私服链路不再享受 Clash 的分流与 CDN 优选；游戏自身的公网流量仍由系统路径处理（TUN 开着时物理上仍会经过，但本项目不依赖它）
- **记录**：`ARCHITECTURE.md` ADR-006、`P0-REPORT.md` §5.1

### 偏差 2：不恢复系统代理，因为从不修改

- **任务书原文**：`游戏退出后恢复系统代理`
- **实际**：全程使用 `CYRENE_PROXY` 环境变量 + CyreneHook，系统代理一次没碰
- **理由**：真机验证证明方案 E 足够，没有理由去动全局设置。**这比要求更好，不是缺失**
- **记录**：`P2-VERIFICATION.md` §5

### 偏差 3：没有使用 SQLite

- **任务书原文**：`优先：Go / Wails / Svelte / TypeScript / SQLite / JSON`
- **实际**：只用 JSON
- **理由**：单机场景下持久数据只有一份配置与两份日志，SQLite 带来的是依赖与迁移成本而非收益
- **记录**：`ARCHITECTURE.md` §7 技术选型表

### 缺口 1：P6 更新与打包未做

组件版本登记表、GitHub Release 比对、下载校验、回退、发布包，全部未实现。这是唯一整块未落地的阶段。

### 缺口 2：mod 渲染可见性 —— 部分验证

`SRMI\Mods` 原本是空目录。2026-11-30 用 GameBanana 的
`More Pictures For WelcometoTheCosmicCity`（SHA256 `222F0E73…`，6 个 `.dds` + 1 个 `.ini`，
无可执行文件）做了一次真实加载测试。

**已验证（强证据）** —— 3DMigoto 日志（`log_level=info`）：

```
Searching  "...\SRMI\Mods\WelcometoTheCosmicCity\*"
Processing "...\WelcometoTheCosmicCity.ini"
global $\mods\...\swapvar=0.000000     ← mod 变量被实例化
Hash=000000006d15aa95                   ← mod 声明的目标哈希被命中
```

即：`Mods` 被递归扫描、`include_recursive=Mods` 生效、mod 的 ini 被解析、
变量被建立、目标纹理哈希被 3DMigoto 看到。

**已验证（2026-11-30，用户实测）** —— 画面上的可见变化。
`Mods` 目录下的两个 mod（银狼加载画面立绘包 + 绯英 `Evanescia Sonata` 皮肤）
在游戏内均可见。绯英那套是模型级替换，进场景即可看出换装，不需要按键或特定画面。

这一条至此关闭。

现场已还原：`d3dx.ini` 恢复 `log_level=warning`（备份删除）、`Mods` 清空、无残留进程。
提取的 mod 副本保留在 `%TEMP%\sw-mod-probe\WelcometoTheCosmicCity`，需要时可直接复装。

### 缺口 3：浅色模式未做

原计划即标注为「可选，不阻塞 v1.0」。

### 缺口 4：CA 残留 —— 已处理（2026-11-30，方案 A「缩权」）

处理前：机器级 2 条 + 用户级 3 条（含 1 条重复），且私钥
`Tools\patch\cyrene-ca-key.pem` 的 ACL 是 `Authenticated Users: Modify` +
`BUILTIN\Users: ReadAndExecute` —— 本机任何用户都能读。

处理后：

| 项 | 前 | 后 |
|---|---|---|
| 机器级信任 | 2 条 | **0 条** |
| 用户级信任 | 3 条（含重复 + 2026-10-10 旧证） | **1 条**（`53BFFA96…`，当前在用） |
| 旧证 `29399877…` | 两处存在 | **0 残留** |
| 私钥 ACL | `Authenticated Users` 可改、`BUILTIN\Users` 可读 | **仅 `Jim-DESTIN\Jim`** |

- 备份：`%TEMP%\ca-backup-20261130-082159\`（5 个 `.cer`）
- 恢复：双击备份里的 `.cer`，或 `certutil -addstore -user Root <pem>`
- 验证：`TestLoadRealCA` 用真实证书目录跑了一次 `getCA`，证书与私钥均能加载 → MITM 未受影响
- 残余风险：私钥仍在 `Tools\patch`（Cyrene 上游目录），只是不再被机器级信任、不再全员可读

### 缺口 5：~~私服登录后画面全黑~~ —— **结论错误，已撤销**

**2026-11-30 更正。** 我曾据此判断「私服登录后画面全黑」，并写进 0.6.2 的提交说明。
该结论不成立，原因在我的测量方法。

**当时的误判依据**：用窗口截图（`PrintWindow`）抓 D3D 窗口，得到全黑画面，
画面上只有 3DMigoto 自己绘制的覆盖层文字（`> Reloaded config in 0.457s`、版本号）。

**推翻它的是两组证据**：

1. 同一次运行的屏幕区域采样（`CopyFromScreen`，每 10 秒一次，共 4 分钟）：

   ```
   t+ 20s  平均亮度= 46.9      t+ 60s  平均亮度= 23.1
   t+ 30s  平均亮度=130.6      t+ 90s  平均亮度= 67.0
   t+ 50s  平均亮度=132.9      t+240s  平均亮度= 30.2
   ```

   亮度持续变化 → 画面一直在渲染，不是黑屏。

2. 游戏内截图：场景、HUD、四人队伍、水印 `Trailblazer | Jim HSR 4.7 Sandbox`、
   `CNPRODWin4.7.0 | UID 10002` 全部正常。

**根因**：`PrintWindow` 抓 D3D 窗口、且窗口不在前台时会返回全黑；3DMigoto 的覆盖层
是独立绘制路径，所以出现「只有覆盖层、其余全黑」的假象。

**教训**：判定「画面是否渲染」不能依赖单一窗口截图。可用屏幕区域采样算亮度，
或先把窗口切前台再截。同一结论至少用两种独立方法交叉验证。

**保留一条真实但非阻塞的观察**：客户端日志里两个模块的解包异常确实存在——

```
[Fate] proto null, FateLevelInfo
  → FateModule._OnFateQueryScrRsp → FateAreaInfo.Sync  NullReferenceException
Deserialize CCNGMFEFNKG ... invalid wire type
  → OnlinePlayRoomModule._CompareOnlineRoomPlayerBriefDisplayData
```

它们被捕获后只打日志，游戏继续正常运行（已由实际进入场景证实）。属噪声，
可在 M7H 上游后续版本中改善，不影响本项目。

---

## 12. 完成度

| 维度 | 完成度 | 说明 |
|---|---|---|
| 十节任务书 | **9 / 10 节落地** | 仅 §五 的 P6 阶段未开始 |
| 项目目标 13 项 | 10 ✅ / 2 ⚠️ / 1 ❌ | 缺口见 §1 |
| 架构原则 10 条 | 10 / 10 | |
| 阶段交付 7 个 | 6 / 7 | P0–P5 完成 |
| 开发纪律 10 条 | 10 / 10 | |

**当前可用状态**：`silverwolf-cli start --mode private` 一条命令完成登录；界面四页面可用；官方服与私服互斥；网络、注入、服务端管理三条链路都有真机证据。

---

## 13. 稳定性整改 R1–R5（0.7.0）

任务书之后追加的一轮稳定性审计，验收报告见 `docs/archive/R1..R5-ACCEPTANCE.md`。

| 阶段 | 主题 | 关键修复 | 提交 |
|---|---|---|---|
| R1 | 会话生命周期 | 跨进程独占锁 + 共享状态；`Running.Session` 从「永远 false」变成真实值；官方模式也占会话锁 | `e3a3225` |
| R2 | 服务端身份 | 复用前比对进程 EXE 路径；版本严格读取；端口有效性 | `7cd3e9b` |
| R3 | 网络可靠性 | `Stop()` 不再被空闲连接阻塞；超时；半关闭；8 MiB 不再静默截断；loopback 硬校验 | `b0cb717` |
| R4 | 注入与证书 | 校验写入字节 / 线程退出码 / `LoadLibraryW`；禁止静默重建 CA；信任与 ACL 诊断 | `77f1e62` |
| R5 | UI 与工程质量 | 状态判定统一、前端单测、CI、许可证、Defender 排除收窄 | 见本阶段提交 |

### 对前述缺口的影响

| 原缺口 | 现状 |
|---|---|
| 缺口 4（CA 残留） | 已处理（缩权 + 私钥 ACL），R4 又补了程序内的信任与 ACL 诊断 |
| 缺口 5（黑屏） | 已撤销，是测量方法错误 |
| R2.3 端口归属 PID | **仍未实现**，见 R2 报告 §5 |
| mod 渲染可见性 | **仍未验证**：注入链路与 mod 加载都有强证据，但没装 mod 实测画面 |
| P6 更新与打包 | 未开始 |



---

## 14. R6 — Release & Runtime Hardening（0.8.1）

针对 Issue #4 的 13 项整改。整改矩阵见 `docs/archive/R6-IMPLEMENTATION-PLAN.md`，
验收报告见 `docs/archive/R6-ACCEPTANCE.md`。

### 安全判断的修正

| 位置 | 改前 | 改后 |
|---|---|---|
| 更新产物校验 | 文档称 SHA-256 可证明发布者身份 | 区分完整性 / 真实性 / 授权；真实性由签名清单负责 |
| 应用更新 | 无条件可应用 | 未配置生产签名公钥时整体禁用 |
| 私钥 DACL | NULL DACL 判为「默认拒绝、安全」 | NULL DACL = 所有人完全控制，判为 broad |
| ACL 判定 | 两态（private / 非 private） | 三态（private / broad / unknown），unknown 不算安全 |
| 会话状态读取 | 读失败 = 空闲 | 三态（idle / active / unknown），unknown 阻止危险操作 |
| 服务端身份 | 多个同名进程取第一个 | 拒绝选择并报错 |
| 监听地址 | 接受 localhost / ::1 | 只接受 IPv4 回环（程序真能连的地址） |

### 仍然受限制的部分

- **生产签名密钥未生成**：应用更新处于禁用状态。启用需要所有者授权，见 #3。
- **真实私有渠道下载未验证**：仓库私有，集成测试用本地 HTTP + 实际打包产物。
- 以上两条不因本 Issue 关闭而消失，继续由 #3 跟踪。
