# Changelog

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 的结构，版本号按阶段推进。

## 0.15.1

- 鸣潮首次配置时，如果没有手动选择、运行中的服务端或匹配的 WWMI 预设，优先使用通过本地检查的独立客户端。两套都可用时仍优先国服，国际服使用 HD、国服使用 UHD。
- 统一鸣潮版本识别与启动校验，拒绝格式错误的版本号。保留独立入口、资源完整性及预设检查，不修改 Windows 系统代理。
- 前端单独构建后保留 Go 嵌入资源所需的占位文件。增加版本一致性和启动回归测试，更新开发指南及持续集成分支配置。

## 0.15.0

- 合并桌面端的导航和工具栏。总览改为全幅封面，游戏库使用竖版海报。每款游戏可分别设置两种封面和取景位置。原有自定义图优先，无需联网。
- MOD 的角色分组支持横向浏览和展开，设置页改为顶部页签。活动记录可按游戏和操作搜索。
- 四款游戏共用可筛选、暂停的本地服务端日志。崩铁增加服务端独立自检，验证回环、进程归属、初始化和调度后请求正常退出，不启动客户端。
- 鸣潮识别独立客户端的未完成资源清单。另有共享客户端时仅显示核对到的版本，不改游戏目录、启动目标或 MOD 预设。

## 0.14.2

- 整合多游戏工作区和顶部导航。鸣潮国际服使用 HD 启动参数，保留国服 UHD 配置，WWMI 仅允许匹配入口及明确的画质参数。
- 保留现有本机 Dispatch 探测与端口归属校验，增加 Rust 对照测试，无需为桌面版安装 Rust 或额外网络进程。

## 0.14.1

- 桌面端改用横向导航，游戏切换与常用页面并排，简化 MOD 分组和列表层级。

## 0.14.0

- 所有页面共用右侧顶栏和内容边距。四款游戏的总览、MOD、服务端顺序固定，MOD 和设置的分类栏在窄窗口自动移到上方。崩铁的游戏库和总览共用星球封面。
- 桌面版启动时通过 Windows 清单请求管理员权限。安装器继续按当前用户安装，命令行的普通查询保持原权限。
- 安装和卸载只检查目标文件是否被占用，保留其他目录中正在运行的银狼。目标文件忙时静默安装返回退出码 2。
- 设置页按通用、启动器、当前游戏的 XXMI 组件和高级诊断分组。可以设置启动后的窗口行为、客户端等待时间、默认 MOD 选择、界面缩放和高对比主题。可核对银狼与 XXMI 的路径，并只读查看当前组件的输入、警告和日志设置。崩铁的「路径与端口」支持跨游戏继续编辑草稿。
- 四款游戏共用本地 MOD 库。支持搜索、筛选、收藏、备注、标签、本地预览与快捷键、批量启停、撤销上次切换和保存方案。文件夹或 ZIP 导入后默认停用。
- 识别绝区零的 ZZZ Mod Hub 角色和皮肤分组，支持移动分组和同组单选。保留第三方元数据，检测目录变更与同名冲突。
- 鸣潮 4.0 增加国服和国际服客户端选择。首次使用优先匹配 WWMI，两个客户端共用本地服务端和存档。客户端磁盘离线时，仍可管理路径匹配且可访问的本地 MOD 库。

## 0.13.0

- 游戏库加入原神、绝区零。总览支持选择配套版本，未完成安装的客户端不会启动。选中的版本在桌面和 CLI 之间同步，运行中不能切换。
- 使用本机 Java 和独立 MongoDB 副本托管 AstaPS，原始存档保持不变。Cecilia 使用独立服务目录和本机端口，均无需 Docker。
- 接入已有 GIMI、ZZMI 预设。按客户端真实路径验证启动和 MOD 管理，预设错配时给出原因。启动器不改系统代理。
- 按需读取原神账号、等级和背包，或绝区零角色与装备。支持搜索、分页、按版本隔离日志和取消服务端启动。
- 正式版服务端支持手动检查更新和先备份再更新。本地旧版固定保留，启动、停服和读取存档无需查询远端版本。

## 0.12.1

- 鸣潮与崩铁共用总览封面和状态样式。修复鸣潮页面收窄和侧栏缺少运行状态的问题，服务切换期间禁用重复操作。
- 分开显示客户端、服务端和 MOD 检查结果，区分 WWMI 未安装、游戏目录未设置和目录不一致。

## 0.12.0

- 新增鸣潮 4.0 独立服务端、端口归属检查、日志、只读存档和备份更新入口。
- 将 WWMI 与 SRMI 的 MOD 目录分离。缺少私服入口时仍可管理服务端。
- 减少重复的磁盘探测、配置解析与进程查询。鸣潮工作区停止轮询崩铁快照。

## [Unreleased]

### 新增
- 「服务端」页支持从 GitHub 检查并更新 March7thHoney 正式服（`prod-*`）：下载 `win-x64.zip`，按 GitHub 资产大小与 SHA-256 校验后解压到 `March7thHoney-<版本>`，切换配置并保留旧版本目录；服务端、游戏或会话运行中时拒绝更新。
- 组件页的 March7thHoney 行改用正式服通道与声明版本比对，组件检查可识别 4.8.0。
- 更新下载不读取 `HTTP_PROXY` / `HTTPS_PROXY` 环境变量，优先直连；直连传输层失败且用户启用 Windows 系统代理时，仅 GitHub 资产主机改用系统代理，`api.github.com` 元数据请求始终直连（启动器自更新与服务端更新共用）。
- 服务端首次安装 / 首次启动自动生成 `Config.json` 与 `Config/Hotfix.json`，并把上游默认的 `BindAddress=0.0.0.0` 归一为 `127.0.0.1`（保留备份）；新装的 4.8.0 可直接被启动器拉起。
- 私服启动检测到 Windows 系统代理 / VPN 时，在控制台、会话状态与会话日志给出提醒，不阻断启动、不修改系统设置。
- 连接确认识别 4.8.0 服务端 Info 级的玩家连接日志（中文 / 繁体 / 英文），不再把已进游戏的会话误报为未确认。

## [0.11.0] - 2026-12-13

- 增加首次配置入口、路径填写进度和资源查找，读取服务端端口，按数字比较版本。
- 配置档保存实际启动设置与启用的 MOD 组合。支持预览、切换、恢复和失败回滚，保护旧版无快照记录。
- 诊断页增加近期启动阶段和处理建议，只提取时间及阶段，不展示摘要以外的日志内容到历史列表。

## [0.10.2] - 2026-12-12

- 启动前记录系统代理状态。总览提示上次成功握手与当前代理开关的差异，诊断页单独刷新系统代理，不再沿用网卡缓存。
- 区分读取失败和已关闭。游戏曾连向系统代理且本地分发迟迟未确认时提示核对，保留原有启动选择，不修改系统设置。

## [0.10.1] - 2026-12-12

- 新启服务端需要本次初始化完成记录和本地接口响应，启动与复用均核对 TCP / UDP 端口所属进程。接口探测不跟随重定向。
- 总览和诊断分开显示游戏进程、分发、网关与本地玩家握手。退出后保留最近一次摘要，手动对照流程见 README。
- 诊断只读采样游戏到本机系统代理端口的连接。未确认本地握手时不再把进程启动视作已连服。当前环境仍需人工对照验证。

## [0.10.0] - 2026-12-12

### 启动与配置
- 在总览分别检查官方启动器和本地环境。缺失路径、版本和端口问题可直接定位到设置项或服务端页面。
- 游戏库和实际启动共用已保存的客户端目录。支持重新检测，读取失败时明确提示。
- Ctrl+K 可按名称查找游戏、可用页面、诊断和设置项。方向键选择，Enter 打开，Esc 关闭。
- 路径支持 Windows 原生选择。端口不一致时可把服务端值填入草稿，确认保存后生效。
- 草稿在当前窗口内跨页保留。后台读取失败不再卸载页面，检测到配置变化时暂停保存，避免覆盖。
- 默认总览封面改为原创轨道图。修复预览尺寸误当作素材类型导致的保存失败，总览与游戏库图片可分别更换。

