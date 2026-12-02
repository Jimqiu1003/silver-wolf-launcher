# 为 UI/UX 分支合并做准备

记录时间：2026-12-02
分支：`feature/unified-platform-0.9.0`
当前 HEAD：`56db02b`

---

## 1. 为什么拆成两笔

原来 51 个后端文件 + 22 个前端文件混在同一个脏工作区里。任何 UI/UX 分支要基于它开发，都得先面对一片无法分辨的改动。

现在拆成两笔，边界是「有没有碰 frontend/」：

| 提交 | 内容 | 是否碰前端 |
|---|---|---|
| `4f84f26` | 私服回落官服的两处回归修复 + 停止链路 + 诊断 | **否**（`git show --stat` 里没有一个 frontend 文件） |
| `56db02b` | P4 三个页面 + Dashboard 按 Design System v1.0 重建 | 是（22 文件） |

所以 **`4f84f26` 可以单独取用**，UI/UX 分支完全不需要知道它的存在。

---

## 2. UI/UX 分支的三种接入方式

### 方式 A：rebase 到 `4f84f26`（推荐）

```bash
git fetch
git checkout <ui-branch>
git rebase 4f84f26
```

**不产生任何冲突**——`4f84f26` 没动 `frontend/` 一个字节，UI 分支的 Dashboard 重写不会被它碰到。

代价：放弃 `56db02b` 里的前端改动（P4 页面、Dashboard 精修）。适合「UI 分支自己已经重写了 Dashboard」的情况。

### 方式 B：rebase 到 `56db02b`

```bash
git rebase 56db02b
```

**会在 Dashboard 上冲突**（`56db02b` 把 `Dashboard.svelte` 几乎重写了一遍）。

适合「UI 分支只改样式/令牌、不改结构」的情况。冲突解决原则：**保留 UI 分支的结构意图，把 `56db02b` 里的状态分支逻辑补回去**——特别是 `Field<T>` 的 `state` 判断，那不是样式，是正确性。

### 方式 C：只取后端，前端完全自建

```bash
git cherry-pick 4f84f26
```

然后在干净的 57c134a 前端基础上做自己的 UI/UX。适合「前端要从头设计」的情况。

---

## 3. 冲突高发区（按风险排序）

| 文件 | 风险 | 原因 |
|---|---|---|
| `frontend/src/pages/Dashboard.svelte` | **高** | `56db02b` 里 630 行改动，几乎重写 |
| `frontend/src/lib/view.ts` | 中 | 类型契约，两边都会加字段 |
| `frontend/src/App.svelte` | 中 | 路由与侧栏入口表 |
| `frontend/src/lib/api.ts` | 低 | 只是绑定声明，冲突好解 |
| `internal/uiview/*.go` | 低 | 后端契约，UI 分支一般不动 Go |

---

## 4. 不能随手改的东西（契约与守卫）

这些是「改了会静默出错、而测试可能照样绿」的地方：

1. **`internal/uiview` 的 json tag 必须保持 camelCase**
   由 `json_contract_test.go` 扫描 PascalCase 键锁定。曾经因为前端按 PascalCase 读、后端发 camelCase，活动列表整片渲染成 `undefined`，而**测试夹具犯的是一模一样的错**，所以测试没拦住。现在夹具用真实线格式，逐字段断言。

2. **前端读 `Field<T>` 必须先判 `state`**
   只允许 `ok` 时读 `value`；`unknown` / `unavailable` / `error` 要分别呈现。项目已经犯过一次「把读不到当成没有」。

3. **停止服务端不许 `TerminateProcess` 收场**
   三级降级：`CTRL_BREAK`（先 `AttachConsole`，且进程组 id 必须传 pid —— 传 0 会把启动器自己一起打死）→ `WM_CLOSE` → `TerminateProcess`，最后一级必须在文案里写明「最多丢 5 分钟存档」。

4. **`/query_security_file` 走缓存重放，不要"顺手"让它透传**
   `dispatch` 与它同主机。整主机透传会把 `dispatch` 也送去官方，客户端拿到官方 gateway 就进官服——这正是 12/02 走过的弯路。

---

## 5. 验证基线（合并后请重跑）

```powershell
$env:GOROOT='D:\99_Temp\go\sdk\go'
$env:PATH="D:\99_Temp\go\sdk\go\bin;$env:PATH"
$env:CGO_ENABLED='0'
$env:GOTMPDIR=$null          # 跑 go test 必须置空，否则 patchproxy 的 CA 测试会因 ACL 失败

go build ./...
go test ./...                # 提交时：25 包全绿
cd frontend
.\node_modules\.bin\vitest.cmd run        # 提交时：24 文件 / 288 测试
.\node_modules\.bin\svelte-check.cmd --threshold error   # 0 错误
```

注意：`go test` 期间不要跑启动器，否则 `internal/session` 的 lock 测试会因为 `session.lock` 被占用而失败（这不是回归）。

---

## 6. 尚未闭合的事

- **`getCA()` 把 CA 私钥写进工作目录**（`<cwd>/patch/cyrene-ca-key.pem`）。已加 `.gitignore` 兜底，但根本问题是 vendored 上游代码按相对路径落盘：GUI 启动时落到 `bin/patch/`，CLI 启动时落到当前目录。建议后续改成用户名下的固定目录，并用 `acl_windows.go` 里已有的收紧逻辑处理权限。
- **「自动抓取 + 完整进服」没有在同一轮里验证**：自动抓取已用 `TestLiveCacheThroughWrites` 对真官方验过（30021 字节、`retcode=0`），完整进服在 18:13 / 18:20 各验过一次，但那两次用的是已备好的缓存。补齐需要点一次 UAC。
- **P4 的 Server 页面前端未建**：后端 `internal/hsr/channels.go` 与 `internal/app/server_channels.go` 已就绪，36 个频道在真机确认过。
