-- V0010 · 账户分组（ADR-0010 第 1 步）
--
-- 分组只是展示与汇总维度：每个子账户仍是独立账户、独立持有余额。
-- 组内转账在分组合计里自动抵消，不需要任何特殊处理。
--
-- 示例：
--   分组「支付宝」(platform) → 支付宝余额 / 余额宝 / 花呗
--   分组「招商银行」(bank)   → 储蓄卡 0645 / 信用卡 5187

CREATE TABLE account_group (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id   INTEGER NOT NULL DEFAULT 1,
    name       TEXT    NOT NULL,
    kind       TEXT    NOT NULL CHECK (kind IN ('platform','bank','custom')),
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT    NOT NULL
);

CREATE UNIQUE INDEX idx_account_group_name ON account_group(owner_id, name);

ALTER TABLE account ADD COLUMN group_id INTEGER REFERENCES account_group(id);

CREATE INDEX idx_account_group ON account(group_id);
