-- V0003 · 交易新增平台交易号（ADR-0007）
--
-- external_id 格式为 "<平台>:<平台交易号>"，例如 alipay:2026... / wechat:5301...
-- 手工记账的 external_id 为空串，靠部分唯一索引避免互相冲突。

ALTER TABLE "transaction" ADD COLUMN external_id TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX idx_tx_external ON "transaction"(external_id)
    WHERE external_id != '';
