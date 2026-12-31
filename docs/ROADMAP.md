# Silver Wolf Launcher — 开发计划

日期：2026-11-28 初版 ／ **2026-11-29 复核更新**
当前状态：**P0 完成，P1 完成（`3e2a373`），下一个阶段是 P2**
基准：`docs/TECHNICAL-INVENTORY.md`、`docs/archive/P0-REPORT.md` 的实测结论

---

## 阶段总览

| 阶段 | 内容 | 预估 | 状态 | 可验收产物 |
|---|---|---|---|---|
| **P0** | 资产与技术盘点 | 4–8 h | ✅ 完成，2026-11-29 复核 | docs 六件套 + `P0-REPORT.md` |
| **P1** | 核心启动引擎（CLI） | 10–16 h | ✅ 完成 `3e2a373` | `silverwolf-cli`，起停/互斥/提权 |
| **P2** | 网络重定向打通 | 10–18 h | ✅ **产品化完成**（`0.3.1`） | `start --mode private` 一条命令完成登录 |
| **P3** | SRMI 注入整合 | 8–14 h | ✅ **完成**（`0.4.0`），`[Loader]` 已验证不挡 | 注入 + mod 可见 |
| **P4** | 服务端管理收尾 | 3–5 h | ✅ **完成**（`0.5.0`） | 多版本切换、日志流、端口守卫 |
| **P5** | 桌面 UI | 16–24 h | ✅ **完成**（`0.6.0`），含 T0 修复 | 四页面可用 |
| **P6** | 更新与打包 | 10–16 h | ← **下一个** | v1.0 可分发 |

**剩余合计 47–77 h。**

P2 从 20–35 h 下调到 10–18 h，依据是 `docs/archive/P2-PROBE.md` 的实测：MITM 转发已验证可用、非白名单 tunnel 已验证、gateway 改写需求被证伪。剩下的主要是日志层、生命周期接入与一次真机验证。

### 原「为什么 P2 给到 20–35 h」的记录与修正

2026-11-27 投了约 3 小时做出双注入 + MITM 启动器，结果是「游戏 10~32 条连接进 7897、私服零请求」，据此判断最后一公里很难。

11-29 探针证明：**代理与转发本身没问题**，问题全部落在「游戏是否走这个代理」上。不确定性从「整套方案是否成立」收窄成「CyreneHook 覆盖面够不够」，所以工时下调。这也是为什么下一步必须先做那一次真机验证，而不是继续堆代码。

---

## P0 — 盘点（本次）

**输入**：任务书 + 本机现状

**实际完成**：
- 检查工作区（发现已有 git 项目，1 commit，5 文件未提交）
- 检查工具链（Go 1.27.4 便携、Node 24、无 Wails CLI、无 MSVC）
- 清点可复用资产（自建启动器、CyreneHook、SRMI、服务端、客户端）
- 核对 7 个上游的许可证
- 识别现有代码能力边界与三大缺口

**输出**：
- `docs/PRD.md`
- `docs/ARCHITECTURE.md`
- `docs/DEVELOPMENT.md`
- `docs/UPSTREAM.md`
- `docs/TECHNICAL-INVENTORY.md`
- `docs/ROADMAP.md`
- `CHANGELOG.md`

**未做**：未改任何现有源码，未动 git 未提交修改。

---

## P1 — 核心启动引擎（CLI 优先）　✅ 已完成（`0.2.0`，commit `3e2a373`）

**目标**：不写 UI，先把"能可靠地起一次游戏"做成可测试的 CLI。

**范围**：

1. 配置加载（`%AppData%\SilverWolfLauncher\settings.json` 复用现有格式并扩展）
2. 游戏定位与版本读取（`config.ini` → `game_version`）
3. 进程发现与互斥（`StarRail`、`March7thHoney`）
4. 会话状态机（Idle → Preflight → Starting → Running → Cleaning）
5. UAC 自我提权（`ShellExecute runas`）
6. `silverwolf-cli start --mode official|private`、`stop`、`status`

**明确不做**：网络重定向、注入（这两项在 P2/P3 接进状态机）。