### 稳定性
- 快照请求串行执行，窗口隐藏时暂停全局轮询。会话状态未知或正在运行时禁用停止服务端。
- 更新确认显示本地待应用版本，暂存版本变化时取消确认。未保存设置或快照失效时禁用更新重启与回退。
- 修复已校验的暂存包在重启后因上游检查缓存为空而无法应用的问题，保留签名、会话和后端复核。

## [0.9.12] - 2026-12-07

### 修复
- 更新面板在「还没检查过上游」时把同一句话说两遍（状态句一次、下方提示行一次）。
  提示行现在只在真正需要解释时才出现：会话占用、发布没有可下载包、签名未通过。
- 新增一条用例钉住「同一句话只出现一次」。

## [0.9.11] - 2026-12-07

**重做更新面板的交互。** 功能没变，但「现在能做什么」不再需要读者自己推断。

### 交互
- **状态句只有一个焦点**：`有新版本 0.9.11` / `正在下载 0.9.11` / `0.9.11 已下载，等待应用` /
  `已是最新版本`，第二行才是当前版本与上次检查时间
- **下载进度可见**：快照新增 `updateDownload`，显示已下载 / 总大小与百分比；
  进入验签与解压后只报阶段，不假装 99% 卡住
- **主操作唯一**：未下载时只有「下载并校验」，下载后只有「应用并重启」；
  「回退上一版」降为文字按钮，且没有 `.old` 备份时不再出现
- **重启前确认**：应用与回退都会先问一次（内联确认，不弹系统对话框），
  避免点一下程序就退出
- **技术说明默认收起**：`checksums.txt`、`.old`、签名链放进「这次替换做了什么」
- 状态块只在失败时铺危险底色；有新版本与下载中是正常状态，只让圆点带色
- 会话占用时状态点降级为琥珀，不再出现「绿点 + 黄警告」互相打架

### 组件与令牌
- `button.primary:disabled` 改为中性表面 + 次级文字：淡紫色仍会被读成「可以点」
- 进度条、确认区、折叠区全部使用既有令牌，未新增颜色字面量

### 后端
- `State` 增加 `updateDownload`（stage / done / total）与 `canRollback`
- 下载进度用独立的互斥锁保护，读取返回副本，不把内部指针交给界面

### 测试
- 前端 292 用例（新增 8 个更新面板用例：确认流程、取消、进度、验签阶段、四种闸门）
- `svelte-check` 0 error 0 warning；Go 侧 `internal/app` 全绿

## [0.9.10] - 2026-12-05

**修三个让自更新走不完、或让测试说假话的缺陷。**

### 修复
- **「应用并重启」永远不可点**：`LauncherUpdate` 调用 `deriveUpdateView` 时没传 `staged`，
  即使下载并验签成功，按钮仍然禁用。现在后端快照新增 `updateStaged`（版本 / 是否签名 /
  是否校验），组件据此点亮按钮；判定与 `ApplyUpdate` 共用同一个 `BestApplicable`，
  不会出现「能点却被后端拒绝」的分裂。新增 4 个组件测试钉住四种闸门状态。
- **下载总超时误杀慢网**：`DownloadUpdate` 原来是固定 5 分钟总超时，13 MB 包在
  ~50 KB/s 下必然失败。改为**停滞超时**：只要还在收字节就继续，连续 90 秒零进展才放弃，
  并给出「网络恢复后重试」的明确提示。
- **缺签名清单时要先下完才报错**：新增下载前的 `requireSignaturePlan`，
  发布里没有 `manifest.json` / `manifest.sig` 时直接失败，不浪费一次完整下载。

### 测试
- `internal/app` 与 `internal/session` 的 9 个用例不再读写真实的
  `%AppData%\SilverWolfLauncher`，改用临时目录（`t.Setenv("AppData", ...)`）。
  之前它们在本机因目录权限直接失败，等于这层逻辑长期没被验证；
  跨进程锁测试同时确认子进程沿用父进程的临时目录，否则「通过」也没有意义。

### 升级说明
0.9.9 及更早没有 `updateStaged`，所以从 0.9.9 升级到 0.9.10 仍会看到旧按钮状态；
从 0.9.10 起自更新的界面链路才完整。

## [0.9.9] - 2026-12-04

**自更新接上真实性。** 之前只有「下载物与某个 SHA-256 一致」，而摘要与产物同源，
改包的人把摘要一起改掉就成立。这一版补上 Ed25519 签名的清单，公钥固定在内置二进制里。

### 更新信任链
- 新增生产发布公钥（`internal/update/signature.go`），对应私钥只在发布机与
  GitHub Actions secret 中，不进仓库、不进产物、不被运行时接触
- 发布时由 `cmd/sign-release` 生成 `manifest.json` + `manifest.sig`，
  覆盖版本、平台、架构、资产名、大小与 SHA-256
- 客户端下载后依次校验：`checksums.txt` 完整性 → 签名清单真实性 →
  清单与下载物逐项匹配 → 清单版本与更新目标一致
- 缺少公钥、清单缺失、签名不符、摘要/大小/资产名不符，全部拒绝下载；
  应用替换还要求下载记录带 `signed`

### 发布链路
- `release.yml` 增加 Ed25519 签名步骤：secret 缺失时**直接失败**，
  不再产出「能装、但不能自更新」的包
- 签名前后交叉校验：manifest 摘要 = `checksums.txt` = ZIP 实际 SHA-256
- Release 资产新增 `manifest.json`、`manifest.sig`；发布说明写入公钥指纹
- Authenticode 仍不购买证书、不生成自签证书；其状态在发布说明中如实标注
- 新增 [docs/UPDATE-TRUST.md](docs/UPDATE-TRUST.md)：威胁模型、密钥保管、
  轮换步骤、本地复核命令，以及明确记录的剩余风险（降级/重放与 TUF）

### 行为变化
- 未配置公钥时「应用更新整体禁用」的旧分支，改为只在构建配置损坏时触发
- 就绪度文案从「需先配置发布签名公钥」改为「签名校验可用」

## [0.9.8] - 2026-12-03

**界面重组。** 功能没删，入口重新分层；只影响界面层与两处后端视图。

### 导航
全局区收成四项：游戏库 / 活动 / **资源中心** / 设置。原来独立的「组件」「包」合并成
资源中心（`anyFeatures` 门控：任一可用就显示）；「下载」改成顶栏的**任务中心**；
「更新」不再是导航项，改成顶栏的 `LauncherUpdate` 组件；游戏区的「游戏设置」并入设置。

隐藏规则没变：只隐藏 `not-implemented`，`not-configured` / `unavailable` 仍然显示，
由页面内部告诉用户该去配什么。

### 页面
- 新增 **活动**（操作历史的独立页面）
- 新增 **诊断**（会话日志查看与打开日志目录）
- 新增 **任务中心**（`DownloadTasks` 组件，Dashboard 复用同一组件显示摘要）
- **总览**重排：当前游戏 hero（版本、安装状态、路径、启动私服 / 官方客户端 / 停止服务端）
  → 两种启动方式的说明 → 启动前待处理 → 环境概览（客户端 / 服务端 / 运行状态）
- **组件**页大幅瘦身，剩下的能力并入资源中心

### 后端
`internal/core` 增加 `game-settings` 能力声明，HSR 适配器随之声明；`uiview/games` 与
`uiview/field` 的测试跟着新契约调整。

测试：前端 24 文件 / 284 用例，Go 25 包，`svelte-check` 0 error 0 warning。
## [0.9.7] - 2026-12-03

