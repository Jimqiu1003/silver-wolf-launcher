-- 0002_downloads_resume.sql — U5-1 断点续传所需的两条元数据 + 校验状态
--
-- 决策依据：docs/adr/ADR-008-storage.md（迁移单向、单事务、不写 down）
--           docs/U1-DATA-MODEL.md §5 待定项 5（下载续传是否记录 ETag / Last-Modified）
--
-- 0001 的 downloads 表只记「已收到多少字节」，不足以安全续传：
--
--   * etag / last_modified：续传时用 If-Range 声明「我这份前缀属于哪个版本」。
--     只发 Range 的话，服务端换了包就会把两个版本拼成一个文件，
--     最后只能靠 SHA256 拒绝——那时用户已经白等了一整次下载。
--   * verify_state：校验是四态（未校验 / 校验中 / 通过 / 不符），
--     界面契约要求它是独立字段，不能靠 last_error 的措辞反推。
--     尤其是「校验不通过」必须与「网络失败」区分开：两者的下一步动作不同
--     （重下一次 / 换个网络）。
--
-- 三列都可空，历史行无需回填：空的 verify_state 就是「从未校验」。

ALTER TABLE downloads ADD COLUMN etag TEXT;
ALTER TABLE downloads ADD COLUMN last_modified TEXT;
ALTER TABLE downloads ADD COLUMN verify_state TEXT;
