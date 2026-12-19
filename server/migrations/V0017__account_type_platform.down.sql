-- V0017 回滚：恢复旧版 CHECK（含 alipay / wechat），把 platform 统一还原为 alipay。
--
-- 有损：无法区分原本是 alipay 还是 wechat 的账户（见 ADR-0011）。
-- 同样需要重建表，因为 CHECK 约束不能直接修改。
-- 注意：此时 V0010~V0016 的列仍然存在，重建时必须保留，后续回滚会逐列删除。

CREATE TABLE account_old (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id        INTEGER NOT NULL DEFAULT 1,
    name            TEXT    NOT NULL,
    type            TEXT    NOT NULL CHECK (type IN ('cash','debit','credit_card','alipay','wechat','investment')),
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

INSERT INTO account_old (id, owner_id, name, type, currency, opening_balance, opening_date,
                         is_active, created_at, description, group_id, billing_day, due_day, balance_mode)
SELECT id, owner_id, name,
       CASE type WHEN 'platform' THEN 'alipay' ELSE type END,
       currency, opening_balance, opening_date, is_active, created_at,
       description, group_id, billing_day, due_day, balance_mode
  FROM account;

DROP TABLE account;
ALTER TABLE account_old RENAME TO account;

CREATE INDEX idx_account_active ON account(is_active);
CREATE INDEX idx_account_group ON account(group_id);