**重新发一版，只为让发版链路自己跑一遍。** 功能与 0.9.6 完全相同，没有代码改动。

v0.9.6 的 tag 触发 `release.yml` 时，工作流在校验阶段就被拒（0 秒、没有 job）：
step 的 `if` 引用了 `secrets` 上下文，而 step.if 只允许 github / needs / strategy /
matrix / job / runner / env / vars / steps / inputs。已改成 secrets 落到 job 级 env、
再用 `env.X` 判断，并把发版改成幂等（release 已存在就 `--clobber` 补资产，不再整个作业判红）。

修完之后 `main` 的 CI 是绿的，但 v0.9.6 那个 tag 指向修复前的提交，`gh run rerun`
仍然读那份坏文件。所以 0.9.6 的 Release 是用本地验过的产物手动发的，这一版用来验证
「tag → CI 构建 → 契约自检 → 装机验收 → Release」整条链路能自己走通。

安装包、升级、卸载、路径契约与 0.9.6 一致，见 `docs/0.9.6/INSTALLER.md`。
## [0.9.6] - 2026-12-03

**Windows 安装包。** 之前只有 ZIP：普通用户得先解压、自己找目录、自己建快捷方式。
这一版补上正规的 setup.exe，同时把"缺前端也照样出包"的口子堵掉。

### 安装包（NSIS / Modern UI 2）
四页深色向导（欢迎 / 安装位置与快捷方式 / 正在安装 / 完成），中英双语按系统语言自动选。
装到 %LOCALAPPDATA%\Programs\SilverWolfLauncher，RequestExecutionLevel user——
**不需要管理员权限**，只写 HKCU、当前用户目录和当前用户快捷方式；不碰 HKLM、系统代理、
hosts、证书存储，也不加 Defender 排除项。构建脚本每次回读 setup.exe 清单断言
sInvoker 并拒绝 
equireAdministrator。

### 升级与卸载
InstallDirRegKey 沿用上次的安装位置；DisplayVersion 判断全新安装还是升级。
配置、日志、security 缓存、游戏/服务端/MOD 路径全程不动。卸载只删安装器自己放进去的
四个文件、两个快捷方式和 HKCU 卸载项；$INSTDIR 只在空了才移除。
程序正在运行时先发 WM_CLOSE（等同点窗口的叉），被拒才提示重试，全程不强杀。

### 前端不再可能被静默漏掉
uild.ps1 以前缺 rontend/node_modules 时只警告一句就继续，产出界面空壳的 exe。
现在缺依赖先 
pm ci（按 lock，确定性），装不上就失败；构建完再用
rontend/dist/index.html 里的资源哈希名回查 exe，package.ps1 与
uild-installer.ps1 各再查一次。

### WebView2 缺失时给出说明
Wails v3 alpha 在缺 WebView2 时只记日志就返回，窗口空白、用户无法判断。
现在 main.go 启动前探测，缺失时弹说明框并给微软官方下载页；安装器也探测并在
安装页显示状态。**不把运行时装进安装包**，也不静默联网安装。

### 发布产物
dist\ 现在四个：setup.exe、ZIP、checksums.txt（更新器契约，格式不变）与
installer-checksums.txt（安装包自己的清单）。两份分开是因为更新器把
checksums.txt 钉死成"只有一条、键是 .zip"，塞 setup.exe 进去会让它拒绝更新。
新增 scripts/installer/test-installer.ps1：24 项实机验收（含中文+空格路径、
升级保留数据、运行中阻断、卸载保留配置、便携包可启动），已接入 CI。

### 签名
支持 Authenticode（scripts/signing.ps1，CI 走 Secrets），但仓库目前没有有效证书，
所以 0.9.6 产物**未签名**。不自签冒充发布者，发布说明里如实写明。
## [0.8.1] - 2026-11-30

**R6 — Release & Runtime Hardening。** 解决 Issue #4 的 13 项。整改矩阵见
`docs/archive/R6-IMPLEMENTATION-PLAN.md`，验收报告见 `docs/archive/R6-ACCEPTANCE.md`。

### 发布校验契约（R6-01）
`package.ps1` 写的 `checksums.txt` 列的是 zip **内部**文件，而更新器查的是 **zip 自身**的条目——
这个条目永远不存在，等于按 0.8.0 打的包在任何情况下都无法通过校验。现在外置
`dist/checksums.txt` 记录 zip 的 SHA-256，包内清单改名 `MANIFEST.txt` 划清用途。

### 更新的互斥与事务（R6-02 / R6-03）
有会话在跑、状态未知、或另一次更新在进行时，替换与回滚一律拒绝（后端判断，不靠按钮）。
替换流程改成有记录的事务：旧文件只改名不删除、任一步失败都尝试还原、记录里存新旧哈希，
下次启动据此判断「现在跑的是哪一版」。等待进程退出超时不再被忽略。

### 真实性边界（R6-04）
文档此前把 SHA-256 当成能证明发布者身份的依据，这是错的。现在区分
**完整性**（校验和）/ **真实性**（Ed25519 签名清单）/ **授权**（用户点击）。
生产签名公钥未配置时，**应用更新整体禁用**，而不是降级为只校验摘要。

### 下载与版本（R6-05 / R6-06）
10 秒总超时会截断 5 分钟的下载上下文 → 拆成查询与下载两个 client。每次下载独占暂存目录，
失败即清理；PE 校验从「两个字节 MZ」升级为 DOS 头 + PE 签名 + 架构 + PE32+。
选版本不再用字符串比较（那会把 0.9.0 排在 0.10.0 前面），改为读下载记录按语义版本排序。

### 运行状态与防护（R6-07 / R6-08 / R6-09 / R6-10）
状态文件损坏不再被当成「没有会话」，改为 unknown 并在危险操作前拒绝；写入改为唯一临时名
+ MoveFileEx 原子替换。多个同名服务端进程时拒绝选择。监听地址统一为 IPv4 回环
（`::1` 现在明确拒绝——程序连不上它）。**NULL DACL 曾被判为「默认拒绝、因此安全」，
而 Windows 上它等于所有人完全控制**，现已按 broad 处理。

### 测试与文档（R6-11 / R6-12 / R6-13）
前端 22 项（含 11 项更新交互判定）；后端新增约 90 项。CI 增加发布契约自检，
并把打包提到 `go test` 之前，否则真实产物集成测试会静默跳过。

### 仍未完成
生产签名密钥未生成（需要所有者授权），因此**应用更新处于禁用状态**；
真实私有渠道下载仍待 #3 的渠道决定。二者都在 #3 跟踪。

---
## [0.8.0] - 2026-11-30

更新器与发布系统。分六步，逐步提交。

**这一版有一处没验证到底**：自更新的下载路径只在本机 httptest 上跑通过，真实仓库是 PRIVATE，
匿名 API 取不到 release 资产，所以「从 GitHub 下载我们自己的发布」从未真实执行。
代码保留、功能不删，待补项见 #3。版本号照样升到 0.8.0，因为已实现的部分是能用的；
没验证的那一段在下面单独标出，不混在"已完成"里。

### 1 组件登记表
`internal/components` 声明启动器由哪些东西组成、各自怎么检查（release / self / none）。
嵌入二进制，打包后不会出现「程序更新了但登记表还是旧的」。
新「组件」页显示每项的本地真实版本：启动器、根证书（指纹+到期+信任）、
CyreneHook、SRMI、服务端（在跑时显示 PID）。**外部程序只登记，不代为下载。**

### 2 自更新检测
查 GitHub Releases，与 `internal/version` 比对，结论缓存 6 小时。
界面轮询的快照只读缓存，不在轮询路径上发网络请求。
没有 Release 时退到 tags 取版本号；两处都 404 则明确报「仓库无法匿名访问」——
不静默当成「没有新版」，否则用户会以为一个从未成功的检查在正常工作。

