package query

type Metric struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Formula     string   `json:"formula"`
	Version     int      `json:"version"`
	Aliases     []string `json:"aliases"`
	Dimensions  []string `json:"dimensions"`
}

var Columns = map[string]string{"order_id": "订单号", "country": "国家或地区", "store": "门店", "product": "商品名称", "sku": "商品编码", "channel": "渠道", "quantity": "销售件数，负数表示退货", "unit_price": "单价", "occurred_on": "交易日期"}
var Dimensions = []string{"country", "store", "sku", "product", "channel", "occurred_on"}

const gross = "COALESCE(SUM(IF(quantity>0,quantity*unit_price,0)),0)"
const refund = "COALESCE(SUM(IF(quantity<0,-quantity*unit_price,0)),0)"
const orders = "COUNT(DISTINCT IF(quantity>0,order_id,NULL))"

var Metrics = []Metric{
	{"units", "销量", "正向销售件数", "COALESCE(SUM(IF(quantity>0,quantity,0)),0)", 1, []string{"销售件数"}, Dimensions},
	{"orders", "订单量", "正向订单去重计数", orders, 1, []string{"订单数"}, Dimensions},
	{"gross_sales", "销售额", "正向交易金额", gross, 1, []string{"销售金额"}, Dimensions},
	{"refund_amount", "退款金额", "负数交易对应的退款金额", refund, 1, []string{"退货金额"}, Dimensions},
	{"net_sales", "净销售额", "销售额扣除退款", "COALESCE(SUM(quantity*unit_price),0)", 1, []string{"净收入"}, Dimensions},
	{"refund_rate", "金额退款率", "退款金额除以销售额，单位为百分比", "ROUND(100*" + refund + "/NULLIF(" + gross + ",0),2)", 1, []string{"退款占比"}, Dimensions},
	{"average_order", "客单价", "销售额除以订单量", "ROUND(" + gross + "/NULLIF(" + orders + ",0),2)", 1, []string{"平均订单金额"}, Dimensions},
}
