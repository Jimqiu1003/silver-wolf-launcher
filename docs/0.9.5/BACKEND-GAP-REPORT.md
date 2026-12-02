# 后端差距报告（B-1 审计）

审计时间：2026-12-01　基线：`874416e` + 工作区未提交的下载队列
方法：读代码与 schema，**不**假设"有表就等于有能力"。

---

## 1. Downloads

### 现状

| 层 | 内容 | 状态 |
|---|---|---|
| 表 | `downloads`（0001）+ 迁移 0002 增加 `etag` / `last_modified` / `verify_state` | ✅ |
| Go 服务 | `internal/downloads/`：`queue` 23.2 KB、`fetch.go` 16.3 KB | ✅ 主体完成 |
| 仓储 | `store/repo_downloads.go` 8 个方法（Insert/Get/List/ListResumable/UpdateProgress/SetState/SetRemote/SetVerify） | ✅ |
| API | `Launcher.Downloads / EnqueueDownload / PauseDownload / ResumeDownload / CancelDownload / RetryDownload` | ✅ |
| 视图 | `internal/uiview/downloads.go` | ✅ |
| 前端绑定 | `lib/api.ts` | ❌ **无** |
| 测试 | `queue_test.go` 14.8 KB、`recover_test.go` 17 KB | ✅ |

### 关键设计（已落地，值得记录）

- **续传靠 If-Range + ETag/Last-Modified**，不是裸 `Range`。理由写在迁移 0002 的注释里：
  只发 Range 时服务端换了包会把两个版本拼成一个文件，最后只能靠 SHA256 拒绝——
  那时用户已白等一整次。
- **校验是四态**（未校验/校验中/通过/不符），独立字段 `verify_state`，
  不靠 `last_error` 措辞反推。"校验不符"与"网络失败"下一步动作不同。

### 缺什么

1. 前端绑定（6 个方法）—— **纯接线**
2. `Activity()` 的视图契约（见 §3）

### 判定

**后端基本完整，属于"接线即可"级别。** 但下载队列尚未经我审阅提交（子代理仍在运行）。

---

## 2. Profiles

| 层 | 内容 | 状态 |
|---|---|---|
| 表 | `profiles`（game_id NOT NULL、唯一激活索引） | ✅ |
| 仓储 | CreateProfile/ListProfiles/ActivateProfile/DeleteProfile/ActiveProfile | ✅ |
| API | `Profiles / CreateProfile / ActivateProfile / DeleteProfile` | ✅ |
| 视图 | `internal/uiview/profiles.go` | ✅ |
| 前端绑定 | ❌ 无 |
| 测试 | app 层 10 项 + uiview 4 项 | ✅ |

**缺什么**：前端绑定（4 个方法）。**判定：接线即可。**

---

## 3. Activity

| 层 | 内容 | 状态 |
|---|---|---|
| 表 | `operations`（0001，一直空转） | ✅ |
| 仓储 | `RecordOperation` / `ListOperations` | ✅ |
| 写入点 | `internal/downloads/downloads.go:299` 一处 | ⚠️ 仅下载 |
| API | `Launcher.Activity` | ✅ |
| 视图 | ✅ `uiview/downloads.go` 里的 `ActivityView` / `BuildActivity`（四态） | ✅ |
| 前端绑定 | ❌ 无 |

### 真实缺口

**审计修正**：本节初稿写"`uiview/activity.go` 缺失"，那是基于下载队列落地**前**的快照。
实际 `ActivityView` 已随 `uiview/downloads.go` 一起实现，走的是 `Field[T]` 四态，
`Activity()` 签名就是 `() uiview.ActivityView`。

剩下的真实缺口是**写入点覆盖不足**：全仓库只有 1 处业务写入
（`internal/downloads/downloads.go:299`，下载任务的状态变化）。
以下都应当记录但尚未记录：

- 启动 / 停止会话
- 组件更新
- Profile 创建 / 切换 / 删除
- MOD 启停
- 更新应用 / 回退

没有这些，Activity 页只会显示下载历史，而不是"活动"。

---

## 4. Global Search

| 层 | 内容 | 状态 |
|---|---|---|
| 表 | 无 | ❌ |
| 服务 | 无 | ❌ |
| API | 无 | ❌ |
| 视图 | 无 | ❌ |
| 测试 | 无 | ❌ |

全仓库 `grep -i search` 无任何实现（注释除外）。

### 是否需要 FTS5

**不需要。** 证据：
- 实体规模：游戏个位数、MOD 数十、组件十余个
- 这些实体**多数还没有表**（MOD、素材无表），FTS5 无索引对象
- 可在已加载的视图数据上做内存子串匹配，复杂度对当前规模足够

与任务书 §6「Evaluate SQLite FTS5 only after auditing the current storage implementation」
的结论一致：审计后不需要。

---

## 5. 汇总

| 功能 | 后端 | 前端绑定 | 视图契约 | 判定 |
|---|---|---|---|---|
| Downloads | ✅ | ❌ | ✅ | **接线即可** |
| Profiles | ✅ | ❌ | ✅ | **接线即可** |
| Activity | ⚠️ | ❌ | ❌ | **需补契约 + 扩展写入点** |
| Global Search | ❌ | ❌ | ❌ | **需完整实现（但不需 FTS5）** |

### 一句话结论

B-1 的四个页面里，**Downloads 与 Profiles 是纯接线**（后端已就绪）；
Activity 缺视图契约与写入覆盖；只有 Global Search 是真的从零开始。

**这修正了 P0 的判断**：P0 说"四页都没有后端"，那是基于当时的快照。
现在 Downloads 队列已由子代理补齐，Profile 也已接线。
剩下的是接前端 + 补 Activity 契约 + 写搜索。

