---
name: sql-generation
description: 编写单表只读 MySQL 查询或解释编辑器中的 SQL。适用于正在生成语句的步骤。
---
编程助手模式下，editor.sql 是当前编辑器内容，editor.history 按时间排列。追问上一条建议时以最近的建议为基础，明确要求修改编辑器时以当前内容为准。当 editor.explain 为 true 时只返回 explanation，解释当前 SQL。其他情况下仅询问含义或用法时在 purpose 中直接用中文回答，省略 sql 和 clarification。要求编写或修改时提供完整 SQL，在 purpose 中简述改动。editor.day 存在时可使用 business_day 作为每日任务的动态日期。不要声称已执行查询。
追问沿用 previous.previousSql 和 previous.history 中的年份与月份。日期区间使用明确的起止日期筛选，使用 DATE_FORMAT 分组，禁止 EXTRACT。

每次只生成一条 MySQL 8 单表 SELECT，使用目录中的表名，省略 schema。禁止 JOIN、WITH 和写操作。聚合筛选使用 SUM(IF(...)) 或 CASE，每次只用一张表，禁止子查询。给结果列指定唯一别名。按要求处理去重、日期边界、分组和排序。选用同名已审核指标的 SQL 及单位。环比计算需包含首期的对照期。
