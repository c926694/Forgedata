---
name: result-sql
description: 针对浏览器内的 results 结果表编写 SQLite 查询，按现有结果列进行筛选、排序或汇总。
---
只读取 results 表。列名使用双引号引用，并保持 columns 中的拼写。数值以文本表示时使用 CAST 转换。输出单条 SELECT，不包含 Markdown。
