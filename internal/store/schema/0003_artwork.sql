-- 0003_artwork.sql — 游戏素材元数据（0.9.5 P3 新领域）
--
-- 决策依据：docs/0.9.5/UPDATED-0.9.5-IMPLEMENTATION-PLAN.md §素材
--           任务书 §2（内置 + 用户上传可替换；元数据入库、文件落 %AppData%）
--
-- 只存**元数据与路径**，不存图片本体：
--   * 2 MiB 上限的图片塞进 SQLite 会让备份膨胀，WAL 写入放大也很明显；
--     图片放 artwork\ 目录，备份按目录单独复制。
--   * 库只回答「这个游戏这一类素材有没有用户覆盖」，
--     真正的图像由 internal/artwork 从磁盘读。
--
-- path 可空：source = builtin 时没有文件。内置图是运行时生成的 SVG 占位图，
-- **不落盘**——一旦落盘，就会有人把它当成可分发的美术资源打包出去。
--
-- UNIQUE(game_id, kind)：一个游戏的一类素材只留一条「当前生效」的记录。
-- 不保留历史版本：换图就是替换，要回到默认走 Reset（删文件 + 删行）。
--
-- 外键到 games(id)：素材属于某个已登记的游戏，游戏被删时级联清理；
-- 因此写素材前必须确保 games 里已有该行（见 internal/app/profiles.go 的做法）。

CREATE TABLE artwork (
    id         TEXT PRIMARY KEY,
    game_id    TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    path       TEXT,
    source     TEXT,
    updated_at TEXT,
    UNIQUE (game_id, kind)
);
