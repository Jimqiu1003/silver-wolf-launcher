# U1 数据模型与目录契约（初稿）

状态：**草案**，随 U2 实施调整。调整需回写本文件并在 PR 中说明。
所属决策：[ADR-008](adr/ADR-008-storage.md)（存储）· [ADR-009](adr/ADR-009-path-trust.md)（信任）·
[ADR-010](adr/ADR-010-multi-game-config.md)（多游戏）

---

## 1. 目录契约

```
%AppData%\SilverWolfLauncher\
├── launcher.db                 权威数据库（ADR-008）
├── launcher.db-wal              SQLite WAL
├── launcher.db-shm
├── path-trust.dat               DPAPI 加密的路径信任（ADR-009，不入库）
├── session.lock                 跨进程会话锁（R1，保留文件形态）
├── session.state.json           会话状态（R1/R6，保留文件形态：需被无 DB 句柄的进程读取）
├── silverwolf.json.migrated     旧配置（迁移后改名保留，不删除）
├── backups\
│   └── launcher-<schema>-<ts>.db
├── logs\
│   ├── session-*.log
│   ├── apply.log
│   └── rollback.log
├── updates\                     更新暂存（R6 既有结构，保留）
│   └── <version>\staged.json
└── downloads\                   下载暂存（U5，每次任务独立子目录）

%LocalAppData%\SilverWolfLauncher\   ← 仅缓存类，可安全删除
└── cache\
```

**不变的约定（继承 R1/R6）**

- `session.lock` / `session.state.json` 仍在 `%AppData%`，**不进数据库**：
  会话进程与 CLI 需要在没有数据库连接的情况下读取它们。
- `updates\` 的事务记录（`staged.json` / `selfupdate.txn.json`）保持文件形态：
  它们是崩溃恢复的第一手证据，不应依赖数据库可打开。

---

## 2. 数据库 Schema（DDL 初稿）

约定：
- 全部时间戳为 UTC ISO8601 文本。
- 布尔用 `INTEGER`（0/1）。
- 游戏相关表**必须有** `game_id` 且外键指向 `games(id)`。
- 删除策略：`games` 删除时级联删除其游戏数据；`profiles` 删除时级联删除其 mods。

```sql
-- ── 迁移 ───────────────────────────────────────────────
CREATE TABLE schema_migrations (
    version     INTEGER PRIMARY KEY,
    applied_at  TEXT NOT NULL
);

