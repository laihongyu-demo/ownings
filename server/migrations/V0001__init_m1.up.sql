-- V0001 · M1 初始结构
--
-- 范围：M1 记账闭环的表。M2 的物品域、M4 的预算域不在此建立。
-- 约定见 docs/adr/ADR-0005-M1-schema统一约定.md：
--   * 时间统一 RFC3339 UTC 字符串
--   * 金额统一 INTEGER 分
--   * 每表预留 owner_id
--   * direction 为三态（income / expense / neutral）
--
-- 说明：schema_migrations 由迁移器自身创建，不在此脚本内。

CREATE TABLE account (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id        INTEGER NOT NULL DEFAULT 1,
    name            TEXT    NOT NULL,
    type            TEXT    NOT NULL CHECK (type IN
                        ('cash','debit','credit_card','alipay','wechat','investment')),
    currency        TEXT    NOT NULL DEFAULT 'CNY',
    opening_balance INTEGER NOT NULL DEFAULT 0,
    opening_date    TEXT    NOT NULL,
    is_active       INTEGER NOT NULL DEFAULT 1,
    created_at      TEXT    NOT NULL
);

CREATE INDEX idx_account_active ON account(is_active);

-- 期初修正 / 对账修正的留痕。只增不改。
CREATE TABLE balance_adjust_log (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id    INTEGER NOT NULL DEFAULT 1,
    account_id  INTEGER NOT NULL REFERENCES account(id),
    old_value   INTEGER NOT NULL,
    new_value   INTEGER NOT NULL,
    reason      TEXT    NOT NULL DEFAULT '',
    adjusted_at TEXT    NOT NULL
);

CREATE INDEX idx_balance_adjust_account ON balance_adjust_log(account_id, adjusted_at);

-- 交易流水。
-- direction 三态：neutral 不计入收支统计，也不计入余额（见 ADR-0005 第四节）。
-- raw_description 保留平台原始商品名，与用户备注 memo 分离（ADR-0004）。
CREATE TABLE "transaction" (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id           INTEGER NOT NULL DEFAULT 1,
    account_id         INTEGER NOT NULL REFERENCES account(id),
    occur_date         TEXT    NOT NULL,
    amount             INTEGER NOT NULL CHECK (amount >= 0),
    direction          TEXT    NOT NULL CHECK (direction IN ('income','expense','neutral')),
    transfer_pair_id   INTEGER REFERENCES "transaction"(id),
    refund_of          INTEGER REFERENCES "transaction"(id),
    category_id        INTEGER,
    merchant           TEXT    NOT NULL DEFAULT '',
    raw_description    TEXT    NOT NULL DEFAULT '',
    memo               TEXT    NOT NULL DEFAULT '',
    source             TEXT    NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','import')),
    source_file_id     INTEGER,
    is_recurring       INTEGER NOT NULL DEFAULT 0,
    is_capital_expense INTEGER NOT NULL DEFAULT 0,
    duplicate_of       INTEGER REFERENCES "transaction"(id),
    split_parent_id    INTEGER,
    deleted_at         TEXT,
    created_at         TEXT    NOT NULL
);

-- 余额回放与流水列表的主查询路径
CREATE INDEX idx_tx_account_date ON "transaction"(account_id, occur_date);
-- 统计口径必须过滤 duplicate_of IS NULL
CREATE INDEX idx_tx_duplicate ON "transaction"(duplicate_of);
-- 软删除过滤
CREATE INDEX idx_tx_deleted ON "transaction"(deleted_at);

-- 导入文件记录（M1 导入任务包使用，先建表）
CREATE TABLE import_file (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id    INTEGER NOT NULL DEFAULT 1,
    adapter_id  TEXT    NOT NULL,
    file_hash   TEXT    NOT NULL,
    imported_at TEXT    NOT NULL,
    row_count   INTEGER NOT NULL DEFAULT 0,
    date_from   TEXT,
    date_to     TEXT,
    revoked_at  TEXT
);

CREATE UNIQUE INDEX idx_import_file_hash ON import_file(file_hash);

-- 自动分类规则（M1 分类任务包使用）
CREATE TABLE classify_rule (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id    INTEGER NOT NULL DEFAULT 1,
    match_type  TEXT    NOT NULL CHECK (match_type IN ('merchant_contains','amount_range','account')),
    match_value TEXT    NOT NULL,
    category_id INTEGER,
    priority    INTEGER NOT NULL DEFAULT 0,
    enabled     INTEGER NOT NULL DEFAULT 1
);

-- 键值配置表
CREATE TABLE config (
    owner_id INTEGER NOT NULL DEFAULT 1,
    key      TEXT    NOT NULL,
    value    TEXT    NOT NULL,
    PRIMARY KEY (owner_id, key)
);

-- 已配对设备（QR 配对）
CREATE TABLE paired_device (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id     INTEGER NOT NULL DEFAULT 1,
    device_name  TEXT    NOT NULL,
    token_hash   TEXT    NOT NULL,
    paired_at    TEXT    NOT NULL,
    last_seen_at TEXT,
    expires_at   TEXT    NOT NULL,
    revoked_at   TEXT
);

CREATE UNIQUE INDEX idx_paired_device_token ON paired_device(token_hash);
