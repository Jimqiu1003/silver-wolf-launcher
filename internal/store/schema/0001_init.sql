-- 0001_init.sql — 0.9.0 初始 schema
--
-- 决策依据：docs/adr/ADR-008-storage.md（单库、WAL、外键、版本化迁移）
--           docs/adr/ADR-010-multi-game-config.md（按 game_id 分区）
-- 设计初稿：docs/U1-DATA-MODEL.md
--
-- 约定：
--   * 时间一律 UTC ISO8601 文本
--   * 布尔用 INTEGER 0/1
--   * 游戏相关表必须有 game_id 并外键到 games(id)
--   * 迁移单向：不写 down migration，回滚靠备份

CREATE TABLE games (
    id          TEXT PRIMARY KEY,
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

CREATE TABLE profiles (
    id          TEXT PRIMARY KEY,
    game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    is_active   INTEGER NOT NULL DEFAULT 0,
    config_json TEXT NOT NULL DEFAULT '{}',
    created_at  TEXT NOT NULL,
    UNIQUE (game_id, name)
);

-- 同一游戏同时只能有一个激活 Profile。
-- 用部分唯一索引让数据库保证，而不是靠代码记得先清旧的。
CREATE UNIQUE INDEX idx_profiles_active
    ON profiles(game_id) WHERE is_active = 1;

CREATE TABLE mods (
    id            TEXT PRIMARY KEY,
    profile_id    TEXT NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    rel_path      TEXT NOT NULL,
    enabled       INTEGER NOT NULL DEFAULT 1,
    metadata_json TEXT NOT NULL DEFAULT '{}',
    installed_at  TEXT NOT NULL,
    UNIQUE (profile_id, rel_path)
);

CREATE INDEX idx_mods_profile ON mods(profile_id);

CREATE TABLE components (
    id              TEXT PRIMARY KEY,
    game_id         TEXT REFERENCES games(id) ON DELETE CASCADE,
    component_key   TEXT NOT NULL,
    name            TEXT NOT NULL,
    kind            TEXT NOT NULL,
    source          TEXT,
    current_version TEXT,
    installed_path  TEXT,
    updated_at      TEXT NOT NULL
);

-- 组件唯一性：全局组件（game_id IS NULL）与每游戏组件分开约束。
-- 不能用 UNIQUE(game_id, component_key)：NULL 在 SQLite 的唯一索引里互不相等，
-- 全局组件会因此可以重复插入。
CREATE UNIQUE INDEX idx_components_game_key
    ON components(game_id, component_key) WHERE game_id IS NOT NULL;
CREATE UNIQUE INDEX idx_components_global_key
    ON components(component_key) WHERE game_id IS NULL;

CREATE TABLE packages (
    id               TEXT PRIMARY KEY,
    game_id          TEXT REFERENCES games(id) ON DELETE CASCADE,
    package_key      TEXT NOT NULL,
    latest_version   TEXT,
    skipped_version  TEXT,
    deployed_version TEXT,
    checked_at       TEXT
);

CREATE UNIQUE INDEX idx_packages_game_key
    ON packages(game_id, package_key) WHERE game_id IS NOT NULL;
CREATE UNIQUE INDEX idx_packages_global_key
    ON packages(package_key) WHERE game_id IS NULL;

CREATE TABLE downloads (
    id              TEXT PRIMARY KEY,
    game_id         TEXT REFERENCES games(id) ON DELETE SET NULL,
    url             TEXT NOT NULL,
    asset_name      TEXT NOT NULL,
    dest_path       TEXT NOT NULL,
    expected_sha256 TEXT NOT NULL,
    size_bytes      INTEGER,
    received_bytes  INTEGER NOT NULL DEFAULT 0,
    state           TEXT NOT NULL,
    attempts        INTEGER NOT NULL DEFAULT 0,
    last_error      TEXT,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

CREATE INDEX idx_downloads_state ON downloads(state);

CREATE TABLE tasks (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL,
    ref_id     TEXT,
    state      TEXT NOT NULL,
    progress   INTEGER NOT NULL DEFAULT 0,
    message    TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE operations (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL,
    game_id    TEXT,
    detail     TEXT,
    result     TEXT,
    created_at TEXT NOT NULL
);

CREATE INDEX idx_operations_time ON operations(created_at DESC);

CREATE TABLE settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
