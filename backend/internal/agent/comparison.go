package agent

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/c926694/Forgedata/backend/internal/modules/query"
)

func (r *execution) listDimension(ctx context.Context, field string, page int, p query.Plan) (Result, error) {
	label, ok := r.scope.Dimension(field)
	if !ok {
		return Result{Status: "clarification", Message: "请指定已启用的维度。"}, nil
	}
	if page == 0 {
		page = 1
	}
	if p.Filters == nil {
		p.Filters = []query.Filter{}
	}
	values, more, err := r.Engine.DimensionValues(ctx, r.scope, field, page, p)
	if err != nil {
		return Result{}, err
	}
	r.event("tool", Data{"name": "list_dimension_values", "field": field, "page": page})
	return Result{Message: fmt.Sprintf("%s第 %d 页，共 %d 项。", label, page, len(values)), Payload: Data{"kind": "dimension_list", "field": field, "label": label, "values": values, "page": page, "hasMore": more, "filters": p.Filters, "from": p.From, "to": p.To}}, nil
}

type comparisonPlan struct {
	MetricID          string
	Current, Baseline query.Plan
	Dimensions        []string
	Clarification     string
}

func (r *execution) compare(ctx context.Context, explain bool) (Result, error) {
	coverage, err := r.Engine.Execute(ctx, r.scope, "SELECT MIN(occurred_on) AS first_day, MAX(occurred_on) AS last_day FROM retail_lines")
	if err != nil {
		return Result{}, err
	}
	if len(coverage.Rows) == 0 || coverage.Rows[0]["first_day"] == nil {
		return Result{Status: "clarification", Message: "当前权限范围内没有交易。"}, nil
	}
	first, last := fmt.Sprint(coverage.Rows[0]["first_day"]), fmt.Sprint(coverage.Rows[0]["last_day"])
	input := r.input(r.Question)
	input["coverage"] = Data{"from": first, "to": last}
	var plan comparisonPlan
	err = r.complete(ctx, "comparison.plan", `只提取查询参数，返回 JSON  {"metricId":"指标编号","current":{"from":"YYYY-MM-DD","to":"YYYY-MM-DD","filters":[{"field":"维度","values":["英文值"]}]},"baseline":{"from":"","to":"","filters":[]},"dimensions":[],"clarification":""}。明确待比较的两项。全部历史使用 coverage。缺少对照条件请返回 clarification。dimensions 仅填写用户要求解释的分组维度。`, input, &plan)
	if err != nil {
		return Result{}, err
	}
	if plan.Clarification != "" {
		return Result{Status: "clarification", Message: plan.Clarification}, nil
	}
	metric, err := r.scope.Definition(plan.MetricID)
	if err != nil {
		return Result{Status: "clarification", Message: "请选择已发布的指标进行比较。"}, nil
	}
	periods := [2]query.Plan{plan.Current, plan.Baseline}
	for i, p := range periods {
		if p.From == "" {
			p.From = first
		}
		if p.To == "" {
			p.To = last
		}
		if p.From < first || p.To > last || p.From > p.To {
			return Result{Status: "clarification", Message: fmt.Sprintf("请在数据覆盖范围 %s 至 %s 内选择两个完整时段。", first, last)}, nil
		}
		if p.Filters == nil {
			p.Filters = []query.Filter{}
		}
		p.MetricID = metric.ID
		p.Dimensions = nil
		periods[i] = p
	}
	values, ok, err := r.pair(ctx, periods)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{Status: "clarification", Message: "有一项没有可计算的数值，请调整查询范围。"}, nil
	}
	delta := values[0] - values[1]
	var percent *float64
	if values[1] != 0 {
		v := delta / math.Abs(values[1]) * 100
		percent = &v
	}
	unit := ""
	if metric.ID == "refund_rate" {
		unit = "%"
	}
	message := fmt.Sprintf("%s本期为 %g%s，对照期为 %g%s，差额为 %g。", metric.Name, values[0], unit, values[1], unit, delta)
	if percent == nil {
		message += "对照值为零，无法计算变化率。"
	} else {
		message += fmt.Sprintf("变化率为 %.2f%%。", *percent)
	}
	contributions := []Data{}
	if explain {
		if metric.ID == "refund_rate" || metric.ID == "average_order" {
			ids := []string{"refund_amount", "gross_sales"}
			if metric.ID == "average_order" {
				ids = []string{"gross_sales", "orders"}
			}
			for _, id := range ids {
				m, err := r.scope.Definition(id)
				if err != nil {
					continue
				}
				parts := periods
				for i := range parts {
					parts[i].MetricID = id
				}
				amounts, has, err := r.pair(ctx, parts)
				if err != nil {
					return Result{}, err
				}
				if has {
					message += fmt.Sprintf("%s从 %g 变为 %g。", m.Name, amounts[1], amounts[0])
				}
			}
		} else {
			if len(plan.Dimensions) == 0 {
				plan.Dimensions = []string{"country", "channel"}
			}
			for _, dim := range plan.Dimensions {
				if !slices.Contains(metric.Dimensions, dim) {
					continue
				}
				group, err := r.contributions(ctx, periods, dim)
				if err != nil {
					return Result{}, err
				}
				contributions = append(contributions, group)
			}
		}
	}
	periodsOut := []Data{}
	for i, p := range periods {
		periodsOut = append(periodsOut, Data{"from": p.From, "to": p.To, "filters": p.Filters, "value": values[i]})
	}
	if explain {
		var summary struct{ Explanation string }
		facts := Data{"question": r.Question, "metric": metric, "periods": periodsOut, "difference": delta, "percentChange": percent, "contributions": contributions, "summary": message}
		if err := r.predict(ctx, "comparison.explain", `根据这些已计算结果返回 JSON {"explanation":"变化解释"}。`, facts, &summary); err != nil {
			return Result{}, err
		}
		message += summary.Explanation
	}
	return Result{Message: message, Payload: Data{"kind": "metric_comparison", "metric": metric, "unit": unit, "current": periodsOut[0], "baseline": periodsOut[1], "difference": delta, "percentChange": percent, "contributions": contributions}}, nil
}