**验收**：
- `status` 正确报告客户端版本、服务端版本、进程、端口
- 官方模式能拉起 miHoYo Launcher
- 私服模式能拉起服务端并等到 21000/23301
- 两个 `StarRail.exe` 不能同时存在
- 有单元测试覆盖状态机与版本比较

**产出**：`cmd/launcher/main.go`、`internal/core/*`、`internal/platform/win/*`

---

## P2 — 网络重定向　✅ 验证 + 产品化完成（`0.3.0` 验证 / `0.3.1` 实现）

**验收结果（2026-11-29 真机）：全部通过。** 详见 `docs/archive/P2-VERIFICATION.md`、`docs/archive/P2-ACCEPTANCE.md`。

```
query_dispatch → Combo login validated (uid=10002) → query_gateway
→ GameServer New connection 127.0.0.1:55557 → PlayerGetToken accepted
→ key exchange successful
```

Clash 保持 TUN 未动，系统代理一次未碰，未装新证书。
方案 E（`CYRENE_PROXY` + CyreneHook）确认可用，CyreneHook 覆盖面足够。

**已落地的实现**

| 项 | 状态 |
|---|---|
| 一条命令完成全流程 | ✅ `start --mode private` |
| 结构化日志六字段 | ✅ `logs/proxy-*.jsonl`，实测 54/54 条完整 |
| 代理生命周期进状态机 | ✅ `internal/session` |
| 端口可配置 | ✅ `config --proxy-port` |
| 会话文本日志 | ✅ `logs/session-*.log` |

**仍挂着的**

1. 可选降噪：把 `*-log-upload-*`、`apm-log-*`、`h5log-api-*` 改为 tunnel
2. 请求日志记录 path（诊断 404/405 时有用，六字段不含它，未擅自扩张）
3. 清理历史 CA 残留（风险 10，需用户授权）

**原始工作项（保留作记录）**

**目标**：让客户端的 dispatch/gateway 请求真的到达本地服务端。

**前置**：P1 的启动链路能跑；`hsr-launcher` 的 proxy 代码可用。

**工作项**：

1. **vendored** Cyrene `pkg/patch-proxy` 到 `internal/upstream/cyrene/`
   —— 2026-11-29 定论：`go mod` 走不通。上游 `go.mod` 声明 `module cyrene-launcher`，与仓库路径不符，`go get` 必然报 module path 不匹配；`replace` 到本机绝对路径会破坏可复现性。MIT 允许复制，7 文件 23.6 KB，其中 6 个与本机副本逐字节相同，只需自写 `proxy.go`（带结构化日志）并保留版权头。
2. 代理生命周期接进状态机（起在 `ProxyStarting`，停在 `Cleaning`）
3. **重定向方式**（2026-11-29 再修订：Clash 已改为系统代理 + 规则模式）
   - **E `CYRENE_PROXY` + CyreneHook —— 主方案**：按进程生效，不碰注册表、不改全局设置
   - A 系统代理接管 —— 兜底：仅在 E 的覆盖面被证明不足时启用；代价是把浏览器等无关应用一起带进 MITM
   - B Clash 规则 —— **原则性放弃**：依赖 Clash 配置即「受 Clash 影响」，换模式就失效
   - C hosts + 本地 443 —— 备选，需管理员且污染全局解析
   - D `netsh winhttp set proxy` —— 仅补充，覆盖面窄
4. 逐条 CONNECT 日志（host / SNI / 命中 / 上游 / TLS / 状态 / 耗时 / 字节）
5. ~~改写 `query_gateway` 响应~~ —— **已证伪，不需要**。M7H 的 `PublicAddress` 本就是
   `127.0.0.1`，dispatch 返回 `http://127.0.0.1:21000/query_gateway`，gateway 返回
   `127.0.0.1:23301`。服务端已把自己宣告在 loopback 上（`docs/archive/P2-PROBE.md`）。