-- ── 全局 ───────────────────────────────────────────────
CREATE TABLE settings (
    key         TEXT PRIMARY KEY,
    value       TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

-- ── 游戏与安装 ─────────────────────────────────────────
CREATE TABLE games (
    id          TEXT PRIMARY KEY,          -- 'hsr'，由 adapter 提供，仅作 ID
    name        TEXT NOT NULL,
    adapter_id  TEXT NOT NULL,
    created_at  TEXT NOT NULL
);

CREATE TABLE installations (
    id          TEXT PRIMARY KEY,
    game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    root        TEXT NOT NULL,
    executable  TEXT NOT NULL,
    version     TEXT,
    is_valid    INTEGER NOT NULL DEFAULT 0,
    detected_at TEXT NOT NULL,
    UNIQUE (game_id, root)
);
CREATE INDEX idx_installations_game ON installations(game_id);

-- ── Profile ────────────────────────────────────────────
CREATE TABLE profiles (
    id          TEXT PRIMARY KEY,
    game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    is_active   INTEGER NOT NULL DEFAULT 0,
    config_json TEXT NOT NULL DEFAULT '{}',  -- adapter 私有配置，core 不解释
    created_at  TEXT NOT NULL,
    UNIQUE (game_id, name)
);
-- 同一游戏同时只能有一个 active profile
CREATE UNIQUE INDEX idx_profiles_active
    ON profiles(game_id) WHERE is_active = 1;

-- ── MOD ────────────────────────────────────────────────
CREATE TABLE mods (
    id              TEXT PRIMARY KEY,
    profile_id      TEXT NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    rel_path        TEXT NOT NULL,          -- 相对 Mods 目录，禁止绝对路径
    enabled         INTEGER NOT NULL DEFAULT 1,
    metadata_json   TEXT NOT NULL DEFAULT '{}',
    installed_at    TEXT NOT NULL,
    UNIQUE (profile_id, rel_path)
);
CREATE INDEX idx_mods_profile ON mods(profile_id);

-- ── 组件与包版本 ───────────────────────────────────────
CREATE TABLE components (
    id              TEXT PRIMARY KEY,
    game_id         TEXT REFERENCES games(id) ON DELETE CASCADE,  -- NULL = 全局组件
    component_key   TEXT NOT NULL,          -- 'xxmi' / 'srmi' / 'cyrenehook' / 'launcher'
    name            TEXT NOT NULL,
    kind            TEXT NOT NULL,          -- self / external / generated
    source          TEXT,
    current_version TEXT,
    installed_path  TEXT,
    -- 注意：路径「是否被信任」不在这里，见 ADR-009 的 path-trust.dat
    updated_at      TEXT NOT NULL,
    UNIQUE (game_id, component_key)
);

CREATE TABLE packages (
    id              TEXT PRIMARY KEY,
    game_id         TEXT REFERENCES games(id) ON DELETE CASCADE,
    package_key     TEXT NOT NULL,
    latest_version  TEXT,
    skipped_version TEXT,                   -- M-05 三态之一
    deployed_version TEXT,
    checked_at      TEXT,
    UNIQUE (game_id, package_key)
);

-- ── 下载与任务 ─────────────────────────────────────────
CREATE TABLE downloads (
    id              TEXT PRIMARY KEY,
    game_id         TEXT REFERENCES games(id) ON DELETE SET NULL,
    url             TEXT NOT NULL,
    asset_name      TEXT NOT NULL,
    dest_path       TEXT NOT NULL,
    expected_sha256 TEXT NOT NULL,          -- 空 = 不允许开始（沿用 R6）
    size_bytes      INTEGER,
    received_bytes  INTEGER NOT NULL DEFAULT 0,
    state           TEXT NOT NULL,          -- queued/running/paused/verifying/done/failed
    attempts        INTEGER NOT NULL DEFAULT 0,
    last_error      TEXT,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);
CREATE INDEX idx_downloads_state ON downloads(state);

CREATE TABLE tasks (
    id          TEXT PRIMARY KEY,
    kind        TEXT NOT NULL,              -- install/update/verify/...
    ref_id      TEXT,
    state       TEXT NOT NULL,
    progress    INTEGER NOT NULL DEFAULT 0,
    message     TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE TABLE operations (
    id          TEXT PRIMARY KEY,
    kind        TEXT NOT NULL,
    game_id     TEXT,
    detail      TEXT,
    result      TEXT,                       -- ok/failed
    created_at  TEXT NOT NULL
);
CREATE INDEX idx_operations_time ON operations(created_at DESC);
```

### 2.1 不在数据库里的东西（明确）

| 数据 | 位置 | 理由 |
|---|---|---|
| 路径信任记录 | `path-trust.dat` | ADR-009：需 DPAPI，且数据库会随诊断包导出 |
| 会话锁与状态 | `session.lock` / `session.state.json` | 需被无 DB 句柄进程读取 |
| 更新事务记录 | `updates\<ver>\staged.json` 等 | 崩溃恢复的第一手证据 |
| 凭据 | 不存储 | 本阶段无凭据需求 |

---

## 3. 迁移方案（0.8.1 → 0.9.0）

### 3.1 步骤

```
启动
 ├─ launcher.db 存在？
 │   ├─ 是 → quick_check → 应用未执行的迁移 → 正常启动
 │   └─ 否 → 有 silverwolf.json？
 │            ├─ 是 → 备份 json → 建库 → 导入 → 校验 → 标记 legacy_import
 │            └─ 否 → 建库（全新安装）
```

### 3.2 字段映射（0.8.1 → 0.9.0）

| 0.8.1 `silverwolf.json` | 0.9.0 |
|---|---|
| `GamePath` | `games('hsr')` + `installations(root, executable)` |
| `ServerPath` | `components('march7thhoney')` 的 `installed_path` |
| `CAPath` / `HookDLL` | `components` 的 `installed_path` + 一条待授权的信任记录 |
| `SRMIDir` / `EnableMods` | `components('srmi')` + `settings` |
| `HTTPPort` / `GamePort` | `settings`（全局）或 profile config |
| `ProxyPort` | `settings` |

**路径信任不迁移**：0.8.1 没有任何信任记录，迁移后必须走一次显式授权（ADR-009）。

### 3.3 保护

- 导入前把原文件复制到 `backups/silverwolf-<ts>.json`。
- 导入在**单事务**内完成；失败则整体回滚，数据库回到空库状态并删除（不留下半成品）。
- 导入后逐项比对；不一致则 `legacy_import = pending` 并提示，不静默通过。
- 迁移完成前**不删除、不改名**原 JSON。

### 3.4 回滚到 0.8.1

```
1. 关闭 0.9.0
2. 删除 launcher.db（含 -wal/-shm）
3. 若 silverwolf.json 已被改名为 .migrated，改回
4. 若已删，从 backups/silverwolf-<ts>.json 恢复
5. 0.8.1 启动
```

前提：**在 `.migrated` 生成后的一段时间内不删除备份**（保留策略由 U2 定，建议 ≥10 次启动 + 30 天）。

---

## 4. Schema 版本策略

| 规则 | 说明 |
|---|---|
| 版本单调递增 | `0001_init.sql`、`0002_add_xxx.sql` |
| 单向 | 不写 down migration；回滚靠备份 |
| 可检测 | 启动时读到高于当前程序的版本 → **拒绝启动并提示升级程序**，不尝试降级 |
| 单事务 | 每个迁移文件在一个事务内执行 |
| 幂等检测 | 记录在 `schema_migrations`，已应用的跳过 |

---

## 5. 待 U2 决定的事项

1. 纯 Go SQLite 驱动的最终选择（`modernc.org/sqlite` 候选，**未验证** `CGO_ENABLED=0` 构建）
2. `settings` 是否需要按 game 分区（当前设计为全局 + profile config）
3. Profile 的 `config_json` 与 `settings` 的边界（哪些进 JSON、哪些进表）
4. 备份保留策略的具体数值
5. 下载续传：是否在 `downloads` 表记录 ETag / Last-Modified
