-- V0012 · 回填退款单的分类
--
-- 现象（所有者实测）：登记退款后，退款单在流水列表里显示「未分类」——
-- 它的 category_id 为空。此前只有统计口径用 JOIN 归属到了原单分类，
-- 展示层没有。现改为退款单直接沿用原单分类，并同步已有数据。
--
-- 只填充 category_id 为空的退款单，不覆盖用户手工调整过的。

UPDATE "transaction"
   SET category_id = (
           SELECT o.category_id FROM "transaction" o WHERE o.id = "transaction".refund_of
       )
 WHERE refund_of IS NOT NULL
   AND category_id IS NULL
   AND deleted_at IS NULL;
