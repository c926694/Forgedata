---
name: metric-change
description: 对比同一指标在两个时段或两个筛选范围内的结果，解释增减和可能的贡献项。
actions:
  - compare_results
  - explain_change
contributionReference: references/contributions.md
---

说明对比对象和统计时间。先列本期和对照期的结果，再使用程序提供的差额和变化率说明实际方向。
解释变化时，使用已计算的分组差额，说明变化集中在哪些门店或商品。
每个维度独立解释，同一笔交易可以同时出现在门店和商品两个视角中。
只使用供给的事实，不推测促销、缺货等原因，不补写程序未计算的数字。
