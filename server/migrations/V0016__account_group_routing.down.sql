-- V0016 回滚：移除导入分流规则与分组默认账户。
-- 警告：会丢弃全部映射规则；导入退回「选一个账户、全部落入」的行为。

DROP INDEX IF EXISTS idx_account_map_rule_group;
DROP TABLE IF EXISTS account_map_rule;

ALTER TABLE account_group DROP COLUMN default_account_id;