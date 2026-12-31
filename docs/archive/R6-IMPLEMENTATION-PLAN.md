# R6 整改矩阵 — Release & Runtime Hardening

任务书：Issue #4
审查基线：`main@885eb214a6`（0.8.0，2026-11-30）
分支：`stabilization/r6-release-hardening`
交付版本：0.8.1

## 基线实测（Phase A，本地跑，不因 CI 绿而跳过）

```
gofmt -l cmd internal .   空
go build ./...            exit 0
go vet ./...              exit 0
go test ./...             exit 0（12 个包，131 PASS / 4 SKIP / 0 FAIL）
```

工作区干净，HEAD == 基线，无未提交改动，无领先基线的提交。

## 缺陷复核方式

Issue 里每条都给了行号。**逐条读代码确认后才写进本表**，没有直接照抄描述。
其中 R6-01 的严重程度高于描述（见下）。

---

## R6-01 发布包校验契约

| 字段 | 内容 |
|---|---|
| 当前状态 | **已修复**（0.8.1，af86936） |
| 根本原因 | `scripts/package.ps1:51-55` 的 `checksums.txt` 列的是 stage 目录里**各文件**的哈希，随后 `Compress-Archive` 把这份清单一起打进 zip。而 `internal/update/apply.go:74` 用 `want[plan.AssetName]` 查的是**整个 zip** 的条目。两边对同一个文件名期望不同内容，因此按 0.8.0 打出来的包在 `Fetch` 里必然走到「checksums.txt 里没有 X 的条目」→ 拒绝。等于自更新在任何情况下都不可用，不只是「未验证」。 |
| 涉及文件 | `scripts/package.ps1`、`internal/update/apply.go`、`internal/update/release.go`、`.github/workflows/ci.yml` |
| 实施方案 | 1) 打包后对 zip 本身算 SHA-256，写 `dist/checksums.txt`（外置，位于 zip 之外）；2) zip 内部的清单改名 `MANIFEST.txt`，用途写明「包内文件清单」，不再与发布校验混淆；3) `PlanFrom` 只认外置清单，按 zip 文件名查条目；4) CI 同时上传 zip 与外置清单，缺少任一即失败；5) 打包任一步失败返回非零。 |
| 测试方案 | 用**实际打包产物**驱动本地 HTTP 集成测试（不是手搓 zip）：正常通过、清单缺失、文件名不符、摘要不符、zip 被改字节、重复打包、旧版本产物混入。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-02 更新/回滚与活动会话互斥

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复 |
| 根本原因 | `internal/app/update.go` 的 `ApplyUpdate` / `RollbackUpdate` 直接找暂存目录、直接拉起替换进程，**完全不看会话状态**。界面按钮没禁用，后端也没拦。活动会话进行中替换 exe，会在游戏/服务端还持有文件时进入替换流程。 |
| 涉及文件 | `internal/app/update.go`、`internal/session/lock.go`、`frontend/src/pages/Components.svelte`、`selfupdate_main.go` |
| 实施方案 | 1) 新增更新事务锁（跨进程，复用 `session.lock` 的 CreateFile 共享模式 0 手法）；2) `ApplyUpdate`/`RollbackUpdate` 先查 `session.Active()`，有活动会话直接拒绝；3) 状态未知（读不到状态文件）同样拒绝——fail-closed；4) 后端独立执行，不只靠按钮；5) 下载与替换分离，下载不占会话锁。 |
| 测试方案 | 模拟活跃会话 → 应用/回滚被拒；状态未知 → 被拒；无会话 → 放行；并发两个应用请求 → 只有一个拿到锁。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-03 替换与回滚的事务安全

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复 |
| 根本原因 | `selfupdate_windows.go:35` `_, _ = windows.WaitForSingleObject(...)` 丢弃结果——超时后仍继续替换，而文件可能仍被占用。`:47` `_ = os.Remove(old)` 在不知道新文件能否就位前就删掉最后一个可用备份。`copyFile` 失败时虽尝试还原，但 `Rollback` 里 `_ = os.Rename(...)` 也忽略错误。缺少提交记录与启动健康确认。 |
| 涉及文件 | `internal/platform/win/selfupdate_windows.go`、`selfupdate_main.go`、`internal/app/update.go` |
| 实施方案 | 1) 显式检查等待结果，超时即失败中止；2) 备份改为「改名到带时间戳的备份槽」，不提前删除；3) 引入事务记录文件（状态机 Idle→Downloaded→Verified→Prepared→Applying→PendingHealthCheck→Committed，失败进 Failed/RecoveryRequired/Recovered）；4) 启动时读事务记录，识别中断更新并提示恢复；5) 健康确认：新进程启动后写 committed，未确认则下次启动自动恢复旧版。 |
| 测试方案 | 无害测试程序：更新成功、复制失败、等待超时、中断恢复（模拟记录为 Applying 时启动）、回滚成功、回滚失败不破坏现有文件。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-04 更新产物真实性与应用前复验

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复 |
| 根本原因 | 文档把 SHA-256 当成足够的安全依据（`docs/DEVELOPMENT.md`、CHANGELOG 措辞）。SHA-256 只证明**与某个摘要一致**，摘要本身来自同一个不可信通道时，无法证明发布者身份。`ApplyUpdate` 也不复验暂存产物，只看文件在不在。 |
| 涉及文件 | `internal/update/`（新增签名验证）、`internal/app/update.go`、文档 |
| 实施方案 | 1) 新增签名清单 `manifest.json` + 分离签名 `manifest.sig`（Ed25519，标准库 `crypto/ed25519`）；2) 清单绑定 schema/product/version/platform/arch/asset 名/大小/sha256；3) 信任根为**编译期固定的公钥**，不随下载内容变化；4) 生产公钥未配置时，应用更新**保持禁用**（不是跳过校验）；5) 测试密钥与生产信任分离，测试用独立夹具；6) 应用前重新校验暂存文件与清单；7) 拒绝降级；8) 限制更新源为 HTTPS 白名单主机。 |
| 测试方案 | 签名有效/无效/密钥不对/清单字段不符/降级/非 HTTPS 源/未配置生产公钥，逐条断言拒绝或放行。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-05 下载与暂存管理

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复 |
| 根本原因 | `update.go:67` `Client{Timeout: 10s}` 覆盖整个请求，包括 5 分钟上下文的下载 → 大包必然超时失败。下载无进度、无取消入口、无隔离暂存；`Fetch` 每次用同一个 `download.zip` 名字。PE 校验只查 `MZ` 两个字节。 |
| 涉及文件 | `internal/update/update.go`、`internal/update/apply.go` |
| 实施方案 | 1) 拆分两个 client：API 查询 10s，下载不设总超时但设空闲/连接超时，由 ctx 控制；2) 每次下载用独立暂存目录（含随机后缀），失败清理；3) 未完成文件不得标记可用；4) 进度回调；5) 大小上限（下载/解压分别）；6) PE 校验增强：校验 PE 头、Machine 字段（AMD64）、可选版本资源。 |
| 测试方案 | 超时/取消/损坏中断/超限/错误架构/仅 MZ 头假 exe。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-06 版本管理与缓存一致性

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复 |
| 根本原因 | `update.go:142` `e.Name() > version` 字符串比较 → `"0.9.0" > "0.10.0"` 成立，会选错版本。`ApplyUpdate` 靠扫描目录猜目标，不绑定已验证记录。缓存里的 `Available` 直接沿用，不按当前版本重算。404 与「不可访问」的区分虽已做，但 tag 与 Release 的区别未在状态里体现。 |
| 涉及文件 | `internal/app/update.go`、`internal/update/` |
| 实施方案 | 1) 复用已有的 `update.Compare` 严格比较，替换字符串排序；2) 下载记录写入 `staged.json`（版本、文件名、sha256、签名状态），应用只认记录不扫目录；3) `Cached()` 返回前按当前版本重算 `Available`；4) 状态区分：unknown / no-release / update-available / downloaded / verified / applicable / blocked。 |
| 测试方案 | 0.9.0 vs 0.10.0；无效版本；降级拒绝；记录缺失时不可应用。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-07 会话状态一致性

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复 |
| 根本原因 | `lock.go:128` 固定 `path + ".tmp"`：两个进程同时写会互相踩。`:133-134` 先 `os.Remove(path)` 再 `os.Rename` → 中间存在无状态文件窗口，此时读到的「不存在」会被解释成空闲。`app/launcher.go` 占位状态与子进程写的真实状态可能互相覆盖。 |
| 涉及文件 | `internal/session/lock.go`、`running_server.go`、`internal/app/launcher.go` |
| 实施方案 | 1) 临时文件名带会话 ID + 随机后缀；2) 用 `MoveFileEx(REPLACE_EXISTING)` 或 rename 直接覆盖，不先删；3) 状态带唯一 session id，写入者只覆盖自己的记录；4) 读取失败（非 not-exist）→ `unknown`，不当作空闲；5) 陈旧清理前先确认 PID 确实不存在且不是自己刚写的。 |
| 测试方案 | 并发写 20 次不丢记录；读取非 not-exist 错误 → unknown；陈旧状态不误删活跃记录。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-08 进程与配置防护

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复（`2d24091` + `c509ffd`） |
| 根本原因 | `private.go` 里子进程退出码未用于诊断；`config` 读取失败时部分路径继续用零值；切换配置失败仍可能报告成功。 |
| 涉及文件 | `internal/session/private.go`、`running_server.go`、`internal/app/launcher.go`、`internal/config/` |
| 实施方案 | 1) 子进程退出码/退出时机写入会话日志并在失败时作为诊断依据；2) 同名进程多于一个或路径读不到 → 拒绝复用；3) 配置读取失败不得进入保存路径；4) `ServerUse` 失败不吞；5) 活动会话期间拒绝危险配置变更。 |
| 测试方案 | 模拟双同名进程；配置路径不可读；切换失败路径。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-09 网络约束一致性