### 5 外部组件检测（只读）
展示 M7H 与 XXMI 的上游最新版本，并给出发布链接。**不做版本比对判断。**

原计划假设本地版本与上游可比对，实测不成立：M7H 的 `target_commitish` 是 `main`
而非哈希；SRMI 本地是 3DMigoto DLL 版本、上游 tag 是 XXMI 启动器版本，两者不同源。
强行比对会让两者永远显示「有更新」。所以状态标 `unknown` 并说明原因——
宁可说「没自动判断」，不给假阳性。

### 6 发布包
`scripts/package.ps1` 产出 `dist\SilverWolfLauncher-<ver>-win-x64.zip`：
桌面端 + LICENSE + THIRD_PARTY_NOTICES + README + `checksums.txt`。
CHECKSUM 自检通过。CI 也跑打包并上传 artifact。
新增 `THIRD_PARTY_NOTICES.md`，区分「编译进二进制」与「被调用但不分发」。

### 3 下载、校验与替换
`update.Fetch` 下载 zip 与 `checksums.txt`，**校验和不符或清单缺条目一律拒绝**，
不提供跳过开关。解压后再验一次 MZ 头，防止把 HTML 错误页当成新程序换上去。

替换由「新版本自己」完成：拉起暂存目录里的 exe 带 `--apply-update`，
它等老进程退出后把旧文件改名 `.old`、复制新文件到位、再拉起。
失败时把 `.old` 改回去，不留一个没有 exe 的目录。

端到端实测（临时目录，假文件）：
`app.exe` → `NEW BUILT EXE`，`app.exe.old` 保留 `OLD BUILT EXE`。

### 4 回退
`--rollback` 用 `.old` 恢复，把出问题的版本留成 `.bad` 便于事后确认。
没有备份时明确失败且不改动目标文件（实测：退出码 1，文件内容未变）。

### 仍未完成：真实渠道的下载
第 3 步的**下载部分只能在本机用 httptest 验证**（完整链路：release JSON → 选包 → 下载 →
校验和 → 解压 → exe 字节一致）。真实仓库是 PRIVATE，匿名 API 取不到 release 资产，
所以「从 GitHub 下载我们的发布」这条路径从未真实执行。

替换与回退不受影响——它们是纯本地逻辑，已端到端验证。

延期项与解除条件记录在 issue #3，共九项。

---
## [0.7.1] - 2026-11-30

补完 R2.3：端口归属 PID。这是 R1–R5 里唯一挂着的未完成项。

### 问题

「端口有人监听」不等于「是我们的服务端在监听」。R2 之后仍有一个缺口：
端口被一个陌生进程占着时，`WaitPorts` 会认为服务端已就绪，代理把流量转过去，
然后全线 `tls=fail` / `502`——真正的原因是 21000/23301 上坐着的不是我们的服务端。

### 改动

R3 的端点表读取早已封装好，只是丢掉了 PID 字段：

```
MIB_TCPROW_OWNER_PID: state, addr, port, raddr, rport, pid   → pid 偏移 20
MIB_UDPROW_OWNER_PID: addr, port, pid                        → pid 偏移 8
```

- `win.TCPOwner` / `win.UDPOwner` 返回真实持有者 PID，`IsTCPListening` / `IsUDPListening` 成为薄封装
- 启动前检查：已在监听的端口，持有者必须是我们认定的服务端；否则拒绝，并打印**持有者的 exe 路径**
  （只给 PID，用户还得自己去查）
- 启动后复查：覆盖「检查通过、之后端口被抢走」的竞态
- 界面：端口后面显示真实持有者 PID，归属不一致时给出提示

### 验证

`gofmt` 干净 / `go build` / `go vet` / `go test ./...` exit 0；
新增 5 个用例（TCP/UDP 归属、非法端口、陌生进程占用、空闲端口放行）；
`svelte-check` 0 error；`npm test` 11 passed；两个产物构建成功，CLI 报 0.7.1。

---
## [0.7.0] - 2026-11-30

**稳定性版本。** 不新增功能，只修可靠性。五个阶段各自独立提交，验收报告在 `docs/archive/R1..R5-ACCEPTANCE.md`。

### R1 会话生命周期
跨进程独占锁（`session.lock`，共享模式 0，进程死即释放）+ 共享状态文件
（`session.state.json`，原子写）。`Running.Session` 此前声明了但从未赋值，永远是 false；
现在来自状态文件且要求 PID 仍存活。官方模式改为走自己的会话进程（`--official`），
与私服共用同一把锁——此前界面直接 exec 启动器，官方服开着也能再点私服。

### R2 服务端身份
复用服务端前先取它的完整 EXE 路径并比对目录。此前只要进程名叫 March7thHoney 就复用，
4.6 在跑而配置指向 4.7.0 时，版本闸门查的和实际跑的不是同一个东西。
版本声明改为严格读取：读不到就拒绝启动，不再退回目录名。端口无效同样拒绝。

### R3 网络可靠性
`Stop()` 只关监听器就等 WaitGroup，而空闲 keep-alive 连接永远不结束——会话卡在「正在收尾」，
锁不释放。现在跟踪并关闭所有连接，等待也有上限。补全 dial/TLS/响应头/空闲超时；
隧道两个方向传 EOF；8 MiB 缓冲上限超限时返回 502 而不是静默截断；
四个服务端地址做 loopback 硬校验；`LoopbackOnly` 不再硬编码为 true。

### R4 注入与证书
注入侧补上写入字节数、远程线程退出码（`LoadLibraryW` 返回值）、逐 DLL 结果——
此前 DLL 没加载成功也会被当成成功。证书侧禁止静默重建：证书损坏、私钥缺失、
即将过期都报错而不是覆盖成一张不受信任的新 CA；新增 `DiagnoseCA` 报告信任状态与私钥 ACL。

### R5 UI 与工程质量
统一 UI 与 CLI 的会话判定（`session.Active()`）；服务端运行/游戏运行/会话中禁止切换版本；
前端 11 个单元测试（vitest）；Windows CI；许可证归属修正；Defender 排除范围从整个
`D:\01_MyProjects` 收到本项目两个目录。

### 已验证关闭
- **mod 渲染可见性**：2026-11-30 用户实测确认。`Mods` 下的银狼立绘包与绯英
  `Evanescia Sonata` 皮肤在游戏内均可见。此前只有「加载」有强证据（`Hash=6d15aa95` 命中），
  现在「渲染」也确认了。

### 已知未完成
- R2.3「端口归属 PID」未实现，用「端口在监听 + 服务端进程存在」两条间接判据替代（见 R2 报告 §5）

---
## [0.6.4] - 2026-11-30

### 修复：桌面端被 Windows Defender 删除，且无法重新构建

`SilverWolf.exe` 被判为 `Behavior:Win32/DefenseEvasion.A!ml` 并隔离。原因是二进制里
含 DLL 注入实现（`VirtualAllocEx` → `WriteProcessMemory` → `CreateRemoteThread`），
正好是行为启发式最敏感的形状。**连链接阶段在 `%TEMP%` 里的临时产物也被删**，
所以不只是「运行被杀」，而是根本构建不出来。

处置：

- 用户授权排除 `D:\01_MyProjects`（`Add-MpPreference -ExclusionPath`）
- 新增 `build.ps1`，把 `GOTMPDIR` 指到项目内 `.local\tmp`
  —— 只排除输出目录不够，构建临时目录也得在排除区内
- 文档新增 `DEVELOPMENT.md` §2.2.1 说明这两条必须同时成立

这不是程序缺陷，注入类工具普遍被误报（XXMI、3DMigoto 同理）。

### 修复：版本号在三处各写一份，界面长期显示旧版本

