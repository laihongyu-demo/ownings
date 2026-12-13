# ADR-0009：新增 `reconciliation` 表（对账历史）

- **日期**：2026-12-13
- **状态**：待所有者确认
- **相关**：需求文档 7.1.6（账户对账）、7.20（审计留痕汇总）、8.1（账户域）

## 背景（需求缺口）

需求 7.1.6 要求：

> 对账历史列表（时间/外部值/差额），不做自动定时（纯手动触发，个人场景够用）。

需求 7.20 的「审计留痕汇总」也明确列出「**对账历史**」必须留痕、不可物理抹除。

但 8.1 的账户域只有两张表：`account` 与 `balance_adjust_log`。后者记录的是
**期初余额的修正**（old_value / new_value），无法表达「某日拿外部真实余额比对，
系统算出多少、差多少」这件事——一次对账可以**没有差额**（对平），此时根本不会产生修正记录。

**对平的对账也必须留痕**，否则用户无法回答「我上次核对是什么时候、当时对不对」。

## 决策

新增一张表：

```sql
CREATE TABLE reconciliation (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_id          INTEGER NOT NULL DEFAULT 1,
    account_id        INTEGER NOT NULL REFERENCES account(id),
    checked_at        TEXT    NOT NULL,   -- 执行对账的时间
    as_of_date        TEXT    NOT NULL,   -- 比对的是哪一天的余额
    external_balance  INTEGER NOT NULL,   -- 用户输入的外部真实余额（分）
    system_balance    INTEGER NOT NULL,   -- 系统算出的余额（分）
    difference        INTEGER NOT NULL,   -- 外部 − 系统（分）
    status            TEXT    NOT NULL CHECK (status IN ('matched','mismatch')),
    resolved_at       TEXT,               -- 差额被修正的时间
    note              TEXT    NOT NULL DEFAULT ''
);
```

### 与 `balance_adjust_log` 的分工

| 表 | 记什么 |
|---|---|
| `reconciliation` | **一次核对行为**本身：何时、比哪天、外部值、系统值、差额 |
| `balance_adjust_log` | **一次余额修正**：改前值、改后值、原因 |

对账差额为 0 时只写 `reconciliation`；差额非 0 且用户执行「强制修正」时，
**两张表都写**——`reconciliation.resolved_at` 标记已处理，`balance_adjust_log` 留下金额变更证据。

## 强制修正的语义

修正的实现是**把账户期初余额加上差额**，使系统余额对齐外部余额：

```
new_opening = old_opening + difference
```

理由：差额的来源未知（可能漏记、重记、未导入），要求用户逐笔补记的成本极高。
调整期初是账务上最常见的「盘盈盘亏」处理方式，且它只动一个数、可追溯、可撤销（再调一次）。

`balance_adjust_log` 里记录的 `old_value` / `new_value` 是**账户余额**（系统值 → 外部值），
而不是期初值——这样日志读起来是「余额从 1234.56 修正为 1200.00」，符合人的直觉。

## 影响

- 迁移 V0005 新增一表，可回滚。
- 对账任务包（7.1.6）可用；后续若给对账加「自动定时」，只需在 `checked_at` 上加来源字段，
  不必改结构（当前按需求「不做自动定时」）。
- 需求 7.20 的「对账历史不可物理抹除」通过只增不改 + 撤销记录实现，本次不引入软删除。

## 未采纳方案

| 方案 | 否掉理由 |
|---|---|
| 只写 `balance_adjust_log` | 对平的对账不产生修正，历史会缺失；也表达不了「外部值/系统值」 |
| 存进通用 `config` 键值 | 无结构、无法按账户查询、无法排序分页 |
| 加在 `account` 表上（last_reconciled_at 等） | 只能存「最后一次」，满足不了「历史列表」 |
