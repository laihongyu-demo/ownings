# ADR-0006：新增 `transaction_template` 表（补需求缺口）

- **日期**：2026-12-13
- **状态**：已采纳（所有者确认 2026-12-13）
- **相关**：需求文档 7.1.2（手动记账）、8.2（交易域字段字典）

## 背景（需求缺口）

需求 7.1.2 明确要求手动记账提供**常用模板**：

> 常用模板；周期性交易标记（`is_recurring`，供成本预估的固定支出识别）；移动端提供轻量表单。

但需求 8.2 的交易域字段字典里**没有与之对应的表**——`transaction` 表只有交易本身，
没有存放模板结构的地方。这是一处需求侧的字段缺口，按 12.6① 上报。

## 决策

新增一张表（不改动任何既有表）：

```sql
CREATE TABLE transaction_template (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id    INTEGER NOT NULL DEFAULT 1,
    name        TEXT    NOT NULL,              -- 模板名，如「早餐」「房租」
    amount      INTEGER NOT NULL DEFAULT 0,    -- 分；0 表示每次手填
    direction   TEXT    NOT NULL CHECK (direction IN ('income','expense')),
    account_id  INTEGER REFERENCES account(id),-- 可空=每次选
    category_id INTEGER,
    merchant    TEXT    NOT NULL DEFAULT '',
    memo        TEXT    NOT NULL DEFAULT '',
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT    NOT NULL
);
```

## 设计取舍

| 决策点 | 选择 | 理由 |
|---|---|---|
| 模板存哪些字段 | 记账表单的字段子集 | 其余字段（如日期）每次都不同，不该固化 |
| `amount` 是否必填 | 允许 0，表示「每次手填」 | 「房租 2500」适合固化，「早餐」每天金额不同 |
| `direction` 是否允许 `neutral` | **不允许** | 中性交易来自账单导入，不存在「手动快速记一笔中性交易」的场景 |
| `account_id` 是否必填 | 可空 | 同一模板可能从不同账户付（现金/微信） |
| 是否保存 `is_recurring` | 不保存 | 周期性是交易属性，不是模板属性；模板本身可被反复使用 |

## 影响

- `V0002` 迁移新增一表，可回滚。
- 不修改 `transaction` 表，既有数据与接口零影响。
- 若所有者否决该表，替代方案是「模板即前端本地存储」——但会丢失跨设备一致性，且导出备份时不包含模板。

## 待确认

请所有者确认是否接受新增此表。若不接受，我会改为前端本地存储并记录该限制。
