-- V0011 · 回填退款单的描述字段
--
-- 问题：早先 CreateRefund 只复制了 merchant，没有复制 raw_description / raw_category，
-- 导致退款单在流水里显示为商户名（「淘宝闪购」），与原始支出
-- （「肯德基宅急送…外卖订单」）看起来不是同一笔。
--
-- 新的退款会正确复制；这条迁移回填历史数据。
-- 只改 raw_description / raw_category，不动用户填写的 display_name 与 memo。

UPDATE "transaction"
   SET raw_description = COALESCE((
           SELECT o.raw_description FROM "transaction" o WHERE o.id = "transaction".refund_of
       ), ''),
       raw_category = COALESCE((
           SELECT o.raw_category FROM "transaction" o WHERE o.id = "transaction".refund_of
       ), '')
 WHERE refund_of IS NOT NULL
   AND raw_description = '';
