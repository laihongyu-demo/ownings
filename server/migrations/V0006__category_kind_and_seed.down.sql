-- V0006 回滚：移除 kind 列。
--
-- 注意：预置的类目**不删除**。它们此时可能已被用户使用或改名，
-- 删除会造成悬空引用（transaction.category_id 指向不存在的分类）。
-- 宁可留下一个结构更简单的表，也不丢用户数据。

DROP INDEX IF EXISTS idx_txcat_kind;

ALTER TABLE transaction_category DROP COLUMN kind;
