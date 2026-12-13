-- V0004 · 交易分类表（ADR-0008：补需求 7.1.5 的分类表缺口）
--
-- 与 8.3 的物品类目（category）刻意分开：物品类目带 ρ / 效期 / 物品类型等
-- 只对物品有意义的字段，交易分类只需要树形结构与名称。

CREATE TABLE transaction_category (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id   INTEGER NOT NULL DEFAULT 1,
    parent_id  INTEGER REFERENCES transaction_category(id),
    name       TEXT    NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT    NOT NULL
);

CREATE INDEX idx_txcat_parent ON transaction_category(parent_id, sort_order);

-- 同级不允许重名。注意 SQLite 的唯一索引里 NULL 互不相等，
-- 因此根分类（parent_id IS NULL）需要单独一条部分索引，否则可以建出
-- 两个同名的顶级分类。
CREATE UNIQUE INDEX idx_txcat_name ON transaction_category(owner_id, parent_id, name)
    WHERE parent_id IS NOT NULL;
CREATE UNIQUE INDEX idx_txcat_root_name ON transaction_category(owner_id, name)
    WHERE parent_id IS NULL;