| 字段 | 内容 |
|---|---|
| 当前状态 | 部分修复（已做 loopback 校验，但与 runtime 支持的地址集合是否一致未验证） |
| 根本原因 | `hsr/runtime.go` 的校验接受范围需与 `ports.go` 实际监听行为对齐；不支持的地址形态应明确拒绝而不是运行到一半。 |
| 涉及文件 | `internal/hsr/runtime.go`、`internal/hsr/ports.go` |
| 实施方案 | 统一「支持的地址集合」为单一判定函数，`Validate` 与 `ValidateLoopback` 共用；拒绝路径补测试。 |
| 测试方案 | 0.0.0.0、LAN IP、空串、域名、IPv6 非 loopback 全部拒绝。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-10 CA 与私钥防护

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复（含一处安全误判：NULL DACL 曾被判为安全） |
| 根本原因 | `acl_windows.go:42-44` 把「DACL 为 NULL」当作安全。**Windows 语义相反**：NULL DACL 表示「无访问控制」，任何人都有完全访问权；只有空 DACL（0 个 ACE）才是默认拒绝。当前代码把最危险的情形判成 `private: true`。另：`cert.go` 的 `_ = os.MkdirAll` / `_ = os.WriteFile` 吞掉写盘与权限错误。 |
| 涉及文件 | `acl_windows.go`、`ca_status.go`、`cert.go` |
| 实施方案 | 1) NULL DACL 判为 `unsafe`；2) 保守判定：只有「DACL 存在且所有 ACE 的受托者都是具体账户」才算 private；无法判断一律 `unknown` 而非 private；3) 文件不存在与其他读取错误分开；4) 证书生成路径的 MkdirAll/WriteFile 错误全部传播；5) 不覆盖既有文件（已做，补测）。 |
| 测试方案 | 临时目录 + 测试证书：NULL DACL 判 unsafe；坏 ACE 判 unknown；只读目录写入失败被传播；既有证书不被覆盖。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-11 测试与 CI

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复（`bc2a318` + `c509ffd`，含 DOM 渲染测试） |
| 实施方案 | 后端补 R6-01..10 的回归；前端引入组件交互测试（需要 jsdom + runtime mock）；CI 增加外置校验清单验证与隔离集成测试。 |
| 测试方案 | 见各条；前端至少覆盖：未下载不可应用、校验失败不可应用、活动会话禁用、错误展示、防重复提交。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-12 文档统一

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复 |
| 实施方案 | 同步 README/CHANGELOG/COMPLIANCE/DEVELOPMENT/P6-ACCEPTANCE/组件页文案；修正 SHA-256 的能力表述；区分静态审查/模拟测试/真机证据；#3 更新进度但不关闭。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

