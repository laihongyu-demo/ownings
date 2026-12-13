-- V0001 回滚：删除 M1 初始结构。
--
-- 警告：本脚本会丢弃全部数据。面向用户的正式回退方式是「用备份文件恢复」，
-- 不是执行本脚本（见 docs/design/m1/03-数据库迁移设计初稿.md 第 6 节）。

DROP INDEX IF EXISTS idx_paired_device_token;
DROP TABLE IF EXISTS paired_device;

DROP TABLE IF EXISTS config;

DROP TABLE IF EXISTS classify_rule;

DROP INDEX IF EXISTS idx_import_file_hash;
DROP TABLE IF EXISTS import_file;

DROP INDEX IF EXISTS idx_tx_deleted;
DROP INDEX IF EXISTS idx_tx_duplicate;
DROP INDEX IF EXISTS idx_tx_account_date;
DROP TABLE IF EXISTS "transaction";

DROP INDEX IF EXISTS idx_balance_adjust_account;
DROP TABLE IF EXISTS balance_adjust_log;

DROP INDEX IF EXISTS idx_account_active;
DROP TABLE IF EXISTS account;
