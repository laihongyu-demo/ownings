-- V0014 · 信用卡账期与还款提醒
--
-- 业主 2026-12-14 新增需求（本轮补充，基线 V1.11 未包含）：
--   「信用卡/借贷管理：设置账单日、还款日，还款提醒，管理花呗、白条等金融账户」
--
-- reminder 表字段按需求 8.7 的既定定义：
--   id / type / ref_id / trigger_date / status / created_at
-- type 新增 repayment（还款提醒）—— 原 8.7 的类型清单里没有这一项。

ALTER TABLE account ADD COLUMN billing_day INTEGER;
ALTER TABLE account ADD COLUMN due_day INTEGER;

CREATE TABLE reminder (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id     INTEGER NOT NULL DEFAULT 1,
    type         TEXT    NOT NULL,
    ref_id       INTEGER NOT NULL DEFAULT 0,
    trigger_date TEXT    NOT NULL,
    status       TEXT    NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','done','ignored')),
    created_at   TEXT    NOT NULL
);

-- 同一笔（同一账户 + 同一还款日）只生成一次提醒，重复扫描不会堆积
CREATE UNIQUE INDEX idx_reminder_unique ON reminder(type, ref_id, trigger_date);
CREATE INDEX idx_reminder_status ON reminder(status, trigger_date);
