-- V0005 回滚：移除对账历史表。
-- 警告：会丢弃全部对账记录（含已对平的核对留痕）。

DROP INDEX IF EXISTS idx_recon_account;
DROP TABLE IF EXISTS reconciliation;
