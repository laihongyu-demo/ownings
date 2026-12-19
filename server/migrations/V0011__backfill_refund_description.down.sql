-- V0011 回滚：清空由本迁移回填的退款单描述。
--
-- 注意：只清空退款行的 raw_description，将其还原为「空」；
-- 不区分「原有」与「回填」，因为退款行的描述本来就该来自原支出。

UPDATE "transaction"
   SET raw_description = '',
       raw_category = ''
 WHERE refund_of IS NOT NULL;