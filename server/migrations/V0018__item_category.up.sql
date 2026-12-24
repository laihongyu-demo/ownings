-- V0018 · 物品类目树与模板（M2-01，需求 7.5.1 / 8.3 category）
--
-- 与交易分类表 transaction_category 相互独立（ADR-0008）：
-- 这里的模板字段只对物品建档有意义。
--
-- 可空字段的语义：
--   default_period_days / default_expire_warn_days：NULL = 未设置，有值时为正整数；
--   residual_ratio：NULL = 未设置（M2-08 估值时回落通用 10%），0 是合法值（归零折旧）。
-- 预置类目只写入需求明确的默认值：资产类的 ρ 与消耗品的效期跟踪开关；
-- 预期周期、临期天数留空，由所有者在「物品 → 类目模板」中填写。

CREATE TABLE category (
    id                      INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id                INTEGER NOT NULL DEFAULT 1,
    parent_id               INTEGER REFERENCES category(id),
    name                    TEXT    NOT NULL,
    default_item_type       TEXT    NOT NULL CHECK (default_item_type IN ('asset','consumable')),
    default_period_days     INTEGER CHECK (default_period_days IS NULL OR default_period_days > 0),
    default_expire_warn_days INTEGER CHECK (default_expire_warn_days IS NULL OR default_expire_warn_days > 0),
    residual_ratio          REAL    CHECK (residual_ratio IS NULL OR (residual_ratio >= 0 AND residual_ratio <= 1)),
    default_expiry_tracking INTEGER NOT NULL DEFAULT 0 CHECK (default_expiry_tracking IN (0,1)),
    suggest_create_item     INTEGER NOT NULL DEFAULT 0 CHECK (suggest_create_item IN (0,1)),
    created_at              TEXT    NOT NULL
);

CREATE INDEX idx_item_category_parent ON category(parent_id);

-- 同级不允许重名；根类目的 parent_id 为 NULL，SQLite 唯一索引里 NULL 互不相等，
-- 因此根类目另用一条部分唯一索引（与 V0004 的 transaction_category 做法一致）。
CREATE UNIQUE INDEX idx_item_category_sibling_name
    ON category(owner_id, parent_id, name) WHERE parent_id IS NOT NULL;
CREATE UNIQUE INDEX idx_item_category_root_name
    ON category(owner_id, name) WHERE parent_id IS NULL;

INSERT INTO category
    (owner_id, parent_id, name, default_item_type, default_period_days,
     default_expire_warn_days, residual_ratio, default_expiry_tracking,
     suggest_create_item, created_at)
VALUES
    (1, NULL, '电子/数码', 'asset',      NULL, NULL, 0.20, 0, 0, '2026-12-24T00:00:00Z'),
    (1, NULL, '服装/鞋',   'asset',      NULL, NULL, 0.05, 0, 0, '2026-12-24T00:00:00Z'),
    (1, NULL, '家具/大件', 'asset',      NULL, NULL, 0.30, 0, 0, '2026-12-24T00:00:00Z'),
    (1, NULL, '食品',      'consumable', NULL, NULL, NULL, 1, 0, '2026-12-24T00:00:00Z'),
    (1, NULL, '生鲜',      'consumable', NULL, NULL, NULL, 1, 0, '2026-12-24T00:00:00Z'),
    (1, NULL, '药品',      'consumable', NULL, NULL, NULL, 1, 0, '2026-12-24T00:00:00Z'),
    (1, NULL, '化妆品',    'consumable', NULL, NULL, NULL, 1, 0, '2026-12-24T00:00:00Z'),
    (1, NULL, '纸品',      'consumable', NULL, NULL, NULL, 0, 0, '2026-12-24T00:00:00Z'),
    (1, NULL, '清洁剂',    'consumable', NULL, NULL, NULL, 0, 0, '2026-12-24T00:00:00Z');
