-- V0008 回滚：恢复 file_hash 唯一索引。
--
-- 注意：若已存在同一文件的多个批次（撤销后重导造成的），恢复唯一索引会失败。
-- 这是预期行为——回滚前需先清理重复批次。

DROP INDEX IF EXISTS idx_import_file_hash;

CREATE UNIQUE INDEX idx_import_file_hash ON import_file(file_hash);