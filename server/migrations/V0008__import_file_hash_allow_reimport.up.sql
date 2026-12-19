-- V0008 · 允许同一文件在撤销后重新导入
--
-- 原本 import_file.file_hash 上有唯一索引，导致：
--   撤销批次后想重新导入同一份文件 → 撞唯一索引，永远导不回来。
-- 而「撤销」这个功能的意义就是"导错了可以撤掉重来"，锁死哈希让它失去意义。
--
-- 改为普通索引，由应用层保证：**存在未撤销的同哈希批次时才拒绝**。
-- 这样既保留"整文件防重导"，又允许撤销后重导。

DROP INDEX IF EXISTS idx_import_file_hash;

CREATE INDEX idx_import_file_hash ON import_file(file_hash);
