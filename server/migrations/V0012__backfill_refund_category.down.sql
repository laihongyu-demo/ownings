-- V0012 回滚：清空退款单的分类（还原为本迁移之前的状态）。

UPDATE "transaction"
   SET category_id = NULL
 WHERE refund_of IS NOT NULL;