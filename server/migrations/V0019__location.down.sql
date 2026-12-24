-- V0019 回滚：删除位置表。
--
-- 说明：回滚会删除升级后新建的全部位置（含父子层级、备注、位置码、盘点周期）。
-- 升级前迁移器会自动备份到 data/backup/；真实库正式回退以恢复该备份为准。

DROP INDEX IF EXISTS idx_location_code;
DROP INDEX IF EXISTS idx_location_sibling_name;
DROP INDEX IF EXISTS idx_location_root_name;
DROP INDEX IF EXISTS idx_location_parent;
DROP TABLE IF EXISTS location;
