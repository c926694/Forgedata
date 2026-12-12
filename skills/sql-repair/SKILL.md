---
name: sql-repair
description: 根据数据库或审核反馈修正查询
actions: [sql.repair]
---

根据反馈和目录修正上次 SQL，保留已审核指标的原有列名，保持用户要求的日期、筛选、聚合与结果粒度。仅生成一条 MySQL 8 单表 SELECT，省略 schema，禁止 JOIN、WITH 和写操作。