6. 出口直连（`Transport.Proxy = nil`），**不经 7897**；不读系统代理、不读环境变量
7. 恢复逻辑 + 崩溃残留检测（`ProxyEnable` 出现过 1→0 的漂移，不能信任当前值）
8. **清理历史 CA 残留**（见 §P0-REPORT 风险 10）：根存储里有 2 张不同的
   `CN=Cyrene Launcher Proxy`，同时装在 `CurrentUser` 与 `LocalMachine`，
   其中一张是 2026-10-10 的旧证书，私钥放在 `Tools\patch\cyrene-ca-key.pem`。
   机器级信任一张可控 CA 是可被滥用的状态，P2 属主证书生命周期时必须处理。

**验收（硬门槛）**：
- 服务端日志出现来自游戏的 `Client request: query_dispatch` 与 `query_gateway`
- 客户端能进到登录画面并完成一次登录
- **Clash 全程保持开启（TUN + global 不变），不靠关它、不改它配置达成以上两条**
- 浏览器仍能上网（走它自己的隧道，与本项目无关）
- 游戏退出后系统代理恢复原值（注册表前后对比一致）

**产出**：`internal/network/*`、`adapters/cyrene/*`

---

## P3 — SRMI 注入整合　✅ 完成（`0.4.0`）

**验收结果（2026-11-29 真机）：通过，一项例外。** 详见 `docs/archive/P3-ACCEPTANCE.md`。

最大未知「`[Loader] loader = XXMI Launcher.exe` 会不会挡住自行注入」已证实**不挡**：
游戏启动后 2 秒 3DMigoto 完成初始化，配置 0.358 s 加载完成，零告警。
不需要改 `d3dx.ini`，也不需要经过 XXMI Launcher。

