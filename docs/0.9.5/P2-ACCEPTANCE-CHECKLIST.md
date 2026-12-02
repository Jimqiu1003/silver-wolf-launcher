# P2 验收清单（lead 用）

阶段：应用外壳（0.9.5）
基线：`aab5e21`
产出方：`frontend-shell`（前端）+ `backend-readiness`（就绪度与 Activity 写入点）
验收方：lead

法规依据：任务书 §11「每个阶段结束提供 8 项」、§12 发布标准。

---

## 1. 硬性验收（任一不过则退回）

| # | 检查 | 方法 |
|---|---|---|
| A1 | 只改了 `frontend/` | `git status` 过滤 `.go` |
| A2 | 两个子代理作用域无重叠 | 文件清单比对 |
| A3 | 现有 71 项前端测试全绿 | `npm test` |
| A4 | `svelte-check` 0 错误 | 命令输出 |
| A5 | 不新增颜色字面量 | grep `#[0-9a-fA-F]{6}` 仅 tokens.css |
| A6 | 不新增 npm 依赖（或已说明理由） | `git diff package.json` |

---

## 2. 功能验收

| # | 检查 | 期望 |
|---|---|---|
| B1 | 侧栏固定 224px、顶栏 64px | 目测 + CSS |
| B2 | 全局/游戏两组导航分区 | 渲染结构 |
| B3 | 按能力过滤：HSR（4 能力）下 profiles 不出现 | 有测试 |
| B4 | `not-implemented` 项不出现（search） | 有测试 |
| B5 | readiness 缺省 `{}` 时不误藏入口 | 有测试 |
| B6 | 切换游戏不触发启动/停止 | mock 断言 |
| B7 | 每游戏导航状态独立保留 | 复用 workspace 测试 |
| B8 | 无素材时显示色块 + 首字，非空白 | 目测 |
| B9 | 现有 5 页仍可渲染、功能不回归 | 手工核对映射 |

---

## 3. 后端验收（backend-readiness）

| # | 检查 | 期望 |
|---|---|---|
| C1 | `uiview/readiness.go` 五态 + `AppFeature` | 类型存在 |
| C2 | `DefaultFeatureStatuses()` 中 search = not-implemented | 实读 |
| C3 | `Launcher.Features()` 存在且不发网络请求 | 代码审 |
| C4 | Activity 写入点 ≥ 8 处（会话/服务端/组件/Profile/MOD） | grep `RecordOperation` |
| C5 | 记录失败不影响主操作 | 代码审 + 测试 |
| C6 | 只在成功后记录 | 测试 |

---

## 4. 需要我亲自复核的点

这几处最容易出问题，不交给子代理自证：

1. **就绪度表是否乐观**——`DefaultFeatureStatuses()` 里有没有把没做的标成 supported
2. **`not-implemented` 是否真的隐藏**，而不是灰掉
3. **切换游戏是否真的无副作用**——检查有没有顺手调用 `startOfficial` 之类
4. **现有 5 页的映射是否丢功能**——特别是 `Components.svelte` 的更新门控逻辑（`deriveUpdateView`）
5. **`frontend/src/lib/nav.ts` 的两轴改动是否破坏原有 `visibleNav` 调用点**

---

## 5. 已知会在 P2 留下的缺口（不算失败）

| 项 | 原因 |
|---|---|
| 搜索只有 Ctrl+K 占位 | 真正搜索在 P6 |
| 素材为纯色块 | 素材管理在 P3 |
| Profiles/Mods/Downloads 页面仍是占位 | 前端接线在 P4/P5 |
| `packages` 复用 Components 页面 | 拆分在 P4 |

---

## 6. 验收结论模板

```
P2 验收：通过 / 有条件通过 / 退回
硬性 A1–A6：
功能 B1–B9：
后端 C1–C6：
未通过项：
需修复：
```