界面底部一直显示 `v0.6.0` 而实际已是 `0.6.3`。现在版本号唯一定义在
`internal/version`，CLI 与界面都从那里取；界面通过 `State.version` 显示。

### 修复：前端类型检查不干净

`import('/wails/runtime.js')` 让 svelte-check 报 `Cannot find module`（该文件只存在于
WebView 里）。`declare module` 对路径式模块名无效，改为把地址用数组拼成变量，
TS 与 Rollup 都不再静态追踪它。`svelte-check` 现在 0 error / 0 warning。

### 验证

`gofmt` 干净 / `go build` / `go vet` / `go test ./...` 全部 exit 0；
`svelte-check` 0 error；界面启动正常，底部显示 `v0.6.4`。

---

## [0.6.3] - 2026-11-30

### 更正：撤销 0.6.2 里「私服登录后画面全黑」的结论

那个结论是错的，原因在测量方法，不在游戏。

我用窗口截图（`PrintWindow`）抓 D3D 窗口得到全黑画面，据此判断游戏没渲染。
但同一次运行的**屏幕区域采样**（`CopyFromScreen`，每 10 秒一次）显示平均亮度在
23–133 之间持续变化，游戏内截图也显示场景、HUD、四人队伍、水印全部正常。

`PrintWindow` 抓 D3D 窗口且窗口不在前台时返回全黑；3DMigoto 的覆盖层走独立绘制路径，
于是造成「只有覆盖层、其余全黑」的假象。

**教训**：判定画面是否渲染不能依赖单一窗口截图；同一结论至少用两种独立方法交叉验证。
已写入 `docs/COMPLIANCE.md` 缺口 5 与 `docs/DEVELOPMENT.md` 的验证约定。

保留一条真实但非阻塞的观察：`Fate` 与 `OnlinePlayRoom` 两个模块的解包异常确实存在，
但被捕获后只打日志，游戏正常运行。属上游噪声，不影响本项目。

### 结论修正后的状态

私服模式**完全可用**：登录、进场景、HUD、水印、队伍均正常。
`docs/COMPLIANCE.md` 缺口 5 由「未解决的阻塞问题」改为「撤销，测量方法错误」。

---

## [0.6.2] - 2026-11-30

安全清理 + 一次真实 mod 加载验证，并发现一个此前未被发现的私服可用性问题。

### 安全：CA 信任残留清理（任务书偏差 5）

| 项 | 前 | 后 |
|---|---|---|
| 机器级根证书 | 2 条 | **0 条** |
| 用户级根证书 | 3 条（含重复 + 2026-10-10 旧证） | **1 条**（当前在用） |
| 私钥 ACL | `Authenticated Users` 可改 + `BUILTIN\Users` 可读 | 仅当前用户 |

备份在 `%TEMP%\ca-backup-20261130-082159\`。新增 `TestLoadRealCA`（默认跳过，
`SW_CA_DIR` 启用）用真实证书目录验证 MITM 仍能加载证书与私钥。

过程中踩到：提权进程里 `X509Store.Remove()` 会挂住（CryptoAPI 缺少消息泵），
改用 `certutil -delstore` 才走通。

### 验证：mod 加载链路

用 GameBanana 的 `More Pictures For WelcometoTheCosmicCity` 做真实加载测试
（SHA256 `222F0E73…`，只有 dds + ini，无可执行文件）。3DMigoto 日志确认：

```
Searching  "...\Mods\WelcometoTheCosmicCity\*"
Processing "...\WelcometoTheCosmicCity.ini"
global $\mods\...\swapvar=0.000000
Hash=000000006d15aa95          ← mod 的目标哈希被命中
```

渲染可见性仍待验证——被下面这个问题挡住了。现场已完全还原。

### 发现：私服登录后画面全黑（未解决）

登录成功、`key exchange successful`、覆盖层显示 `UID:10002`，但画面一直是黑的：

```
[Network] Deserialize CCNGMFEFNKG meet exception
  InvalidProtocolBufferException: tag with an invalid wire type
RPG.Client.AdventurePhase:_OnLoadingFinish()   → NullReferenceException
```

同一时刻服务端发出 `FiveDim response: cmd=2254, payload=0805`。这是游戏数据通道
（UDP/KCP → 127.0.0.1:23301）上的协议问题，**不经过 HTTP 代理**，与启动器、MITM、mod 均无关。

此前 P1–P4 的验收只到「登录成功」，没有人确认过画面能渲染——这一条是盲区，已记入
`docs/COMPLIANCE.md` 缺口 5。

---

## [0.6.1] - 2026-11-30

优化 + 任务书逐条对照。

### 性能：`Snapshot` 37.0 ms → 9.0 ms（4.1×）

界面每 2 秒调用一次，先把耗时拆开量：

| 项 | 前 | 后 | 手段 |
|---|---|---|---|
| 网络环境枚举 | 27.3 ms | 0（命中缓存） | 5 s TTL 缓存 |
| 进程枚举 | 12.7 ms | 6.2 ms | 两次全表扫描合并为一次 |
| 版本信息 | 每轮重读三文件 | 命中时零 IO | 按「路径 + mtime + 大小」缓存 |
| 会话日志 | 整份读入 | 从尾部按块回溯 | 日志随时长增长，整读越来越贵 |

### 修复
- **TCP 端点表行结构用错**：TCP 的 `MIB_TCPROW_OWNER_PID` 比 UDP 多一个 `dwState` 在前，
  端口偏移是 8 而非 4。写错不会报错，只会「永远查不到」。新增的 `TestIsTCPListening` 抓到了它。
- `netenv` 只对 Up 的网卡取地址（每块网卡取地址都是一次系统调用）

### 功能
- **官方服模式接入界面**（任务书 §七 要求的双模式此前只有 CLI 有）

### 诚实说明：两项不是性能优化
1. **端口探测换成查表反而更慢**：`TCPOpen` 68 µs vs `TCPListening` 120 µs。
   loopback 上端口未监听时 connect 立刻被拒，我原先「要等 300 ms 超时」的判断是错的。
   保留查表是为了**不每 2 秒往服务端戳一个空连接**，用 52 µs 换语义干净。
2. **`netenv.Detect` 仍 25.8 ms**：只对 Up 网卡取地址几乎没有改善，瓶颈是 `net.Interfaces()` 本身。
   所以改为应用层缓存，而不是继续抠这个函数。

### 文档
- 新增 `docs/COMPLIANCE.md`：任务书十节逐条对照、5 处偏差与缺口、完成度
- 新增基准：`BenchmarkSnapshot`（冷/热缓存）、`BenchmarkFindByName*`、`BenchmarkTCPListening/OpenClosed`、`BenchmarkDetect`

### 验证
`gofmt -l` 空 / `go build` / `go vet` / `go test ./...` 全部 exit 0（11 个包）；
新增用例 5 个（TCP 监听 ×2、tail 大文件窗口扩容、空文件、缺失文件）。

---

## [0.6.0] - 2026-11-30

**P5：桌面 UI。** 删掉 P0 时期的旧 Wails 面板，用 Wails v3 + Svelte + TS 重写。

### 移除
- `launcher_windows.go` / `launcher_windows_test.go` / `ui/`
- 旧 `main.go` 重写为 GUI 引导 + `--private` 无界面分支

旧面板服务的是 `Launcher/Start-Cyrene.cmd`，该入口早已随目录删除而失效。

### 新增
- `internal/app` —— Wails 服务层：`Snapshot` / `StartPrivate` / `StopServer` / `ServerUse` / `SaveSettings` / `SessionLog` / `ProxyLog` / `OpenFolder`
- `frontend/` —— Svelte 4 + TS + Vite，四页面：总览 / 网络 / 服务端 / 设置
- `silverwolf.exe --private` —— 同一二进制的无界面会话入口，GUI 通过它拉起会话（提权只能来自新进程）

### 修复 T0 级缺陷：每两秒弹一个控制台窗口
界面的 `Snapshot()` 每 2 秒执行一次，而调用链里有三处 shell out，合计每次刷新创建 4 个控制台进程：

| 位置 | 原实现 | 改为 |
|---|---|---|
| `proc.FindByName` | `tasklist` | `CreateToolhelp32Snapshot` |
| `hsr.Server.ProductVersion` | `powershell.exe` | `version.dll` 读 PE 版本资源 |
| `hsr.UDPListening` | `netstat` | `iphlpapi.GetExtendedUdpTable` |

没有选择用 `CREATE_NO_WINDOW` 隐藏窗口——那只是藏症状，每次刷新仍要创建四个进程。CLI 从未暴露该问题，因为 `status` 只调用一次。

三条回归用例断言这些函数「连续调用 50 次不产生新的控制台类进程」。现场用 WMI `__InstanceCreationEvent` 追踪 30 秒：界面子进程为 0。

### 文档
- 新增 `docs/archive/P5-ACCEPTANCE.md`（含 T0 事故的根因与验证方法）

### 验证
`gofmt -l` 空 / `go build` / `go vet` / `go test ./...` 全部 exit 0（11 个包）；新增 12 个用例。

---

## [0.5.0] - 2026-11-29

**P4：服务端管理收尾。**

### 新增
- **端口一致性守卫**：启动前读服务端 `Config.json`，比对 `HttpServer.Port` / `GameServer.Port`，
  不一致直接拒绝并给出带数字的修复命令。
  价值在于：这类不一致原本的表现是「等就绪挂到 5 分钟超时，然后报服务端没起来」，
  几乎无法归因。守卫在提权之前就拦下。
- `silverwolf-cli server list|use|info`
  - `list`：列出版本、声明支持的客户端版本、端口、数据库类型，标出当前
  - `use <版本>`：切换并把端口对齐到目标服务端的 `Config.json`（不对齐就会撞上上面的守卫）
  - `info`：运行配置只读展示，含 `PublicAddress` 是否 loopback
- `silverwolf-cli logs [-f] [-n N]`：查看服务端输出，`-f` 跟随
- `internal/hsr/runtime.go`：解析服务端 `Config.json`
- `hsr.ServerLogPath`：日志路径唯一定义（从 `session` 迁来）
- `status` 增加监听地址、可选版本、端口不一致提示

### 变更
- `internal/session` 不再自带 `serverLogPath`，改用 `hsr.ServerLogPath`

### 实测
```
$ silverwolf-cli server use 4.6
已切换到 March7thHoney-4.6
客户端声明支持 4.6.0
$ silverwolf-cli status
  兼容      否（客户端 4.7 vs 服务端 4.6）

