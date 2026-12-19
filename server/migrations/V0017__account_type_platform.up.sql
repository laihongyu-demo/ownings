-- V0017 · 账户类型合并：支付宝 + 微信 → 平台账户（ADR-0011）
--
-- V0001 的 account.type 上有 CHECK 约束，SQLite 不能直接改 CHECK，
-- 只能建新表、拷贝、删旧表、改名（迁移器已在这类重建期间关闭外键并做完整性检查）。
--
-- 回滚有损：down 只能统一还原为 alipay，无法恢复哪些原本是 wechat。

CREATE TABLE account_new (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id        INTEGER NOT NULL DEFAULT 1,
    name            TEXT    NOT NULL,
    type            TEXT    NOT NULL CHECK (type IN ('cash','debit','credit_card','platform','investment')),
    currency        TEXT    NOT NULL DEFAULT 'CNY',
    opening_balance INTEGER NOT NULL DEFAULT 0,
    opening_date    TEXT    NOT NULL,
    is_active       INTEGER NOT NULL DEFAULT 1,
    created_at      TEXT    NOT NULL,
    description     TEXT    NOT NULL DEFAULT '',
    group_id        INTEGER REFERENCES account_group(id),
    billing_day     INTEGER,
    due_day         INTEGER,
    balance_mode    TEXT    NOT NULL DEFAULT 'ledger' CHECK (balance_mode IN ('ledger','snapshot'))
);

INSERT INTO account_new (id, owner_id, name, type, currency, opening_balance, opening_date,
                         is_active, created_at, description, group_id, billing_day, due_day, balance_mode)
SELECT id, owner_id, name,
       CASE type WHEN 'alipay' THEN 'platform' WHEN 'wechat' THEN 'platform' ELSE type END,
       currency, opening_balance, opening_date, is_active, created_at,
       description, group_id, billing_day, due_day, balance_mode
  FROM account;

DROP TABLE account;
ALTER TABLE account_new RENAME TO account;

CREATE INDEX idx_account_active ON account(is_active);
CREATE INDEX idx_account_group ON account(group_id);
