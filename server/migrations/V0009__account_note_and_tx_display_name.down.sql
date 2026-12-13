-- V0009 回滚：移除账户描述与交易自定义名称。
-- 注意：会丢弃用户填写的账户描述与自定义名称。

ALTER TABLE "transaction" DROP COLUMN display_name;

ALTER TABLE account DROP COLUMN description;