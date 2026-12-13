-- V0006 · 交易分类补充「收支类型」并预置一套通用类目
--
-- 背景：分类最初只有名称与层级，但「餐饮」是支出类、「工资」是收入类，
-- 混在一张清单里用户无法选择。补 kind 列区分。
--
-- 预置类目用 INSERT OR IGNORE：已有同名分类时跳过，不会覆盖用户的修改。
-- 用户后续可自行增删，不强制。

ALTER TABLE transaction_category ADD COLUMN kind TEXT NOT NULL DEFAULT 'expense'
    CHECK (kind IN ('expense','income'));

CREATE INDEX idx_txcat_kind ON transaction_category(kind, sort_order);

-- 支出类
INSERT OR IGNORE INTO transaction_category (owner_id, parent_id, name, kind, sort_order, created_at) VALUES
    (1, NULL, '餐饮',   'expense', 10, '2026-12-13T00:00:00Z'),
    (1, NULL, '交通',   'expense', 20, '2026-12-13T00:00:00Z'),
    (1, NULL, '购物',   'expense', 30, '2026-12-13T00:00:00Z'),
    (1, NULL, '居住',   'expense', 40, '2026-12-13T00:00:00Z'),
    (1, NULL, '娱乐',   'expense', 50, '2026-12-13T00:00:00Z'),
    (1, NULL, '医疗',   'expense', 60, '2026-12-13T00:00:00Z'),
    (1, NULL, '教育',   'expense', 70, '2026-12-13T00:00:00Z'),
    (1, NULL, '数码',   'expense', 80, '2026-12-13T00:00:00Z'),
    (1, NULL, '人情',   'expense', 90, '2026-12-13T00:00:00Z'),
    (1, NULL, '其他',   'expense', 99, '2026-12-13T00:00:00Z');

-- 收入类
INSERT OR IGNORE INTO transaction_category (owner_id, parent_id, name, kind, sort_order, created_at) VALUES
    (1, NULL, '工资',     'income', 10, '2026-12-13T00:00:00Z'),
    (1, NULL, '理财收益', 'income', 20, '2026-12-13T00:00:00Z'),
    (1, NULL, '红包',     'income', 30, '2026-12-13T00:00:00Z'),
    (1, NULL, '其他收入', 'income', 99, '2026-12-13T00:00:00Z');
