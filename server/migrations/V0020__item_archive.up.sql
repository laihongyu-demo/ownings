-- V0020 · 物品档案、草稿与照片（M2-02，需求 7.5.2 / 7.5.3 / 8.3 item、item_photo）
--
-- 本包只建立档案核心字段；库存计数/批次（M2-04/05）、估值（M2-08）、
-- 软删除（M2-15）等列留给各自任务包迁移补充。
--
-- 草稿不写入 status：草稿 = 尚无任何 item_photo 的派生状态（需求 7.5.3）。
-- 资产类 status 手动维护；消耗品 status 留空串，后续由库存计数派生（M2-04）。
-- residual_ratio_override 为 NULL 表示沿用类目 ρ，0 是合法的归零折旧覆盖值。
-- item_photo.file_path 存相对数据目录的路径（C1），缩略图按命名约定派生，不落库。

CREATE TABLE item (
    id                     INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id               INTEGER NOT NULL DEFAULT 1,
    name                   TEXT    NOT NULL,
    alias                  TEXT    NOT NULL DEFAULT '',
    name_source            TEXT    NOT NULL CHECK (name_source IN ('platform','product_label','template','manual')),
    category_id            INTEGER NOT NULL REFERENCES category(id),
    item_type              TEXT    NOT NULL CHECK (item_type IN ('asset','consumable')),
    status                 TEXT    NOT NULL DEFAULT '' CHECK (
                                       (item_type = 'asset' AND status IN ('in_use','idle','discarded','sold'))
                                       OR (item_type = 'consumable' AND status = '')
                                   ),
    brand                  TEXT    NOT NULL DEFAULT '',
    model                  TEXT    NOT NULL DEFAULT '',
    spec                   TEXT    NOT NULL DEFAULT '',
    barcode                TEXT    NOT NULL DEFAULT '',
    barcode_type           TEXT    NOT NULL DEFAULT '' CHECK (barcode_type IN ('','manufacturer','internal')),
    purchase_date          TEXT    NOT NULL DEFAULT '',
    purchase_price         INTEGER CHECK (purchase_price IS NULL OR purchase_price >= 0),
    source                 TEXT    NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','order_import','mobile_capture')),
    location_id            INTEGER REFERENCES location(id),
    expected_period_days   INTEGER CHECK (expected_period_days IS NULL OR expected_period_days > 0),
    start_use_date         TEXT    NOT NULL DEFAULT '',
    expiry_tracking        INTEGER NOT NULL DEFAULT 0 CHECK (expiry_tracking IN (0,1)),
    expire_date            TEXT    NOT NULL DEFAULT '',
    residual_ratio_override REAL   CHECK (residual_ratio_override IS NULL
                                          OR (residual_ratio_override >= 0 AND residual_ratio_override <= 1)),
    created_at             TEXT    NOT NULL,
    updated_at             TEXT    NOT NULL
);

CREATE INDEX idx_item_category ON item(category_id);
CREATE INDEX idx_item_location ON item(location_id);

CREATE TABLE item_photo (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id    INTEGER NOT NULL DEFAULT 1,
    item_id     INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
    file_path   TEXT    NOT NULL,
    is_main     INTEGER NOT NULL DEFAULT 0 CHECK (is_main IN (0,1)),
    sort_order  INTEGER NOT NULL DEFAULT 0,
    uploaded_at TEXT    NOT NULL
);

CREATE INDEX idx_item_photo_item ON item_photo(item_id, sort_order, id);
-- 每个物品至多一张主图；删除主图时由 Store 在事务内提升下一张。
CREATE UNIQUE INDEX idx_item_photo_main ON item_photo(item_id) WHERE is_main = 1;
CREATE UNIQUE INDEX idx_item_photo_path ON item_photo(file_path);
