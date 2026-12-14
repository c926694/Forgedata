package query

import (
	"context"
	"errors"
	"github.com/jmoiron/sqlx"
	"slices"
	"strings"
	"time"
)

type Filter struct {
	Field  string   `json:"field"`
	Values []string `json:"values"`
}
type Plan struct {
	DatasetID  string   `json:"datasetId"`
	MetricID   string   `json:"metricId"`
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	Dimensions []string `json:"dimensions,omitempty"`
	Filters    []Filter `json:"filters,omitempty"`
}

func (s Scope) Dimension(field string) (string, bool) {
	if !slices.Contains(Dimensions, field) {
		return "", false
	}
	if s.Document == nil {
		return Columns[field], true
	}
	for _, item := range s.Document.Dimensions {
		if item["field"] == field && item["enabled"] == true {
			name, ok := item["name"].(string)
			return name, ok
		}
	}
	return "", false
}

func (s Scope) conditions(p Plan) (string, []any, error) {
	if p.From != "" && p.To != "" && p.From > p.To {
		return "", nil, errors.New("开始日期晚于结束日期")
	}
	q := ""
	args := []any{}
	for _, bound := range []struct{ op, date string }{{">=", p.From}, {"<=", p.To}} {
		if bound.date == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, bound.date); err != nil {
			return "", nil, err
		}
		q += " AND occurred_on" + bound.op + "?"
		args = append(args, bound.date)
	}
	for _, f := range p.Filters {
		if _, ok := s.Dimension(f.Field); !ok || len(f.Values) == 0 {
			return "", nil, errors.New("无效筛选")
		}
		q += " AND " + f.Field + " IN (?)"
		args = append(args, f.Values)
	}

	return q, args, nil
}

func (e Engine) DimensionValues(ctx context.Context, scope Scope, field string, page int, p Plan) ([]string, bool, error) {
	if _, ok := scope.Dimension(field); !ok || page < 1 || page > 1000 {
		return nil, false, errors.New("无效维度或页码")
	}
	conditions, args, err := scope.conditions(p)
	if err != nil {
		return nil, false, err
	}
	const size = 50
	stmt, args, err := sqlx.In("SELECT DISTINCT "+field+" AS dimension_value FROM retail_lines WHERE 1=1"+conditions+" ORDER BY dimension_value LIMIT ? OFFSET ?", append(args, size+1, (page-1)*size)...)
	if err != nil {
		return nil, false, err
	}
	stmt, args, err = scope.bind(stmt, args)
	if err != nil {
		return nil, false, err
	}
	values := []string{}
	if err = e.Reader.SelectContext(ctx, &values, stmt, args...); err != nil {
		return nil, false, err
	}
	return values[:min(len(values), size)], len(values) > size, nil
}
func (scope Scope) Definition(id string) (Metric, error) {
	for _, m := range scope.Catalog {
		if m.ID == id {
			return m, nil
		}
	}
	return Metric{}, errors.New("未知指标")
}

// 只有目录中的标识符可以进入查询模板，所有取值都通过参数绑定。
func (e Engine) Metric(ctx context.Context, scope Scope, p Plan) (Table, error) {
	var t Table
	metric, err := scope.Definition(p.MetricID)
	if err != nil {
		return t, err
	}
	columns := []string{}
	groups := []string{}
	for _, d := range p.Dimensions {
		switch {
		case d == "month":
			columns = append(columns, "DATE_FORMAT(occurred_on,'%Y-%m') AS month")
		case d == "day":
			columns = append(columns, "occurred_on AS day")
		case slices.Contains(metric.Dimensions, d):
			columns = append(columns, d)
		default:
			return t, errors.New("未知分组")
		}
		groups = append(groups, d)
	}
	columns = append(columns, metric.Formula+" AS metric_value")
	q := "SELECT " + strings.Join(columns, ",") + " FROM retail_lines WHERE 1=1"
	conditions, args, err := scope.conditions(p)
	if err != nil {
		return t, err
	}
	q += conditions
	if len(groups) == 0 && scope.RequireMatches {
		q += " HAVING COUNT(*)>0"
	}
	if len(groups) > 0 {
		q += " GROUP BY " + strings.Join(groups, ",") + " ORDER BY " + strings.Join(groups, ",")
	}
	q, args, err = sqlx.In(q, args...)
	if err != nil {
		return t, err
	}
	q, args, err = scope.bind(q, args)
	if err != nil {
		return t, err
	}
	t, err = e.run(ctx, scope, q, args, time.Now())
	t.Metrics = []Metric{metric}
	return t, err
}
