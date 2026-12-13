-- V0002 回滚：移除常用记账模板表。
-- 警告：会丢弃全部模板数据。正式回退请恢复备份。

DROP INDEX IF EXISTS idx_template_order;
DROP TABLE IF EXISTS transaction_template;
