package query

import (
	"errors"
	"github.com/jmoiron/sqlx"
)

type MarketingSource struct {
	Description string            `json:"description"`
	Columns     map[string]string `json:"columns"`
	Date        string            `json:"date"`
}

var Marketing = map[string]MarketingSource{
	"journey_lines":      {"Complete Journey 全部交易，每个购物篮商品一行。按 SKU 比较销量增长，campaign 非空表示匹配核销。", map[string]string{"business_date": "交易日", "basket": "购物篮编号", "sku": "商品编号", "product": "商品类别", "quantity": "购买件数", "revenue": "实付金额", "discount": "优惠券折扣", "campaign": "唯一匹配的活动编号，未匹配为 NULL"}, "business_date"},
	"campaign_sales":     {"活动有效期内可用券商品交易。活动排名只统计 redeemed=1 的交易，按 campaign 分组，购物篮去重。", map[string]string{"campaign": "活动编号", "business_date": "交易日", "basket": "购物篮编号", "sku": "商品编号", "product": "商品类别", "quantity": "购买件数", "revenue": "实付金额", "redeemed": "是否匹配该活动核销"}, "business_date"},
	"campaign_audiences": {"按活动和是否收到活动分组的家庭统计。", map[string]string{"campaign": "活动编号", "received": "是否收到活动", "campaign_type": "活动类别", "starts_on": "开始日期", "ends_on": "结束日期", "households": "家庭数量", "purchasing_households": "购买家庭数", "orders": "购物篮数量", "units": "销量", "revenue": "实付金额"}, "starts_on"},
}

func (s Scope) IsMarketing() bool {
	_, ok := Marketing[s.Source]
	return s.Domain == "营销" || ok
}
func (s Scope) allows(name string) bool {
	if s.Source != "" && s.Source != name {
		return false
	}
	if _, ok := Marketing[name]; ok {
		return len(s.Stores) == 0 && s.Domain != "零售" && s.Domain != "数据开发"
	}
	if s.Domain == "营销" {
		return false
	}
	_, ok := s.Outputs[name]
	return ok || name == "retail_lines"
}
func (s Scope) bindMarketing(source MarketingSource, sql string) (string, []any, error) {
	q := "WITH " + s.Source + " AS (SELECT *"
	args := []any{}
	if s.Day != "" {
		q += ",CAST(? AS DATE) AS business_day"
		args = append(args, s.Day)
	}
	q += " FROM forgedata." + s.Source + " WHERE TRUE"
	if s.From != "" {
		q += " AND " + source.Date + ">=?"
		args = append(args, s.From)
	}
	if s.To != "" {
		q += " AND " + source.Date + "<=?"
		args = append(args, s.To)
	}
	if len(s.Filter.Values) > 0 {
		if _, ok := source.Columns[s.Filter.Field]; !ok {
			return "", nil, errors.New("活动表不包含该筛选字段")
		}
		q += " AND " + s.Filter.Field + " IN (?)"
		args = append(args, s.Filter.Values)
	}
	return sqlx.In(q+") SELECT * FROM ("+sql+") AS result LIMIT 501", args...)
}
