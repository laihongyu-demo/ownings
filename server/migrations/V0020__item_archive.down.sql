-- V0020 回滚：删除物品照片与物品档案表（先子表后主表）。
--
-- 说明：回滚会丢弃升级后创建的全部物品、照片记录及其档案字段。
-- data/uploads 下已写入的图片文件不会被迁移自动删除，会成为孤儿文件；
-- 正式回退以恢复升级前自动备份为准，并手动清理对应的 uploads 目录。

DROP INDEX IF EXISTS idx_item_photo_path;
DROP INDEX IF EXISTS idx_item_photo_main;
DROP INDEX IF EXISTS idx_item_photo_item;
DROP TABLE IF EXISTS item_photo;

DROP INDEX IF EXISTS idx_item_location;
DROP INDEX IF EXISTS idx_item_category;
DROP TABLE IF EXISTS item;