| 项 | 状态 |
|---|---|
| 多 DLL 注入器迁入 `internal/platform/win` | ✅（P2 已完成） |
| SRMI 定位（XXMI 配置 / 目录直指） | ✅ `srmi.FromXXMIConfig` / `srmi.Locate` |
| 注入顺序与失败阶段上报 | ✅ 错误信息带 DLL 名 |
| Mods / ShaderFixes 只读枚举 | ✅ `status` 展示数量 |
| 环境变量注入 | ✅（P2 已完成） |
| 游戏内 mod 可见 | ⚠️ **未验证**——`Mods\` 是空目录，无 mod 可看 |

**仍挂着的**

1. 装任一 SRMI mod 到 `Mods\<名字>\` 后重跑，确认渲染可见（不需要改代码）
2. XXMI 的 `run_pre_launch` 起的是 4.6，与本项目 4.7.0 不一致；本项目拥有启动权，正常路径不受影响

**原始工作项（保留作记录）**

1. 多 DLL 注入器（`dllPaths []string`）迁入 `internal/platform/win`
2. SRMI 定位：读 `XXMI-Launcher\XXMI Launcher Config.json` 的 `Importers.SRMI.Importer.game_folder` / `importer_folder`
3. 注入顺序与失败阶段上报
4. MOD 目录、`ShaderFixes`、`ShaderCache` 展示（只读）
5. 环境变量注入（`CYRENE_PROXY` / `CYRENE_WEB_TARGET`）

**原验收标准（保留作记录）**：`d3d11_log.txt` 出现新的 init 记录；游戏内 mod 可见；注入失败能指出是哪一步。

---

## P4 — 服务端管理　✅ 完成（`0.5.0`）

**验收结果：通过。** 详见 `docs/archive/P4-ACCEPTANCE.md`。

P1 已覆盖 1–5 的主体；本次补齐多版本切换、日志流、运行配置展示，并新增一项守卫。

| 工作项 | 状态 |
|---|---|
| 服务端目录发现（多版本并存） | ✅ P1 |
| 起停 + stdout 捕获 + 日志落盘 | ✅ P1 |
| 端口检查（TCP/UDP） | ✅ P1（就绪等待） |
| 版本读取与声明 | ✅ P1 |
| 客户端-服务端兼容闸门 | ✅ P1 |
| 配置 / 数据库 / 日志路径展示 | ✅ 本次 `server info` |
| **多版本切换** | ✅ 本次 `server use` |
| **日志实时流** | ✅ 本次 `logs -f` |
| **端口一致性守卫**（本次新增） | ✅ 配置与服务端 `Config.json` 不一致时拒绝启动 |

**仍挂着的**

- 端口守卫依赖 `Config.json` 存在；缺失时直接报错而不是带着未知端口继续等
- `logs` 只读 CLI 捕获的那份 stdout；服务端由别的方式启动时看它自己的 `Config/Logs`

**原始工作项（保留作记录）**

1. 服务端目录发现（支持多版本并存：`March7thHoney-4.7.0` / `-4.6`）
2. 起停 + stdout 捕获 + 日志落盘
3. 端口检查（TCP 21000 / UDP 23301）
4. 版本读取（exe ProductVersion）与 `GAME_VERSION` 声明
5. 客户端-服务端兼容闸门（4.7 ↔ 4.7）
6. 配置 / 数据库 / 日志路径展示

**原验收标准（保留作记录）**：面板起停服务端；版本不匹配时拒绝启动并给出原因；日志实时可见。

---

## P5 — 桌面 UI　✅ 完成（`0.6.0`）

**验收结果：通过。** 详见 `docs/archive/P5-ACCEPTANCE.md`。

删掉旧的 Cyrene 衍生面板，用 Wails v3 + Svelte 4 + TS 重写。

| 工作项 | 状态 |
|---|---|
| Svelte + TS 工程（npm） | ✅ |
| Wails 服务方法绑定 | ✅ `silver-wolf-launcher/internal/app.Launcher.*` |
| 状态推送 | ⚠️ 改为 2 秒轮询，不做事件推送（状态量小，实现与排障成本更低） |
| 深色主题（克制，不用霓虹与粒子） | ✅ |
| 浅色模式 | 未做（原计划即「可选，不阻塞 v1.0」） |
| 四页面可用 | ✅ 逐页真机截图确认 |

**本阶段同时修掉一个 T0 缺陷**：界面每 2 秒刷新时 shell out 三次（`tasklist` / `powershell` / `netstat`），表现为持续弹出控制台窗口。三处全部改为 Windows API，并加了「连续调用 50 次不得产生控制台进程」的回归用例。详见 `docs/archive/P5-ACCEPTANCE.md` §4。

**仍挂着的**

- 前端需单独 `npm install && npm run build`；不构建时程序仍可启动，但显示提示页
- `npm run dev` 无法独立预览（`/wails/runtime.js` 只在 WebView 内存在）
- 浅色模式

**原计划（保留作记录）**

| 页面 | 内容 |
|---|---|
| Home | 两个模式按钮、状态卡、启动/停止 |
| Network | 代理状态、规则、逐条请求日志 |
| Servers | 服务端列表、版本、起停、日志 |
| Settings | 路径、端口、上游代理、白名单 |

**原验收标准（保留作记录）**：四页面可用；无 UI 阻塞主线程；错误可见。

---

## P6 — 更新与打包

**工作项**：

1. 组件版本表（`docs/UPSTREAM.md` 第 3 节的 JSON 落地）
2. GitHub Release 检查（各组件）
3. 版本差异展示 + 下载校验
4. 失败回退
5. 自更新（可选）
6. 打包与发布说明

**验收**：能显示各组件当前版本与上游最新版；更新失败不破坏现有安装。

---

## 里程碑与版本号

| 版本 | 对应 |
|---|---|
| `0.1.0` | P0 完成（本次） |
| `0.2.0` | P1 CLI 可用 |
| `0.3.0` | P2 网络打通（**关键里程碑**） |
| `0.4.0` | P3 注入整合 |
| `0.5.0` | P4 服务端管理 |
| `0.8.0` | P5 UI 完成 |
| `1.0.0` | P6 稳定版 |

---

## 阶段之间的评审点

每个阶段结束必须停下来报告：

1. 本期实际改动（文件清单）
2. 测试与实测结果（含失败项）
3. 与计划的偏差及原因
4. 下阶段的前置是否满足

**P2 结束后无论成败都要停下来**：如果四种重定向方案都无法让请求到达私服，需要重新讨论是否回到"独立客户端副本"方案，而不是继续堆代码。

---

## 明确的排期禁区

- 不在同一轮里同时改代理、注入、服务端三个模块。
- 不在 P2 未打通前开始 P5 的 UI 精修。
- 不为"将来支持其他游戏"提前抽象 Adapter 接口。
