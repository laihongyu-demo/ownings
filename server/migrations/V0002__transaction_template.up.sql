-- V0002 · 常用记账模板（ADR-0006：补需求 7.1.2「常用模板」的字段缺口）
--
-- 只新增一张表，不触碰既有表。

CREATE TABLE transaction_template (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id    INTEGER NOT NULL DEFAULT 1,
    name        TEXT    NOT NULL,
    amount      INTEGER NOT NULL DEFAULT 0 CHECK (amount >= 0),
    direction   TEXT    NOT NULL CHECK (direction IN ('income','expense')),
    account_id  INTEGER REFERENCES account(id),
    category_id INTEGER,
    merchant    TEXT    NOT NULL DEFAULT '',
    memo        TEXT    NOT NULL DEFAULT '',
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT    NOT NULL
);

CREATE INDEX idx_template_order ON transaction_template(sort_order, id);
