-- V0003 回滚：移除 external_id。
-- 注意：SQLite 的 DROP COLUMN 要求该列不被索引引用，所以先删索引再删列。

DROP INDEX IF EXISTS idx_tx_external;

ALTER TABLE "transaction" DROP COLUMN external_id;