$ silverwolf-cli config --http-port 21001 --save
$ silverwolf-cli start --mode private
错误: 端口不一致：配置里 dispatch/gateway 是 21001，服务端 Config.json 实际是 21000。
```

`logs -f` 实测追加两行后 1 秒内出现在输出中。

### 明确没做
编辑服务端 `Config.json`（服务端退出会回写）、SQLite 浏览、备份还原（`Ops\Scripts` 已有）、
日志级别过滤（由服务端自身控制）。

### 文档
新增 `docs/archive/P4-ACCEPTANCE.md`。

### 验证
`go build` / `go vet` / `go test ./...` 全部 exit 0（10 个包）；`gofmt -l` 为空；新增 5 个用例。

---

## [0.4.0] - 2026-11-29

**P3：SRMI / 3DMigoto 注入整合。** 顺带解决了挡在 P3 前面的那个前提问题。

### 结论：`[Loader] loader` 不挡自行注入

`SRMI\d3dx.ini` 写着 `loader = XXMI Launcher.exe`，一度怀疑 DLL 会因此拒绝被我们注入。实测**不挡**：

```
D3D11 DLL starting init - v 1.3.3.0 - Sun Nov 29 22:00:11 2026
3DMigoto path: D:\06_Game-Lab\XXMI-Launcher\SRMI\d3d11.dll
> Reloaded config in 0.358s
```

游戏启动后 2 秒完成初始化，配置与 `Core/SRMI/main.ini` 全部加载，**零告警**。
原因与该段自己的注释一致：`[Loader]` 是给**外部 3DMigoto Loader 可执行文件**用的约定，直接注入走另一条路径。

**因此不需要改 `d3dx.ini`，也不需要经过 XXMI Launcher。**

### 新增
- `internal/srmi` —— SRMI 定位、校验、只读枚举
  - `FromXXMIConfig`：从 XXMI 配置的 `Importers.SRMI.Importer.importer_folder` 解析
  - `Locate` / `Validate` / `Mods` / `ShaderFixes` / `IniLoader` / `LogSize`
- 会话：模型注入接入（默认关闭），注入顺序 CyreneHook → d3d11.dll
- **注入结果自检**：退出时比对 `d3d11_log.txt` 增量，增长才算真的接管了 D3D11
- 注入失败信息带 DLL 名，能直接看出是哪一步断的
- `config --srmi DIR` / `--enable-mods on|off`；`status` 展示 SRMI 与 mod 数

### 实测（22:00:07–22:01:10）
```
22:00:08 注入 CyreneHook.dll
22:00:08 注入 SRMI\d3d11.dll
22:00:11 3DMigoto init（+2s）
22:00:28 Combo login validated. uid=10002
22:01:10 统计：redirect 76 / tunnel 5 / 3DMigoto 日志 +936 字节
```

### 未验证
`SRMI\Mods` 是空目录，**「装 mod 能看见」本次无法证明**。注入链路的上游环节已全部验证，缺的只是渲染可见性那一步：装任一 mod 到 `Mods\<名字>\` 后重跑即可，不需要改代码。

### 发现的冲突
XXMI 的 `run_pre_launch` 指向 `hsr-prelaunch.cmd`，而该脚本内部起的是 **March7thHoney-4.6**，与本项目的 4.7.0 不一致。本项目拥有启动权（直接启动 StarRail.exe，不经 XXMI），正常路径下该脚本不会执行；从 XXMI 启动才会拿到 4.6。已在 `docs/archive/P3-ACCEPTANCE.md` 记录，不在代码里强行接管 XXMI 配置。

### 文档
- 新增 `docs/archive/P3-ACCEPTANCE.md`
- `ARCHITECTURE.md` §5 重写：注入顺序已验证、`[Loader]` 结论、自检机制、失败上报

### 验证
`go build` / `go vet` / `go test ./...` 全部 exit 0（9 个包）；`gofmt -l` 为空；新增 8 个用例。

---

## [0.3.1] - 2026-11-29

把今天验证通过的私服链路固化成一条命令：**`silverwolf-cli start --mode private`**。

### 新增
- `internal/upstream/cyrene/patchproxy` —— vendored Cyrene `pkg/patch-proxy` v1.3.0（MIT）
  - 根证书目录可配置，不再依赖进程启动目录
  - `fmt.Printf` 换成结构化事件，补齐 **HTTP 状态 / 字节数 / 耗时**
  - `InstallTrust` 只写 `CurrentUser` 根存储，不再写机器级（上游是先机器级后用户级）
- `internal/platform/win` —— 多 DLL 挂起式注入 + `IsElevated` / `RunAs` 自提权
- `internal/session` —— 会话编排：版本闸门 → 起服务端 → 等端口 → 起代理 → 注入启动 → 等待 → 收尾
- `internal/config` —— 新增 `caPath` / `hookDLL` / `proxyPort`，含盘符探测与校验
- 会话文本日志 `logs/session-*.log` 与请求 JSONL `logs/proxy-*.jsonl`
- `THIRD_PARTY_NOTICES.md`、`docs/archive/P2-ACCEPTANCE.md`

### 变更
- `start --mode private` 从「只起服务端」变成完整私服会话
- `status` 新增「私服链路」段（根证书 / 注入 DLL / 就绪）
- `config` 新增 `--ca` / `--hook` / `--proxy-port`
- 删除 P1 遗留的死代码 `cliLogPath`

### 实测（2026-11-29 20:47:41–20:48:33）
Clash `tun: true` / `mode: rule`，系统代理关闭，全程未改动。

```
20:47:41 服务端已启动（PID 26112）
20:47:42 代理监听 127.0.0.1:53808 → http://127.0.0.1:21000
20:47:43 游戏已启动（PID 8360）
20:48:06 [DispatchServer] query_dispatch
20:48:08 Combo login validated. uid=10002
20:48:09 [GatewayServer] query_gateway
20:48:33 游戏已退出，代理已停止。统计：redirect 49 / passthrough 0 / tunnel 5
```

请求日志 54 条，六字段缺失 **0 条**。

### 验证
`go build` / `go vet` / `go test ./...` 全部 exit 0（8 个包）；新增 10 个用例。

---

## [0.3.0] - 2026-11-29

**P2 关键里程碑：私服链路在真实客户端上跑通，登录成功。**

### 实测证据

条件：Clash 保持 **TUN + `mode: global`** 全程未动，未改系统代理，未装新证书。

```
[18:00:53][DispatchServer]  Client request: query_dispatch
[18:01:27][ComboLoginV2]     Combo login validated. uid=10002
[18:01:27][GatewayServer]    Client request: query_gateway
[18:01:44][GameServer]       New connection from 127.0.0.1:55557.
[18:01:44][GameServer]       PlayerGetToken accepted. uid=10002
[18:01:44][GameServer]       127.0.0.1:55557 key exchange successful
[18:01:45][<OnHandle>d__0]   FiveDim response: cmd=2254
```

游戏侧 `UDP 127.0.0.1:55557 → 127.0.0.1:23301`，KCP 握手完成。

代理统计：CONNECT 32 / MITM 成功 27 / tunnel 5 / 转发到 21000 共 86 次。

### 结论
- **方案 E（`CYRENE_PROXY` + CyreneHook）确认为主方案。系统代理一次未碰。**
- CyreneHook 的覆盖面经真实客户端验证足够，11-27「游戏不走代理」的判断被推翻——游戏确实会走。
- `redirectDomains` 的三条后缀（`bhsr.com` / `hoyoverse.com` / `mihoyo.com`）全部命中实测流量，无需增补。

### 观察到的事实
- **真实 dispatch 域名：`globaldp-prod-cn01.bhsr.com`**（实测得到，非猜测）
- 客户端会在一次登录中重试 dispatch；日志层须把重试当常态
- 客户端会发 `HEAD` 探活请求
- 日志上报域（`*-log-upload-*`、`apm-log-*`）也被转发进 21000，可选择性改为 tunnel 降噪
- 游戏自身仍有 2 条公网 IPv6 连接经 TUN——属非目标流量，预期行为

### 文档
- 新增 `docs/archive/P2-VERIFICATION.md`

### 现场
游戏、服务端、探针全部结束；21000/23301 已释放；`ProxyEnable=0` 与证书数量均与试验前一致；临时目录已删。

---

## [0.2.4] - 2026-11-29

P2 可行性探针。**未启动游戏、未改系统代理、未装证书。**

### 证伪
上一版把 P2 的核心定义为「MITM 改写 `query_gateway` 响应里的服务器地址」。实测表明**不需要**：

```
dispatch（136 B → 101 B protobuf）  region.dispatch_url = http://127.0.0.1:21000/query_gateway
gateway （3892 B → 2919 B protobuf）服务器地址 127.0.0.1 + varint 23301
```

M7H 的 `HttpServer.PublicAddress` 与 `GameServer.PublicAddress` 本就配成 `127.0.0.1`，服务端已经把自己完整宣告在 loopback 上。客户端不需要任何地址改写，KCP/UDP 直连 loopback 天然不进 Clash 规则引擎。

### 验证
- `https://sdk.hoyoverse.com/query_dispatch` 经 MITM → `[fwd] -> 127.0.0.1:21000`，返回体与直连**逐字节相同**
- `query_gateway` 经 MITM 200 / 3892 B / **16.5 ms**
- 非白名单域 `example.com` `redirect=false`，纯 tunnel 200，未被改写
- 服务端日志同步出现 `Client request: query_dispatch` / `query_gateway`

