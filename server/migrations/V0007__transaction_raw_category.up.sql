-- V0007 · 交易补充平台交易类型
--
-- 设计稿 docs/design/m1/01-适配器字段映射清单.md 里有 raw_category 字段
-- （支付宝「类型」/ 微信「交易类型」，如「转账」「微信红包」「商户消费」），
-- 但导入实现时漏掉了。补上，供流水列表展示「这笔钱是什么性质」。
--
-- 说明：已有数据该列为空，需重新导入账单才会填充（导入批次可整批撤销后重导）。

ALTER TABLE "transaction" ADD COLUMN raw_category TEXT NOT NULL DEFAULT '';
