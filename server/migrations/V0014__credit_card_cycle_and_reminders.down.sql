-- V0014 回滚：移除账期字段与提醒表。
-- 注意：会丢弃所有提醒记录（包括其他类型将来可能写入的）。

DROP INDEX IF EXISTS idx_reminder_status;
DROP INDEX IF EXISTS idx_reminder_unique;
DROP TABLE IF EXISTS reminder;

ALTER TABLE account DROP COLUMN due_day;
ALTER TABLE account DROP COLUMN billing_day;