## R6-13 分发与合规

| 字段 | 内容 |
|---|---|
| 当前状态 | 已修复 |
| 实施方案 | `THIRD_PARTY_NOTICES.md` 区分构建/运行/分发依赖；记录发布清单、签名密钥管理要求、人工恢复步骤；确认不打包第三方程序与游戏素材。 |
| 验收证据 | 见 docs/archive/R6-ACCEPTANCE.md |

---

## 执行顺序

按依赖关系：

1. R6-01（契约）——其它都依赖「产物能被验证」
2. R6-05、R6-06（下载与版本）——R6-04 的签名验证要建在正确的下载记录上
3. R6-04（签名边界）
4. R6-02、R6-03（互斥与事务）
5. R6-07、R6-08（状态与进程）
6. R6-09、R6-10（网络与证书）
7. R6-11（测试补齐，随各条一起写）
8. R6-12、R6-13（文档与合规）

## 阻塞预判

| 事项 | 状态 |
|---|---|
| 生产签名密钥 | **不生成**。未配置生产公钥时应用更新保持禁用，符合 issue 要求。 |
| 真实渠道下载 | 仓库私有，仍在 #3 跟踪。本任务的集成测试用本地 HTTP + 实际打包产物。 |
| 仓库公开 / 正式 Release | 不做。 |



