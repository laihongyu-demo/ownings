# ADR-0008：新增 `transaction_category` 表（交易分类）

- **日期**：2026-12-13
- **状态**：待所有者确认
- **相关**：需求文档 7.1.5（自动分类与统计）、8.2（`classify_rule.category_id`、`transaction.category_id`）、8.3（`category`，物品域）

## 背景（需求缺口）

需求 8.2 里有两处引用 `category_id`：

- `transaction.category_id`
- `classify_rule.category_id`

但**没有任何一张表定义交易分类从哪来**。8.3 的 `category` 表是**物品域**的：

```sql
category: id / parent_id / name / default_item_type / default_period_days /
          default_expire_warn_days / residual_ratio / default_expiry_tracking /
          suggest_create_item / created_at
```

它有 `default_item_type`、`residual_ratio`、`default_expiry_tracking` 这些**只对物品有意义**的列。
如果拿它当交易分类用，会出现两类问题：

1. 「餐饮」「交通」「工资」这些分类里塞满 `residual_ratio=0.1`、`default_item_type=consumable` 之类的无意义值；
2. 物品类目树与交易分类树被强行合并，用户改一边会污染另一边——而 6.1 页面地图里
   「分类规则」与「类目模板」本来就是两个独立入口。

## 决策

新增一张**独立的**交易分类表，删除时只做逻辑隔离，不影响物品类目：

```sql
CREATE TABLE transaction_category (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id   INTEGER NOT NULL DEFAULT 1,
    parent_id  INTEGER REFERENCES transaction_category(id),
    name       TEXT    NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT    NOT NULL
);
```

- 结构与物品 `category` 保持一致的树形（parent_id），但**不带任何物品专有字段**。
- `transaction.category_id` 与 `classify_rule.category_id` 都指向这张表。
- 预算（`budget.category_id`，8.5）在 M4 实现时同样指向这张表——预算管的是**支出分类**，不是物品类目。

## 影响

- 迁移 V0004 新增一表，可回滚，不改动既有表。
- M1 的分类任务包实现基于此表。
- 未来若要做「交易分类 ↔ 物品类目」的映射（例如按支出分类推荐物品类目），
  另加关联表，不在本表上加字段。

## 未采纳方案

| 方案 | 否掉理由 |
|---|---|
| 复用 8.3 的 `category` | 物品专有字段对交易分类全是噪音；两棵树耦合，互相污染 |
| 交易分类写死在代码里（枚举） | 需求 7.1.5 要求规则可增删改，「未分类 → 批量归类」也意味着用户要能自建分类 |
| 只存分类名字符串（无表） | 无法做分类树、无法做占比统计的分组、改名字要全表更新 |

## 待确认

请所有者确认新增此表。
