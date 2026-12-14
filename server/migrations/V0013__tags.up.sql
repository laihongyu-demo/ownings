-- V0013 · 标签系统（业主 2026-12-14 提出的新增需求，见 10 号文档 3.1）
--
-- 与分类的区别：
--   分类 —— 一条交易只能有一个，参与统计与预算
--   标签 —— 一条交易可以有多个，只用于筛选，不参与任何统计口径（业主裁决）

CREATE TABLE tag (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id   INTEGER NOT NULL DEFAULT 1,
    name       TEXT    NOT NULL,
    created_at TEXT    NOT NULL
);

CREATE UNIQUE INDEX idx_tag_name ON tag(owner_id, name);

CREATE TABLE transaction_tag (
    transaction_id INTEGER NOT NULL REFERENCES "transaction"(id) ON DELETE CASCADE,
    tag_id         INTEGER NOT NULL REFERENCES tag(id) ON DELETE CASCADE,
    PRIMARY KEY (transaction_id, tag_id)
);

CREATE INDEX idx_transaction_tag ON transaction_tag(tag_id);
