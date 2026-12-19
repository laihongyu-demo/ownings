-- V0007 回滚：移除平台交易类型列。
-- 注意：SQLite 的 DROP COLUMN 不支持删除被索引或约束引用的列，本列两者都不涉及。

ALTER TABLE "transaction" DROP COLUMN raw_category;