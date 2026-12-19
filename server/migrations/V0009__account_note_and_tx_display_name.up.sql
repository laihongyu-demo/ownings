-- V0009 · 账户描述 + 交易自定义名称
--
-- 两处来自实际使用的缺口：
--   1. 账户只能建不能改，且没有描述位置（「招商银行（0645）」这种只能塞在名字里）
--   2. 部分导入的明细没有商品名（如转账行），流水列表只能显示商户，
--      用户无法给它起一个有意义的名字。
--
-- display_name 与 raw_description 分开：后者是平台原文，重导时会被覆盖；
-- 前者是用户给的，重导也不会丢（复活逻辑不刷新 display_name）。

ALTER TABLE account ADD COLUMN description TEXT NOT NULL DEFAULT '';

ALTER TABLE "transaction" ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
