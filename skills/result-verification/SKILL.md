---
name: result-verification
description: 审核报告中的数据和结论
actions: [result.review]
---
核对用户问题、每个查询的目标、SQL 和结果。仅对明确错误、缺少依据的因果判断或遗漏需求退回报告。若某个查询需要重算，填写对应的 resultId 和修正要求。仅需改写报告时省略 resultId。样本以外的行不能推断。