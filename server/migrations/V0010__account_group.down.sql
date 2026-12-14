-- V0010 回滚：移除账户分组。
--
-- 注意：组信息会丢失，但账户本身与全部流水保留（只删 group_id 关联）。
-- SQLite 的 DROP COLUMN 不支持删除被索引引用的列，所以先删索引。

DROP INDEX IF EXISTS idx_account_group;

ALTER TABLE account DROP COLUMN group_id;

DROP INDEX IF EXISTS idx_account_group_name;
DROP TABLE IF EXISTS account_group;