func (r *execution) pair(ctx context.Context, plans [2]query.Plan) ([2]float64, bool, error) {
	var values [2]float64
	for i, p := range plans {
		table, err := r.Engine.Metric(ctx, r.scope, p)
		if err != nil {
			return values, false, err
		}
		r.event("analysis_query", Data{"plan": p, "rows": len(table.Rows), "elapsed": table.Elapsed})
		if len(table.Rows) == 0 || table.Rows[0]["metric_value"] == nil {
			return values, false, nil
		}
		values[i], err = strconv.ParseFloat(fmt.Sprint(table.Rows[0]["metric_value"]), 64)
		if err != nil {
			return values, false, err
		}
	}
	return values, true, nil
}

func (r *execution) contributions(ctx context.Context, plans [2]query.Plan, dim string) (Data, error) {
	changes := map[string]float64{}
	partial := false
	for i, p := range plans {
		p.Dimensions = []string{dim}
		t, err := r.Engine.Metric(ctx, r.scope, p)
		if err != nil {
			return nil, err
		}
		partial = partial || t.Truncated
		for _, row := range t.Rows {
			if row["metric_value"] == nil {
				continue
			}
			value, err := strconv.ParseFloat(fmt.Sprint(row["metric_value"]), 64)
			if err != nil {
				return nil, err
			}
			if i == 1 {
				value = -value
			}
			changes[fmt.Sprint(row[dim])] += value
		}
	}
	type change struct {
		Name       string  `json:"name"`
		Difference float64 `json:"difference"`
	}
	items := []change{}
	if !partial {
		for k, v := range changes {
			if v != 0 {
				items = append(items, change{k, v})
			}
		}
		slices.SortFunc(items, func(a, b change) int {
			if math.Abs(a.Difference) > math.Abs(b.Difference) {
				return -1
			}
			if math.Abs(a.Difference) < math.Abs(b.Difference) {
				return 1
			}
			return strings.Compare(a.Name, b.Name)
		})
	}
	label, _ := r.scope.Dimension(dim)
	return Data{"dimension": label, "partial": partial, "items": items[:min(len(items), 5)]}, nil
}
