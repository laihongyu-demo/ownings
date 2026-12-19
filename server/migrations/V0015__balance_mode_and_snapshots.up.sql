-- V0015 · 账户余额模式与结余快照（基金等无明细账户）
--
-- 业主 2026-12-14 需求：
--   「基金账户考虑到收益无法导出账单，可只记入账，持有收益从定期更新结余而计算得出」
--   裁决：基金账户只计入账（导出账单里有转入记录）。
--
-- ledger   —— 余额 = 期初 + 流水净额（现有行为，默认）
-- snapshot —— 余额 = 最近一次快照 + 快照日之后的流水净额；
--             收益 = 本次快照 − 上次快照 − 期间净流入

ALTER TABLE account ADD COLUMN balance_mode TEXT NOT NULL DEFAULT 'ledger'
    CHECK (balance_mode IN ('ledger','snapshot'));

CREATE TABLE account_snapshot (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id      INTEGER NOT NULL DEFAULT 1,
    account_id    INTEGER NOT NULL REFERENCES account(id) ON DELETE CASCADE,
    snapshot_date TEXT    NOT NULL,
    balance       INTEGER NOT NULL,
    note          TEXT    NOT NULL DEFAULT '',
    created_at    TEXT    NOT NULL
);

CREATE UNIQUE INDEX idx_account_snapshot ON account_snapshot(account_id, snapshot_date);