### 范围变化
| 项 | 变化 |
|---|---|
| 改写 gateway 地址 | **删除** |
| MITM 转发 hoyoverse → 21000 | 已验证，直接移植 |
| 出口直连 | 已验证 `Transport.Proxy=nil` 生效 |
| 结构化日志 / 生命周期 / 残留检测 | 仍需自建 |

P2 工时估算由 20–35 h 下调至 **10–18 h**，总剩余 57–94 → **47–77 h**。

### 唯一剩余未知
`StarRail.exe` 是否真的走我们给的代理（CyreneHook 覆盖面）。11-27 的「10~32 条连接进 7897」在代理本身可用之后，只剩这一种解释。需一次经批准的真机测试。

### 文档
- 新增 `docs/archive/P2-PROBE.md`（实验记录、被证伪的推论、修订后的范围、清理确认）
- `ARCHITECTURE.md`：§4.2.1 推论改为证伪结论；ADR-006 未决项收敛
- `ROADMAP.md`：P2 工作项与工时修订

### 现场
服务端已停止、21000 已释放、无残留进程；`ProxyEnable=1` 与 3 条 Cyrene 根证书均与实验前一致（探针 CA 只存在于 `%TEMP%`）。

---

## [0.2.3] - 2026-11-29

用户把 Clash 从「TUN + 全局」改成「系统代理 + 规则模式」，重新取证并修正上一版留下的语义错误。

### 环境（复测）
```
enable_tun_mode: false       Meta 网卡与 0.0.0.0/1、128.0.0.0/1 路由均已撤
mode: rule                   规则恢复生效
enable_system_proxy: true    ProxyEnable=1 → 127.0.0.1:7897
ProxyOverride: localhost;127.*;192.168.*;10.*;172.16.*-172.31.*;*.local;<local>;1.1.1.3
```

### 修复
- **移除 `netenv.Report.MustUseLoopback()`**：它由 `TunnelUp()` 推导，TUN 一关就返回 false。
  但「私服链路只用 loopback」是本项目固有约束，不是环境副产品——环境变化只该改变理由，
  不该改变结论。现在 `Detect()` 只描述环境，`status` 无条件打印固有约束行。
- 提示文案随之调整：系统代理不再表述为「干扰」，而是「遵守系统代理的应用会被转发」。

### 新增
- 回归测试 `TestAnalyzeSystemProxyOnlyNoTunnel`：TUN 关闭 + 系统代理开启时不得误报隧道

### 方案排序变更
系统代理是全局用户设置，接管它会把浏览器等无关应用一起卷进我们的 MITM。因此：

| 方案 | 上一版 | 本版 |
|---|---|---|
| E `CYRENE_PROXY` + CyreneHook | 与 A 并用 | **主方案**（按进程生效，无残留） |
| A 系统代理接管 | 主方案 | 兜底（仅当 E 覆盖面不足） |
| B Clash 规则 | 无效，放弃 | 技术可行，但**原则性放弃**（依赖 Clash 即受其影响） |

### 新发现（风险 10）
根证书存储中有 **2 张** `CN=Cyrene Launcher Proxy`，同时装在 `CurrentUser\Root` 与
`LocalMachine\Root`，其中一张是 2026-10-10 的旧证书；对应私钥位于
`Tools\patch\cyrene-ca-key.pem`。机器级信任一张私钥可控的 CA 属可滥用状态。
已记入 `P0-REPORT.md` 风险表与 P2 工作项，**未自动清理**（改系统信任存储需授权）。

