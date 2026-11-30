# R5 验收报告 — UI 与工程质量

日期：2026-11-30
分支：`stabilization/0.7.0`

---

## 1. 逐项

| R5 要求 | 处理 | 状态 |
|---|---|---|
| 游戏运行期间禁止直接停止服务端 | R2 已实现：`StopServer` 检查 `StarRail`；按钮同步禁用 | ✅ |
| 服务端运行期间禁止版本切换 | `ServerUse` 拒绝；服务端页「切换」按钮在服务端/游戏/会话任一存在时禁用 | ✅ |
| 统一 UI 与 CLI 的状态判断 | 抽出 `session.Active()`，界面 `activeSession()` 与 CLI `status` 共用 | ✅ |
| 补充前端自动化测试 | vitest 2.1.9 + 11 个用例，覆盖会话判定与展示映射 | ✅ |
| Windows GitHub Actions CI | `.github/workflows/ci.yml`：前端 check/test/build → gofmt/vet/test/build → 产物 | ✅ |
| 更新 DEVELOPMENT.md | 新增 §2.0 构建脚本、§2.2.1 Defender、§3 前端测试、§7 CI | ✅ |
| 更新 COMPLIANCE.md | 新增 R1–R5 章节，更新缺口状态 | ✅ |
| 更新 README 与 CHANGELOG | 版本 0.7.0、构建说明、测试命令 | ✅ |
| 修正许可证版权归属 | 原文件写的是上游 `Copyright (c) 2025 Firefly Shelter`，本项目自己的归属缺失 | ✅ |
| 缩小 Defender 排除范围 | 从 `D:\01_MyProjects` 收到 `…\Silver Wolf Launcher\bin` + `…\.local` | ✅ |

---

## 2. 状态判断统一

改前：界面与 CLI 各写一套。

- 界面：`Snapshot()` 里读状态文件 + 判断 PID 存活
- CLI：完全不看会话状态

改后：`internal/session/running_server.go` 增加

```go
func Active() (Status, bool)
```

界面 `activeSession()` 变成一行转发，CLI `status` 直接打印：

```
会话        无
```

或

```
会话        private · running（PID 12345）游戏已启动，私服链路就绪
```

**顺带修掉一个隐患**：陈旧状态（会话进程被强杀后留下的状态文件）现在只在一处清理，
不会出现「界面清掉了、CLI 还认为有会话」这种分裂。

---

## 3. 前端测试

新增 `frontend/src/lib/session.ts`，把原本写在组件里的判断抽成纯函数：

| 函数 | 作用 |
|---|---|
| `phaseLabel(phase)` | 阶段 → 中文；未知阶段原样返回，空串给占位符 |
| `modeLabel(mode)` | 官方服 / 私服 |
| `canStart({session, game, blockers})` | 能否启动：三条独立拒绝条件 |
| `sessionBlocksStart(session)` | 会话存在即阻断 |
| `phaseTone(phase)` | 失败用 bad，其余 ok |

11 个用例，`npm test` 全绿。`Home.svelte` 改为调用这些函数——
测试覆盖的是**生产代码**，不是复制品。

选 vitest 2.x 而不是最新版：最新版要求 vite ≥ 6，而本项目在 vite 5.4.21 上，
升级构建链不属于本次稳定性范围。

---

## 4. CI

`.github/workflows/ci.yml`，Windows runner：

```
npm ci → npm run check → npm test → npm run build
  → gofmt（未格式化即失败） → go vet → go test → go build
  → 产出 cli 与 gui 两个二进制
```

两个要点：

1. **前端必须先构建**：桌面端用 `//go:embed all:frontend/dist`，没 dist 也能编译但界面是占位页。
2. **`go-version-file: go.mod`**：go.mod 声明 1.26.1，`check-latest: true` 让 setup-go 去取。
   如果首次运行失败，多半是 runner 还没有该版本，改 `go-version` 即可。

---

## 5. 许可证

原文件：

```
Copyright (c) 2025 Firefly Shelter
```

那是上游 CyreneLauncher 的归属。本项目自己的版权声明缺失，且没有说明
`internal/upstream/cyrene/patchproxy` 的来源。改为：

```
Copyright (c) 2026 Silver Wolf Launcher contributors
Portions Copyright (c) 2025 Firefly Shelter (CyreneLauncher)
```

并在正文说明 proxy 包派生自 CyreneLauncher `pkg/patch-proxy`（MIT）。
MIT 要求保留原声明，这样既合规又不再把上游当成整个项目的主人。

---

## 6. Defender 排除范围

| 前 | 后 |
|---|---|
| `D:\01_MyProjects`（整个项目根，含所有无关项目） | `…\Silver Wolf Launcher\bin`、`…\Silver Wolf Launcher\.local` |

理由：只有这两个目录会产出被误报的二进制（`bin` 是输出，`.local\tmp` 是 `GOTMPDIR`）。
排除整个 `D:\01_MyProjects` 会让该目录下所有其他项目的文件也不再被实时扫描。

执行后仍能正常构建（已验证），实时保护保持开启。

---

## 7. 验证

```
gofmt -l cmd internal .        空
go vet ./...                   exit 0
go test ./...                  exit 0（13 个包）
npx svelte-check               0 errors, 0 warnings
npm test                       11 passed
pwsh -File .\build.ps1         两个产物均生成
```

---

## 8. 已知限制

1. ~~CI 未在本机验证过~~ —— **已验证**：PR #1 上 CI 跑通（两次，各约 3 分钟）。

   首次运行**失败**过一次，原因是行尾：`windows-latest` 的 `core.autocrlf=true` 会在
   checkout 时把 LF 转成 CRLF，而 `gofmt` 要求 LF，于是报告「全仓 60 多个 Go 文件未格式化」。
   本地看不出问题，因为本地文件是工具直接写的 LF，从不经过 checkout 转换。
   已加 `.gitattributes`（`* text=auto eol=lf`）强制工作区 LF，之后两轮全绿。

   教训：**同一命令在本地干净、在 CI 红，先怀疑环境差异而不是代码。**
2. **前端测试只覆盖纯函数**：组件渲染、Wails 绑定调用不在覆盖范围内。
   要覆盖它们需要 jsdom + 一个 `/wails/runtime.js` 的 mock，属于下一步工作。
3. **CI 不跑真实游戏相关测试**：注入、证书、会话锁的真机用例需要管理员权限与真实客户端，
   CI 上只跑单元测试。

