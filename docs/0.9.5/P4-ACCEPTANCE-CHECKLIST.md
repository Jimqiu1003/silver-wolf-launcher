# P4 验收清单（lead 用）

阶段：管理体验（Profile / MOD / 组件 / 包 / 服务端通道）
基线：`57c134a`
产出方：`profiles-dev`、`mods-dev`、`components-dev`（前端 + 后端）、`u4-channel-dev`（后端）
验收方：lead

---

## 0. 并行分工与写入范围

四组同时开工，**写入范围互不重叠**。共享契约层由 lead 独占，子代理只读。

| 组 | 负责 | 独占写入 |
|---|---|---|
| lead | 共享契约 + 路由装配 + 验收 | `frontend/src/lib/api.ts`、`lib/view.ts`、`lib/profiles.ts`、`App.svelte`、`lib/nav.ts` |
| profiles-dev | Profile 页 | `pages/Profiles.svelte`、`pages/Profiles.test.ts` |
| mods-dev | MOD 页 | `lib/mods.ts`、`pages/Mods.svelte`、`pages/Mods.test.ts` |
| components-dev | 组件 / 包（跨栈） | `internal/uiview/components.go`、`internal/app/components.go`、`internal/app/component_check.go`、`internal/app/views.go`、`pages/Components.svelte`、`pages/Packages.svelte` + 各自测试 |
| u4-channel-dev | 服务端通道（纯后端） | `internal/hsr/channels.go`、`internal/uiview/server.go`、`internal/app/server_channels.go` + 各自测试 |

**为什么先做契约层**：`api.ts` 是四组共同的依赖面。任何一组自行增删绑定都会与其余三组冲突，且绑定名一旦分叉就要靠人工记忆对齐。lead 先一次性写完，四组只消费。

---

## 1. 四态纪律（任一违反即退回）

这一节的优先级高于本节之后的所有项目。P2 的"读不到游戏"、P3 的"Wire 格式"都栽在同一个点上。

| # | 检查 | 方法 |
|---|---|---|
| **S1** | 页面必须按 `Field.state` 分支，不得直读 `.value` | 代码审每个页面 |
| **S2** | `unavailable` / `error` **不得渲染成空列表** | 测试断言 + 代码审 |
| **S3** | 零值结构体折成 `null`，不是名字为空的条目 | 审 `parseProfiles` 的 `id === ''` 分支 |
| **S4** | "无法判定"是独立状态，不得塞进"否" | 审 U4 的 `Match` 与客户端通道归属 |
| **S5** | 加载中与加载失败在界面上可区分 | 目测 |

**为什么单列**：本项目已三次栽在"把读不到当成没有"。这不是风格问题，是把用户的行动方向引错。

---

## 2. 后端验收

| # | 检查 | 期望 |
|---|---|---|
| B1 | `Components()` **不联网** | 代码审无 HTTP client；挂载耗时可忽略 |
| B2 | `CheckComponents()` 保留原签名 | 它是"刷新动作"，不是首屏数据源 |
| B3 | `Components()` 复用 `resolveComponents` | 不另写一套组件发现逻辑 |
| B4 | 新 uiview 结构体全部带 camelCase json tag | `json_contract_test.go` 的 PascalCase 扫描通过 |
| B5 | Packages 的 `Skipped` 不再无条件写死 | 有真实来源则接上；没有则注释写明并如实报告 |
| B6 | `ParseChannels` 覆盖 区服 × 通道 × 平台 | 夹具含 CN/OS × BETA/PROD × Win/Android/iOS |
| B7 | 未知平台键**跳过而非报错** | 上游加平台不应让整个解析失败 |
| B8 | `DeclaredVersionStrict` / `parseProdVersion` **行为不变** | 启动闸门依赖它，只能新增、不能改语义 |
| B9 | 纯版本号（如 `4.7.0`）判不出通道时返回"无法判定" | **不得默认 PROD** |
| B10 | 配置缺失 / 目录不存在 / 正常 三条路径都有测试 | 各自对应可行动的 message |

---

## 3. 前端验收

| # | 检查 | 期望 |
|---|---|---|
| F1 | Profile 删除**两步确认** | 首次点击不得调用 `deleteProfile`（有测试） |
| F2 | MOD `canToggle === false` 时开关禁用**且显示 reason** | 点不动又不说原因 = 缺陷 |
| F3 | MOD 切换失败**回滚开关状态** | 不乐观更新后留在错误状态 |
| F4 | MOD 冲突非空时显眼告警 | 本项目明确要求"不要让用户自己发现" |
| F5 | MOD 汇总数字（总数/启用/禁用）正确 | 有测试 |
| F6 | 组件按 `kind` 分组 | 分组标题 + 条目数 |
| F7 | `latestVersion` 为空显示"未检查" | 不是"未知错误" |
| F8 | 点"检查更新"才调 `checkComponents`，挂载时**不调** | 这条防首屏卡 25 秒（有测试） |
| F9 | `verdict === 'skipped'` 显示"主动跳过" | 不是需要处理的错误 |
| F10 | `prompt === true` 有视觉强调 | 它是建议更新 |
| F11 | 零新增颜色字面量 | grep 断言：`.svelte` 内无 `#hex` / `rgb(` |
| F12 | 状态用**文字**表达，不只靠颜色 | 无障碍 |

---

## 4. 集成验收（lead 自己做）

| # | 检查 | 期望 |
|---|---|---|
| I1 | 四个新页面接入 `App.svelte` 路由 | 路由 id 与 `nav.ts` 一致 |
| I2 | 导航条目与 `PAGE-CAPABILITY-MATRIX` 一致 | Profile/MOD 走游戏能力轴；组件/包走应用级轴 |
| I3 | 全量测试 | 前端 221+ 项、后端 487+ 项不回归 |
| I4 | `npm run build` 通过 | 真实输出 |
| I5 | `go build ./... && go vet ./...` 干净 | 真实输出 |
| I6 | 仓库零图片文件 | `git status` 过滤图片扩展名 |
| I7 | 无新增依赖 | `package.json` / `go.mod` 无变化 |

---

## 5. 已知不做（P4 之外的边界）

| 项 | 归属 |
|---|---|
| Downloads / Activity / Logs / Settings 页 | P5 |
| Server **页面**（后端通道完成后才做） | P4 收尾或 P5 |
| 全局搜索 | P6 |
| WebView 实机截图 | P7（P3 遗留条件） |

---

## 6. 验收记录

（验收时填写：每项 结论 + 证据）
