-- V0016 · 导入按账户组分流
--
-- 09 文档 5.4：导入粒度从「账户」提升为「账户组」，每行按映射规则分流。
-- 未命中任何规则的记录需要去处，因此分组必须有一个默认账户。

ALTER TABLE account_group ADD COLUMN default_account_id INTEGER REFERENCES account(id);

CREATE TABLE account_map_rule (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id          INTEGER NOT NULL DEFAULT 1,
    group_id          INTEGER NOT NULL REFERENCES account_group(id) ON DELETE CASCADE,
    keyword           TEXT    NOT NULL,
    target_account_id INTEGER NOT NULL REFERENCES account(id) ON DELETE CASCADE,
    priority          INTEGER NOT NULL DEFAULT 0,
    created_at        TEXT    NOT NULL
);

CREATE INDEX idx_account_map_rule_group ON account_map_rule(group_id, priority DESC);
