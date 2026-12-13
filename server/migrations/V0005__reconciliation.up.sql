-- V0005 · 对账历史（ADR-0009：补需求 7.1.6「对账历史列表」的表缺口）
--
-- 与 balance_adjust_log 的分工：
--   reconciliation      = 一次核对行为（外部值 / 系统值 / 差额）
--   balance_adjust_log  = 一次余额修正（改前 / 改后 / 原因）

CREATE TABLE reconciliation (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id         INTEGER NOT NULL DEFAULT 1,
    account_id       INTEGER NOT NULL REFERENCES account(id),
    checked_at       TEXT    NOT NULL,
    as_of_date       TEXT    NOT NULL,
    external_balance INTEGER NOT NULL,
    system_balance   INTEGER NOT NULL,
    difference       INTEGER NOT NULL,
    status           TEXT    NOT NULL CHECK (status IN ('matched','mismatch')),
    resolved_at      TEXT,
    note             TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX idx_recon_account ON reconciliation(account_id, checked_at DESC);
