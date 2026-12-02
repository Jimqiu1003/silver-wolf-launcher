# 日志架构（Task 3）

基线：`874416e`　结论：**Logs 移至全局工作区**

---

## 1. 现状审计

### 1.1 已有的日志产物（实读磁盘）

`%AppData%\SilverWolfLauncher\logs\`：

| 文件 | 生产者 | 格式 | 大小（本机实测） |
|---|---|---|---|
| `session-YYYYMMDD-HHMMSS.log` | `internal/session/private.go:457` | 纯文本 | 6–10 KB/次 |
| `proxy-YYYYMMDD.jsonl` | 代理运行时 | JSONL | 18–114 KB/日 |
| `apply.log` | 自更新（R6） | 纯文本 | 小 |
| `rollback.log` | 回退（R6） | 纯文本 | 小 |

**另有隐形日志**：`internal/hsr/server.go:58` 把服务端 stdout 写到
`os.TempDir()/silverwolf-<dir>.out.log`——**在临时目录里**，
用户找不到、系统清理会删、也不在统一的日志页里。

### 1.2 读取 API

| 方法 | 签名 | 覆盖 |
|---|---|---|
| `SessionLog` | `(lines int) (string, error)` | 只读**最近一个** session 日志 |
| `ProxyLog` | `(lines int) ([]map[string]any, error)` | 当日 proxy JSONL |

### 1.3 缺失

- 无日志文件列表（无法选择看哪一天/哪一个）
- 无按来源过滤（session / proxy / update / server）
- 无级别过滤
- 无分页 / 尾部加载（大文件会一次性读入）
- 服务端日志不在统一目录
- 无脱敏

---

## 2. 决策：Logs 属于全局工作区

### 证据

1. **日志管道是统一的**：四种日志都由同一个应用进程写，路径同一个目录。
2. **没有适配器级日志接口**：`core.GameAdapter` 的 6 个方法里没有任何日志相关方法，
   现有日志也不是适配器写的——是 `internal/session` 与代理运行时写的。
3. **跨游戏关联**：代理日志与服务端日志不区分游戏；会话日志带游戏语义但同构。
4. 若放在游戏工作区，切换游戏会让"刚才那个日志"消失，而排障恰恰需要跨游戏看。

**结论：全局工作区单页，内建"来源"过滤，游戏只是日志的一个标签。**

---

## 3. 目标架构

### 3.1 分层

```
┌─ 日志生产者（写入方）
│   session   → session-*.log      纯文本
│   proxy     → proxy-*.jsonl      JSONL（结构化）
│   update    → apply.log/rollback.log
│   server    → server-*.log       ← 需从 %TEMP% 迁到 logs/
│   adapter   → （可选）由适配器提供的"日志源描述"，不自己写
│
├─ 日志索引层（新增）
│   LogSource { ID, Kind, Path, GameID?, Format, Size, ModTime }
│   扫描 logs/ 目录 → 产出可枚举的源列表
│
└─ 日志读取层（新增）
    ReadSource(id, tail N, level?, since?) → 条目流
    统一脱敏 → 返回
```

### 3.2 日志源描述（适配器可选支持）

任务书要求"不要假设每个适配器都有日志实现"。因此：

```go
// 可选接口，不是 GameAdapter 的必需方法
type LogProvider interface {
    // LogSources 返回该游戏自己的日志文件位置（若存在）
    LogSources() []LogSource
}
```

- 适配器**不实现**该接口 → 只有应用级日志源，页面照常工作
- 适配器实现 → 额外列出它自己的日志文件
- **适配器不负责写日志**，只负责"告诉我们在哪"

这避免了"每个适配器必须实现日志"的强制要求。

### 3.3 过滤

| 维度 | 取值 |
|---|---|
| 来源 | session / proxy / update / server / adapter:<gameId> |
| 游戏 | 全部 / 当前游戏 / 指定游戏（仅 session 与 adapter 源有此项） |
| 级别 | all / info / warn / error（proxy 是 JSONL，有 level 字段；纯文本按前缀推断，推断不出就归 info 并标注） |
| 时间 | 最近 N 小时 / 指定文件 |
| 文本 | 子串匹配（本地，不做正则以防用户输入灾难性回溯） |

**级别推断必须诚实**：纯文本日志没有结构化级别时，界面要标注"级别为推断"，
不能假装精确。

### 3.4 访问 API（新增）

```go
func (l *Launcher) LogSources() uiview.LogSourcesView        // 可枚举的源
func (l *Launcher) LogTail(id string, n int) uiview.LogTailView  // 尾部 N 行
```

保留现有 `SessionLog` / `ProxyLog` 作为兼容别名，内部转发到新实现——
**不破坏现有前端调用**。

### 3.5 脱敏要求

| 内容 | 处理 |
|---|---|
| 路径中的用户名 | `C:\Users\<name>\` → `C:\Users\<user>\` |
| 令牌 / PAT / 密码 | 形如 `ghp_*`、`Bearer *`、`password=` 的值替换为 `<redacted>` |
| 证书私钥块 | `-----BEGIN ... PRIVATE KEY-----` 起止之间全部替换 |
| IP / 端口 | **保留**（排障必需，且本机私服地址是 loopback） |
| 会话 ID / PID | 保留（同机排障必需） |

**脱敏在读取层做，不在界面做**——否则任何绕过界面的读取（导出、复制）都会漏。

---

## 4. 迁移与兼容

1. `server.go` 的输出日志路径从 `os.TempDir()` 改为 `logs/server-*.log`
   （**独立改动，需单独评审**：改路径会让旧日志"消失"于新页面，
   建议首次启动时把 `%TEMP%` 下的旧文件复制过来并保留原文件）
2. 现有 `SessionLog` / `ProxyLog` 保留，内部委托新实现
3. 日志文件不迁移、不改名（历史文件仍可被扫描到）

---

## 5. 验收

- [ ] 日志源列表能列出 4 类来源（session / proxy / update / server）
- [ ] 适配器未实现 `LogProvider` 时，页面仍正常工作（不报错、不空窗）
- [ ] 大文件使用尾部加载，内存不随文件线性增长（有测试：构造 50 MB 假日志）
- [ ] 脱敏对三类敏感内容有效，且有测试
- [ ] 级别为推断时界面有标注
- [ ] 现有 `SessionLog` / `ProxyLog` 调用不回归

---

## 6. 未解决

| 项 | 说明 |
|---|---|
| 日志保留策略 | 目前无上限，`proxy-*.jsonl` 单日可到 114 KB、持续增长。需定保留天数或总量上限 |
| 实时跟随 | 是否做 tail -f 式实时刷新（涉及文件监听与性能） |
| 导出 | 排障包导出（含脱敏）是否需要 |
