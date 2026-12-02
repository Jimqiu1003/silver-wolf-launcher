# Design System v1.0 — 实现说明

状态：**P1 已落地**
令牌唯一定义：`frontend/src/styles/tokens.css`
基线：`feature/unified-platform-0.9.0`

---

## 1. 实现原则

| 原则 | 落地方式 |
|---|---|
| 品牌色只出现一次 | 颜色字面量只在 `tokens.css`；页面与组件全部 `var()` |
| 机制复用、值替换 | 沿用 0.8.x 已有的 CSS 变量机制，只换值（§8.10 不重写能工作的模块） |
| 派生色不新增色相 | 边框、悬停、状态底色全部由基础色 + 透明度合成 |
| 不打包字体 | 只声明字体栈，依赖系统回退（§8.9 避免不必要的依赖） |

---

## 2. 令牌清单

### 2.1 颜色（冻结值）

| 令牌 | 值 | 用途 |
|---|---|---|
| `--color-app-bg` | `#11131a` | 最外层背景 |
| `--color-base-bg` | `#181b25` | 面板底色 |
| `--color-surface` | `#222634` | 卡片、输入区 |
| `--color-elevated` | `#303648` | 悬停、浮起层 |
| `--color-brand` | `#8174e8` | 品牌紫（固定） |
| `--color-brand-hover` | `#a49aff` | 品牌悬停 |
| `--color-text` | `#f3f4fa` | 主文本 |
| `--color-text-secondary` | `#b5bbcb` | 次文本 |
| `--color-text-muted` | `#81899c` | 弱化文本 |
| `--color-success` | `#55c99a` | 成功 |
| `--color-warning` | `#e9b65d` | 警告 |
| `--color-danger` | `#e56b78` | 错误 |

### 2.2 派生色（由上面的色合成，不引入新色相）

| 令牌 | 合成方式 |
|---|---|
| `--color-border` | 主文本色 8% |
| `--color-border-strong` | 主文本色 14% |
| `--color-border-brand` | 品牌色 42% |
| `--color-brand-soft` / `-softer` | 品牌色 14% / 8% |
| `--color-success-soft` / `-border` | 成功色 12% / 32% |
| `--color-warning-soft` / `-border` | 警告色 12% / 32% |
| `--color-danger-soft` / `-border` | 错误色 12% / 32% |
| `--color-surface-hover` / `-active` | 主文本色 4% / 7% |
| `--color-input-bg` | 黑 22% |
| `--color-scrim` | 黑 56% |

**为什么用透明度而不是新十六进制值**：改一个品牌色，全站中间态跟着变。
写死 `#2a3145` 就做不到了。

### 2.3 布局

| 令牌 | 值 |
|---|---|
| `--layout-sidebar-w` | 224px |
| `--layout-topbar-h` | 64px |
| `--layout-pad-x` / `-y` | 32px / 28px |
| `--layout-card-gap` | 16px |
| `--layout-drawer-w` | 480px |

### 2.4 圆角

`--radius-card: 12px` · `--radius-hero: 16px` · `--radius-control: 8px` · `--radius-pill: 999px`

### 2.5 字体

```css
--font-ui:   Inter, "Microsoft YaHei UI", "Microsoft YaHei", -apple-system, "Segoe UI", system-ui, sans-serif;
--font-mono: "Cascadia Code", "Cascadia Mono", Consolas, "JetBrains Mono", ui-monospace, monospace;
```

中文回退到 **Microsoft YaHei UI**（任务书 §3），不是泛指的 sans-serif。

### 2.6 字号阶梯

`--text-xs 11` · `--text-sm 12` · `--text-base 14` · `--text-md 15` · `--text-lg 18` ·
`--text-xl 22` · `--text-2xl 28` · `--text-hero 36`

### 2.7 间距阶梯（4 的倍数）

`--space-1 4` · `-2 8` · `-3 12` · `-4 16` · `-5 20` · `-6 24` · `-8 32` · `-10 40` · `-12 48`

### 2.8 动效

`--ease: cubic-bezier(0.2, 0.7, 0.3, 1)` · `--duration-fast 120ms` · `--duration 160ms` · `--duration-slow 240ms`

