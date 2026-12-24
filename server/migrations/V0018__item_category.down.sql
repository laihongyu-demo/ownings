-- V0018 回滚：删除物品类目表。
--
-- 说明：回滚会删除升级后新增的类目（含所有者自建类目与修改过的模板）。
-- 升级前迁移器会自动备份到 data/backup/；真实库正式回退以恢复该备份为准。

DROP INDEX IF EXISTS idx_item_category_sibling_name;
DROP INDEX IF EXISTS idx_item_category_root_name;
DROP INDEX IF EXISTS idx_item_category_parent;
DROP TABLE IF EXISTS category;
