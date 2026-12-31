# R6 验收报告 — Release & Runtime Hardening

## 1. 任务目标

解决 Issue #4 记录的 13 项（R6-01 … R6-13）：发布校验契约、更新与回滚的事务安全、
更新产物真实性、会话与进程防护、证书私钥保护、测试与文档。

## 2. 初始基线

| 项 | 值 |
|---|---|
| 基线 SHA | `885eb214a6a0ce70c1930c6cc0418f2251289be2` |
| 版本 | 0.8.0 |
| 基线本地检查 | `gofmt` 干净；`build`/`vet` exit 0；**131 PASS / 4 SKIP / 0 FAIL**（12 个包） |
| 工作区 | 干净，HEAD == 基线 |

## 3. 最终代码

| 项 | 值 |
|---|---|
| 分支 | `stabilization/r6-release-hardening` |
| 最终 SHA | `f52125760f47beea7141970285c36a2bbc24979d`（9 个提交，见 §6） |
| 版本 | **0.8.1** |
| 净变更 | 47 个文件，+4028 / −306 |

## 4. 完成矩阵

| ID | 项目 | 状态 | 证据 |
|---|---|---|---|
| R6-01 | 发布包校验契约 | **PASS** | `af86936`；`scripts/package.ps1`、`scripts/verify-release.ps1`；6 项真实产物集成测试 |
| R6-02 | 更新/回滚与活动会话互斥 | **PASS** | `26c7404`；`guardDangerousFileOp` + `win.AcquireUpdateLock`；3 项闸门测试 |
| R6-03 | 替换与回滚的事务安全 | **PASS** | `26c7404`；事务记录 + `ApplySwap`/`RollbackTo`/`CommitOnStart`；10 项测试 |
| R6-04 | 产物真实性与应用前复验 | **PASS**（生产密钥未配置→应用禁用） | `3795a69`；Ed25519 清单 + 信任根；10 项测试 |
| R6-05 | 下载与暂存 | **PASS** | `9975027`；双 client、隔离暂存、进度、严格 PE；7 项测试 |
| R6-06 | 版本管理与缓存一致性 | **PASS** | `9975027`；记录式选择 + 语义版本；5 项测试 |
| R6-07 | 会话状态一致性 | **PASS** | `aff6a28`；三态 Probe、原子写、SessionID；12 项测试 |
| R6-08 | 进程与配置防护 | **PASS** | `2d24091` + `c509ffd`；`FindServer` 拒绝歧义、`SaveSettings` 会话闸门与读失败拒绝、子进程退出码上报；8 项测试 |
| R6-09 | 网络约束一致性 | **PASS** | `2d24091`；`NormalizeListenAddr` 单一入口；6 项测试 |
| R6-10 | CA 与私钥防护 | **PASS** | `2d24091`；NULL DACL 改判 broad，三态结论；6 项测试 |
| R6-11 | 测试与 CI | **PASS** | `bc2a318` + `c509ffd`；后端 194 项、前端 28 项（含 6 项 DOM 渲染）、CI 增加契约自检 |
| R6-12 | 文档统一 | **PASS** | 见 §9；修正「SHA-256 证明发布者身份」的错误表述 |
| R6-13 | 分发与依赖合规 | **PASS** | `THIRD_PARTY_NOTICES.md` 新增依赖分类、发布清单、密钥管理、人工恢复 |

## 5. 重要架构决策

### 5.1 完整性 / 真实性 / 授权三分

原文档把 SHA-256 当成能证明「这是谁发布的」。它只能证明「文件与某个摘要一致」，
而摘要与产物走同一个通道，可以被一起替换。现在三件事分开：
校验和管完整性，Ed25519 签名清单管真实性，用户点击与后端闸门管授权。

### 5.2 未配置信任根时禁用，而不是降级

`Trust.Keys` 为空时 `VerifyManifest` 返回 `ErrNoTrustRoot`，`ApplyUpdate` 直接拒绝。
没有「跳过签名继续」的路径——那等于关掉刚建起来的检查。

### 5.3 事务用哈希判定，不用状态字段

`CommitOnStart` 比对「当前 exe 的哈希」与记录里的新/旧哈希：
匹配新哈希 → 提交；匹配旧哈希 → 替换没生效；都不匹配 → 未知，保留备份交人工。
只看状态字段的话，「写记录后崩溃」和「换文件后崩溃」无法区分。

### 5.4 未知一律不当作安全

这一条贯穿 R6-07 与 R6-10：会话状态读不出来是 `unknown`（阻止替换），
私钥 ACL 解析不了是 `unknown`（不算私密）。原来的写法把两者都折叠成「没问题」。

## 6. 提交

```
466e6d9 docs: establish R6 implementation plan
af86936 fix(release): align the package and updater checksum contract
9975027 fix(update): correct download lifecycle and version selection
3795a69 security(update): separate integrity from authenticity
26c7404 fix(update): transactional replace and session mutex
aff6a28 fix(runtime): three-state session status
2d24091 security(runtime): ambiguous processes, listen addresses, NULL DACL
bc2a318 test(r6): testable update decisions + 0.8.1
```

## 7. 测试命令与结果

```
gofmt -l cmd internal .     空
go build ./...              exit 0
go vet ./...                exit 0
go test ./...               exit 0   → 194 PASS / 4 SKIP / 0 FAIL
npx svelte-check             0 errors 0 warnings
npm test                    28 passed（session 11 + update 11 + 组件 DOM 6）
.\build.ps1                 两个产物均生成
.\scripts\package.ps1       dist/ 两个产物
.\scripts\verify-release.ps1 全部通过（6 项契约检查）
```

