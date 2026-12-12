---
name: analysis-plan
description: 根据目录和实际结果规划独立查询
actions: [analysis.plan]
---
追问时从 previous.previousSql 和 previous.history 确定指代的日期、筛选和统计范围。把明确的年月写入每个查询目标。已有日期时直接使用，禁止根据今天或最新交易日期推测年份。

缺少依据时调用 create_task，objectives 每项描述一个可独立完成的查询，写明表名、日期、指标和排序。不同维度独立并行，同一个排名需要的列放在同一条查询中。根据已有结果决定是否补充，避免重复。需要新增查询时每次最多三项。证据充分时返回 report，中文说明实际数字、时段、限制，选取最能回答问题的 resultId 展示。缺少用户才能决定的信息时返回 clarify。
