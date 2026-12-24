-- V0019 · 位置管理（M2-03，需求 7.5.5 / 8.3 location）
--
-- 多级空间树（如 家 → 房间 → 柜 → 层），不预置数据，由所有者自行创建。
-- 字段口径（M2-03 任务包已确认）：
--   location_code：可空自由文本，统一存空串表示未设置；非空时全局唯一，不自动生成；
--   stocktake_cycle_days：NULL = 跟随全局，有值必须在 1～3650 天之间。
-- 本表不修改任何既有表；位置标签打印/扫码归 M5+，盘点周期计算与提醒归 M3。

CREATE TABLE location (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id             INTEGER NOT NULL DEFAULT 1,
    parent_id            INTEGER REFERENCES location(id),
    name                 TEXT    NOT NULL,
    note                 TEXT    NOT NULL DEFAULT '',
    location_code        TEXT    NOT NULL DEFAULT '',
    stocktake_cycle_days INTEGER CHECK (stocktake_cycle_days IS NULL
                                        OR (stocktake_cycle_days >= 1 AND stocktake_cycle_days <= 3650)),
    created_at           TEXT    NOT NULL
);

CREATE INDEX idx_location_parent ON location(parent_id);

-- 同级不允许重名；根位置 parent_id 为 NULL，共用一条部分索引无法判重，故分两条
-- （与 V0004 交易分类、V0018 物品类目的做法一致）。
CREATE UNIQUE INDEX idx_location_sibling_name
    ON location(owner_id, parent_id, name) WHERE parent_id IS NOT NULL;
CREATE UNIQUE INDEX idx_location_root_name
    ON location(owner_id, name) WHERE parent_id IS NULL;

-- 位置码允许为空（多个位置可同时未设置）；只有非空位置码参与全局唯一约束。
CREATE UNIQUE INDEX idx_location_code
    ON location(owner_id, location_code) WHERE location_code <> '';
