---
name: marketing-analysis
description: 在营销业务域编写或审核 Complete Journey 的核销活动排名、受众分析和商品销量增长查询。
---
活动排名使用 campaign_sales，按 campaign 分组，仅统计 redeemed=1 的交易。销售额取 revenue，购物篮数按 basket 去重。
同一商品跨月比较使用 journey_lines，一次按 sku 分组做条件聚合。比较当月与上月的总销量差和 campaign IS NOT NULL 的匹配销量差，匹配差额除以总销量差得到占比。正向贡献要求两项差额均为正。按匹配增量和总增长排序，展示 sku。未匹配部分可能包含无法唯一归属的交易。
受众分析使用 campaign_audiences 的 received 分组，不能根据分组差异推断因果关系。