---

## 3. 兼容别名（迁移期）

0.8.x 的 5 个页面仍用旧变量名。P1 保留映射而不是改页面：

| 旧名 | 新令牌 |
|---|---|
| `--bg` | `--color-app-bg` |
| `--panel` | `--color-base-bg` |
| `--panel-2` | `--color-surface` |
| `--line` / `--line-soft` | `--color-border` |
| `--text` | `--color-text` |
| `--muted` | `--color-text-secondary` |
| `--dim` | `--color-text-muted` |
| `--accent` | `--color-brand` |
| `--accent-soft` | `--color-brand-soft` |
| `--ok` / `--warn` / `--bad` | 成功 / 警告 / 错误 |
| `--r` / `--r-sm` | `--radius-card` / `--radius-control` |

**新代码必须用新名字。** P2 重做外壳时旧别名只在未被触碰的页面里继续生效。

---

## 4. 组件

### 4.1 `StateBlock.svelte`（已实现）

六态收敛的唯一出口。IA §4 要求每个取数区块都实现六态，如果每页各写一套，
视觉必然不一致，且最容易漏的是 `unknown` 与 `partial` —— 恰是本项目踩过坑的两种。

| 属性 | 说明 |
|---|---|
| `state` | `ready / loading / empty / error / unavailable / partial / unknown` |
| `title` | 缺省时按状态给默认文案，不出现空白区块 |
| `message` | 错误态放**后端原文**，不替换成"操作失败" |
| `actionLabel` + `onAction` | 两者都有才渲染按钮 |
| 插槽 | 仅 `ready` 时渲染 |

无障碍：错误用 `role="alert"`（必须立即播报），其余 `role="status"`；
加载动画尊重 `prefers-reduced-motion`。

### 4.2 CSS 工具类（已在 app.css）

`.panel` / `.panel-title` / `.tag[data-tone]` / `.dot[data-tone]` / `.mono` / `.muted` / `.dim` / `pre.log`

**不额外造 Svelte 包装组件**：按钮、面板、标签目前都用 CSS 类，页面已在用。
在没有页面真正需要之前先包一层属于投机抽象（§8.9）。

---

## 5. 硬编码清理

审计期统计曾报"11 处"，那是我正则写错——`#[0-9a-fA-F]{3,8}` 把 Svelte 的 `{#each`
当成颜色匹配了。**准确数字：页面 6 处 + `App.svelte` 6 处 + `app.css` 非令牌 10 处。**

P1 已全部替换为令牌引用。当前状态：

```
$ 颜色字面量扫描（排除 node_modules）
  tokens.css: 13 处     ← 全部是令牌定义本身，合法
  其他文件:   0 处
```

验收命令：

```powershell
Get-ChildItem frontend\src -Recurse -Include '*.svelte','*.css' |
  Where-Object { $_.FullName -notmatch 'node_modules' -and $_.Name -ne 'tokens.css' } |
  ForEach-Object {
    $n = (Select-String -LiteralPath $_.FullName -Pattern '#[0-9a-fA-F]{6}(?![0-9a-fA-F])' -AllMatches |
          ForEach-Object { $_.Matches }).Count
    if ($n -gt 0) { "$($_.Name): $n" }
  }
# 期望：无输出
```

---

## 6. 测试

| 文件 | 覆盖 |
|---|---|
| `components/StateBlock.test.ts` | 六态的渲染、role、按钮回调、默认文案（11 项） |
| `components/state-block.test.ts` | 后端四态 → 界面状态的映射、默认表完整性（7 项） |

其中最关键的一条：`fromFieldState('unknown')` 必须返回 `unknown`，
**不得**落到 `ready`。映射错了界面就会把"读不到"渲染成"一切正常"。

---

## 7. 尚未做的（留给后续阶段）

| 项 | 计划 |
|---|---|
| Button / Card / Drawer / Toolbar 等 Svelte 组件 | P2/P3 页面真正需要时再加 |
| 亮色主题 | 任务书 §2 冻结为 Dark only |
| 字体打包 | 不打包，用系统回退 |
| 图标系统 | P3 需要时引入（优先内联 SVG，避免图标库依赖） |
