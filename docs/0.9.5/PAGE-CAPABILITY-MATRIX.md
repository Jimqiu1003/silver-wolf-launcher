# 页面 × 能力矩阵

基线：`874416e`　依据：[能力架构 ADR](CAPABILITY-ARCHITECTURE-ADR.md)

---

## 图例

| 标记 | 含义 |
|---|---|
| `APP:x` | 应用级功能（不依赖适配器） |
| `GAME:x` | 游戏级能力（适配器声明） |
| `—` | 不门控，始终可见 |
| `NI` | 后端未实现（Readiness = NotImplemented）→ **不出现入口** |
| `NC` | 需要用户配置 |
| `UN` | 环境不满足 |

---

## 1. 全局工作区

| 页面 | 门控 | 后端就绪度 | 前端绑定 | 结论 |
|---|---|---|---|---|
| Game Library | `APP:library` | ⚠️ `Games()` 只读 | ✅ games | 可见；增删游戏待补 |
| Downloads | `APP:downloads` | ✅ 队列已实现并验证（54 项测试） | ❌ 无 | 可见；**待接线** |
| Updates | `APP:updates` | ✅ `CheckUpdate` 等 | ✅ | 可见 |
| Activity | `APP:activity` | ⚠️ 契约已就绪，但写入点只有下载 | ❌ 无 | 可见；需补写入点 |
| Global Settings | `APP:settings` | ✅ `SaveSettings` | ✅ | 可见 |
| Logs | `APP:logs` | ✅ 文件 + 读取 API | ✅ session/proxy | 可见（见日志架构） |

---

## 2. 游戏工作区

| 页面 | 门控 | HSR 是否满足 | 后端就绪度 | 前端绑定 | 结论 |
|---|---|---|---|---|---|
| Dashboard | — | 是 | ✅ `Snapshot` + `Games` | ✅ | **始终可见** |
| Profiles | `GAME:profile` | ✅ 已声明 | ✅ | ❌ 无 | 可见；**待接线** |
| Mods | `GAME:mod-injection` | ✅ 已声明 | ✅ 含启停 | ❌ 无 | 可见；**待接线** |
| Components | `APP:components` | 不门控 | ✅ `CheckComponents` | ✅ | 可见 |
| Packages | `APP:packages` | 不门控 | ⚠️ `skipped` 恒空 | ✅ | 可见 |
| Server | `GAME:external-server` | ✅ 已声明 | ⚠️ 单通道（U4 未做） | ✅ 部分 | 可见；**双通道未实现** |
| Game Settings | `APP:settings` | 不门控 | ✅ | ✅ | 可见（原 Network 已并入） |
| Logs | `APP:logs` | 不门控 | ✅ | ✅ | **移至全局**（见下） |

---

## 3. 与 P0 结论的差异

| 项 | P0 结论 | 本次裁决 | 依据 |
|---|---|---|---|
| 能力枚举需扩充 | 需要补 4 个 | **一个都不加** | 六个提议标识全部已有等价物或属应用级 |
| Components 门控 | 无能力可用 | **应用级，不门控** | schema `game_id` 可空 + 全局组件专用索引 |
| Packages 门控 | 同上 | **应用级，不门控** | 同构表结构 |
| Logs 位置 | 游戏工作区 | **全局工作区** | 日志来自统一管道，无适配器日志接口 |
| Network 位置 | 待定 | **并入 Game Settings** | B-3 已决 |
| 四页无后端 | 全部无 | Downloads/Profiles 后端已就绪 | 子代理已补 |

---

## 4. 就绪度分布（当前）

| 就绪度 | 页面 |
|---|---|
| Supported | Updates、Global Settings、Dashboard、Components、Game Settings、Logs |
| 待接线（后端有、前端无） | Downloads、Profiles、Mods、Activity |
| 部分（后端能力不全） | Server（单通道）、Packages（skipped 缺口） |
| **NotImplemented** | Global Search |

**规则：`NotImplemented` 的页面不出现入口。** 因此 0.9.5 首版导航里不会有
Activity 与 Search，直到它们有后端。

---

## 5. 导航项最终清单（供 P2 实现）

### 全局

```
游戏库  library
下载    downloads        ← 待接线
更新    updates
活动    activity         ← NI，暂不显示
日志    logs             ← 从游戏区移入
设置    settings
```

### 游戏（HSR 实测能力：4 项）

```
总览      dashboard
配置      profiles       （需 profile）
MOD       mods           （需 mod-injection）
组件      components
包        packages
服务端    server         （需 external-server）
游戏设置  game-settings
```

**net 变化**：游戏区 7 项（不是 8，Logs 移走），全局 5 项可见（Activity 隐藏）。

---

## 6. 前端改造点（P2）

`frontend/src/lib/nav.ts` 当前只有 `GAME_NAV` 用能力门控，需改为两轴：

```ts
type NavItem = {
  id: string
  label: string
  workspace: 'global' | 'game'
  appFeature?: AppFeature      // 应用级就绪度门控
  capability?: Capability      // 游戏能力门控
}
```

过滤改为：`readiness[appFeature] !== NotImplemented && (无 capability || 已声明)`。

**注意**：现有 `nav.ts` 已实现 `capability` 单轴过滤，改造是加法而非重写。

