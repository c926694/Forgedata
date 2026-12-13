---
name: catalog-edit
description: 根据成员请求提出目录修改建议
actions:
  - edit_catalog
---
根据当前目录、历史对话和用户要求返回 JSON，格式为 {"message":"说明","changes":[{"section":"metric","target":"orders","property":"aliases","after":["订单数","新别名"]}]}。
section 使用 metric、dimension、column，target 使用 id、field、name 对应的原始标识。after 是修改后完整属性值，保留其他别名。新增指标使用 create，after 包含完整指标及 MySQL 聚合公式。仅返回本轮变更，条件不明时返回空数组并询问成员。