### 验证
- `go build` / `go vet` / `go test ./...` 全部 exit 0（7 个包，netenv 9 个用例）
- `go run ./cmd/launcher status` 在新环境下正确报出系统代理、不再报隧道

---

## [0.2.2] - 2026-11-29

规范变更：**私服链路与 Clash 解耦**。原任务书「非目标流量必须经 Clash 7897」被用户推翻，改为「启动器不受 Clash 影响」。

### 新增
- `internal/netenv` —— 网络环境取证与出网隔离
  - `Direct()`：显式 `Transport.Proxy = nil`。Go 默认的 `ProxyFromEnvironment` 会读 `HTTP_PROXY`，而私服链路恰好会设置它，不显式禁用就会形成「启动器代理自己」的环
  - `Detect()`：探测隧道网卡（Clash Meta / wintun / WireGuard 等，含 198.18.0.0/15 地址兜底）与系统代理状态；`analyze()` 为纯函数，可脱离操作系统单测
  - `IsLoopbackAddr()`：供 P2 在转发路径上断言，宁可报错也不把私服流量发向公网
- `silverwolf-cli status` 新增「网络环境」段，直接报出隧道网卡
- 8 个单测覆盖隧道识别、CGNAT 兜底、Down 网卡忽略、干净环境、系统代理、loopback 判定、`Direct()` 断言

### 定位的根因
11-27「游戏 10~32 条连接进 7897、私服零请求」不是 hook 没生效，而是本机 Clash Verge 开着 `tun.enable=true` + `auto-route` + `strict-route` + `dns-hijack: any:53`，且 `mode: global`：流量在网络层就被 Meta 网卡抢走，改系统代理 / hosts / WinHTTP 全部无效。

### 推论
私服链路唯一确定成立的通道是 loopback 字面量地址。P2 的核心由此变为「改写 `query_gateway` 响应把游戏服务器指向 `127.0.0.1:23301`」，因为 KCP/UDP 无法被 HTTP 代理承载。此推论**待 P2 验证**，未验证前不作为结论。

### 文档
- `ARCHITECTURE.md`：ADR-006（Clash 解耦）、ADR-007（上游代理只作显式选择）；§4.2 目标链路改写；§4.3 重定向方案在 TUN 下的效力重估（B 方案判定为无效）
- `ROADMAP.md`：P2 工作项与验收门槛改写
- `P0-REPORT.md`：§5.1 链路修订、风险 1 补根因

### 验证
- `go build ./...`、`go vet ./...`、`go test ./...` 全部 exit 0（7 个包）
- `go run ./cmd/launcher status` 真机输出正确报出 `Meta` 隧道

---

## [0.2.1] - 2026-11-29

P0 复核。只改文档，未改一行业务代码。

### 新增
- `docs/archive/P0-REPORT.md` — 九项交付的完整复核报告：环境、资产、许可证、复用划分、架构、目录、计划、工时、风险

### 更正（上一版记为未验证或已变化的条目）
- 构建可行性：`go build ./...` / `go test ./...` / `go vet ./...` 全部 exit 0
- **Cyrene 引入方式定论**：`go.mod` 声明 `module cyrene-launcher` 与仓库路径不符，`go get` 必然失败 → **必须 vendored**。ADR-001 相应改写
- **`hsr-launcher/proxy` 是 Cyrene 副本**：7 文件中 6 个 SHA-256 相同，仅 `proxy.go` 差 303 B（多了 `fmt.Printf`）
- **日志缺口具体化**：上游代理缺 `status` / `duration_ms` / `bytes` / `pid` / `process`，不满足任务书六字段要求
- **SRMI 约束**：`d3dx.ini` 为 `[Loader] loader = XXMI Launcher.exe`，与自行注入存在语义冲突
- **`hsr-launcher` 不是 git 仓库**，源码无版本保护
- 许可证全部以 GitHub raw LICENSE 原文重验：XXMI=GPL-3.0、SRMI=GPL-3.0、Cyrene=MIT、M7H=AGPL-3.0
- `ProxyEnable` 由 11-28 记录的 `1` 变为实测 `0`（`ProxyServer` 仍为 7897）→ P2 需做残留检测

### 未做
- 未改动任何上游目录、未启动游戏与服务端、未修改系统代理与证书
- 未开始 P2

---

## [0.2.0] - 2026-11-28

P1：核心启动引擎（CLI）。不启动游戏本体。

### 新增
- `cmd/launcher` — `silverwolf-cli` 入口，含 `status` / `start` / `stop` / `config` / `version`
- `internal/config` — 配置读写（`%AppData%\SilverWolfLauncher\silverwolf.json`）、路径校验、跨盘符自动探测
- `internal/hsr` — 客户端版本读取、服务端发现与版本、TCP/UDP 探测、优雅停止
- `internal/lifecycle` — 会话状态机（idle → preflight → starting → running → cleaning / failed）
- `internal/proc` — 进程查询（tasklist CSV）与存活判断
- 四个包的单元测试
- `docs/archive/P1-ACCEPTANCE.md`

### 修复（开发中遇到的问题）
- 服务端启动即退出：CLI 把 stdout 重定向到服务端 `Config/Logs` 下，与它自身的日志打包逻辑冲突 → 改到 `%LocalAppData%`
- `taskkill` 无法终止控制台程序 → 改用 `CREATE_NEW_PROCESS_GROUP` + `GenerateConsoleCtrlEvent(CTRL_BREAK)`
- 官方模式误判：`launcher.exe` 是引导器，实际窗口进程是 `HYP.exe` → CLI 改为检测 `HYP`

### 实测
- 客户端 4.7.0 / 服务端 4.7.0（声明）→ 兼容
- 私服模式起服后 `query_dispatch` 返回 HTTP 200
- 切到 4.6 服务端时版本闸门正确拒绝，且未启动任何进程

---

## [0.1.0] - 2026-11-28

P0：资产与技术盘点。**只产出文档，不改任何现有源码。**

### 新增
- `docs/PRD.md` — 产品需求与 v1.0 验收标准
- `docs/ARCHITECTURE.md` — 分层架构、5 条 ADR、会话状态机、网络/注入设计
- `docs/DEVELOPMENT.md` — 环境、构建、测试、风险操作清单
- `docs/UPSTREAM.md` — 7 个上游依赖的版本锁定与许可证义务
- `docs/TECHNICAL-INVENTORY.md` — 现有代码能力边界、可复用资产、缺口
- `docs/ROADMAP.md` — P0–P6 计划与工时
- `CHANGELOG.md`

### 盘点结论（摘要）
- 工作区已存在 git 项目（HEAD `59ea765`），当前是围绕 Cyrene 的运维面板；核心入口 `Launcher/Start-Cyrene.cmd` 已随目录删除而失效。
- 真正可复用的核心是 2026-11-27 的自建启动器：已解决 UAC 提权、双 DLL 注入、MITM 代理起停。
- 三大缺口：双模式状态机、网络重定向打通、服务端版本管理。
- 许可证纠错：Cyrene 为 **MIT**（非 GPLv3）；XXMI/SRMI 为 GPL-3.0；March7thHoney 为 AGPL-3.0。结论是 XXMI/SRMI/服务端只作外部程序接入，不链接、不分发。

### 未做
- 未修改 `main.go` / `launcher_windows.go` / `ui/*` 任何一行
- 未处理 5 个未提交文件的既有改动
- 未提交 git commit（等待确认）

---

## 历史（P0 之前）

### 2026-11-19 — `59ea765` Build Silver Wolf local launcher with Cyrene themes
基于 CyreneLauncher v1.2.6 的 Go + Wails 写法建立桌面壳：崩铁/原神两张状态卡、路径设置、AstaPS 日志摘要、主题背景切换。









