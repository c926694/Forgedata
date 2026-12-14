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
	args := []any{}
	for _, bound := range []struct{ op, date string }{{">=", p.From}, {"<=", p.To}} {
		if bound.date == "" {
			continue
		}
		if _, err = time.Parse(time.DateOnly, bound.date); err != nil {
			return t, err
		}
		q += " AND occurred_on" + bound.op + "?"
		args = append(args, bound.date)
	}
	for _, f := range p.Filters {
		if !slices.Contains(Dimensions, f.Field) || len(f.Values) == 0 {
			return t, errors.New("无效筛选")
		}
		q += " AND " + f.Field + " IN (?)"
		args = append(args, f.Values)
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