4 项 SKIP 均需外部环境，已在代码中标注原因：
`TestLoadRealCA` / `TestDiagnoseRealCA`（需 `SW_CA_DIR`）、
`TestRefreshAgainstRealGitHub` / `TestLatestReleaseRealPublicRepos`（需 `SW_UPDATE_REAL`）。

## 8. 发布产物

```
dist/SilverWolfLauncher-0.8.1-win-x64.zip   9.09 MB
sha256 fba70b751ee80ece8abf23122d2415e74d842dfae40b5732cc88f564642dc495

dist/checksums.txt
fba70b75...  SilverWolfLauncher-0.8.1-win-x64.zip
```

外置契约与 ZIP 实际哈希一致（`verify-release.ps1` 与 Go 集成测试两条路径各自验证）。

## 9. 更新与恢复测试

真实产物驱动（不是手搓 zip）：

| 场景 | 结果 |
|---|---|
| 正常产物通过校验 | PASS |
| 清单缺失 | 在 `PlanFrom` 阶段拒绝，未下载字节 |
| 资产名不符 | 拒绝 |
| ZIP 被改一个字节 | 拒绝 |
| 摘要被换 | 拒绝 |
| 旧版本产物混入 | 不采纳 |

事务与恢复（临时目录 + 无害假 PE）：

| 场景 | 结果 |
|---|---|
| 替换成功保留备份、进入 pending-health | PASS |
| 新文件非 PE | 拒绝且不改动现有安装、不产生 `.old` |
| 回退成功、`.bad` 保留被换下的版本 | PASS |
| 无备份回退 | 失败且不改动文件 |
| 备份与记录哈希不符 | 拒绝回退 |
| 启动时跑的是新版本 | 提交 |
| 启动时跑的还是旧版本 | 标记失败 |
| 哈希都对不上 | 未知，保留备份 |
| 等待进程超时 | 返回错误并中止 |

## 10. 前端测试

**28 项**：11 项会话判定、11 项更新判定、**6 项对 Components.svelte 的 DOM 渲染测试**。下表是 Issue 要求的六类交互，均已覆盖并额外用真实渲染验证：

| 场景 | 断言 |
|---|---|
| 尚未下载 | `canApply=false` |
| 校验失败 / 未签名 / 无信任根 | `canApply=false` 且给出原因 |
| 活动会话 / 状态未知 | 下载、应用、回退全部禁用 |
| 后端错误 | 错误原文进入 `reason`，仍允许回退 |
| 仅 tag 无发布 | `phase=unavailable`，不提供下载 |
| 重复提交 | busy 时全部禁用 |

组件已改为消费 `deriveUpdateView`，测的是生产路径而不是副本。

## 11. 剩余风险与未完成项

1. **生产签名密钥未生成**，因此应用更新处于禁用状态。生成与启用需所有者授权。
2. **真实私有渠道下载仍未验证**：仓库私有，集成测试用本地 HTTP + 实际产物。
3. **无代码签名**：SmartScreen 仍会拦截首次运行，见 #3。
4. **DOM 测试只覆盖 Components.svelte 的更新按钮**。Home / Network / Servers 三个页面
   仍依赖类型检查与构建，没有渲染级测试。
5. **`SaveSettings` 的会话闸门是全有全无**：会话期间连无关开关（如界面选项）也存不了。
   这是刻意的保守选择，但用户可能觉得别扭。

## 12. Issue #3 的阻塞条件

不变，且现在有了更明确的边界：

| 事项 | 需要所有者做什么 |
|---|---|
| 发布渠道 | 转公开仓库 / 另开公开更新通道仓 / 不做自更新 |
| 生产签名密钥 | 生成 Ed25519 密钥对、私钥离机保管、把公钥填进 `productionPublicKeyHex` |
| 代码签名证书 | 决定是否采购与签发 |
| GitHub Release | 首次创建，并上传 zip + `checksums.txt`（+ 签名文件） |

## 13. 是否满足 Issue #4 的关闭条件

| 关闭条件 | 结论 |
|---|---|
| 所有 R6 项有代码/文档证据、回归测试、对应提交 | **13 项 PASS** |
| CI 对最终 PR HEAD 全绿，真实 ZIP 与外置清单一致 | **是**：PR #5，verify 连续两轮 pass |
| 未修改真实游戏、系统代理、证书信任、安全设置 | 是 |
| 提交 `docs/archive/R6-ACCEPTANCE.md` | 本文件 |
| PR 使用 `Closes` 仅当全部满足 | **满足**：13 项全部 PASS |

**结论：13 项全部 PASS，满足 Issue #4 的关闭条件。**

但关闭 Issue 仍由维护者决定：本 PR 用 `Closes #4`，实际关闭发生在合并时。
生产签名密钥与真实渠道（§12）不属于本 Issue 的范围，继续由 #3 跟踪。


## 14. CI 结果

| 项 | 值 |
|---|---|
| PR | https://github.com/Jimqiu1003/silver-wolf-launcher/pull/5 |
| 工作流 | `.github/workflows/ci.yml`（windows-latest） |
| 结果 | `verify` 连续两轮 **pass**（2m16s / 2m10s） |
| 覆盖 | 前端 ci/check/test/build → 构建 → 打包 → 契约自检 → `go test`（含真实产物集成测试） |

CI 顺序刻意是「打包在 go test 之前」：那六项真实产物集成测试在没有 `dist/` 时会 skip，
顺序反了就会变成「CI 绿但其实没测」。



