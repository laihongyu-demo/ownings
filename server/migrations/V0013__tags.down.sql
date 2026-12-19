-- V0013 回滚：移除标签系统。
-- 警告：会丢弃全部标签及其与交易的关联。

DROP INDEX IF EXISTS idx_transaction_tag;
DROP TABLE IF EXISTS transaction_tag;
DROP INDEX IF EXISTS idx_tag_name;
DROP TABLE IF EXISTS tag;