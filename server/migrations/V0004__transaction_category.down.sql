-- V0004 回滚：移除交易分类表。
-- 警告：会丢弃全部分类与依赖它们的分类规则（classify_rule 仍在，但其 category_id 将失效）。

DROP INDEX IF EXISTS idx_txcat_root_name;
DROP INDEX IF EXISTS idx_txcat_name;
DROP INDEX IF EXISTS idx_txcat_parent;
DROP TABLE IF EXISTS transaction_category;
