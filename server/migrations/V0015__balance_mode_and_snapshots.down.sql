-- V0015 回滚：移除余额模式与快照表。
-- 警告：会丢弃所有结余快照；相关账户退回按流水推算余额。

DROP INDEX IF EXISTS idx_account_snapshot;
DROP TABLE IF EXISTS account_snapshot;

ALTER TABLE account DROP COLUMN balance_mode;