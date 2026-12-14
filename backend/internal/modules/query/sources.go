package query

// SourceDescriptor 描述工作台、数据开发与数据治理共享的数据表元信息。
type SourceDescriptor struct {
	Name        string            `json:"name"`
	Asset       string            `json:"asset"`
	Domain      string            `json:"domain"`
	Process     string            `json:"process"`
	Description string            `json:"description"`
	Columns     map[string]string `json:"columns"`
	Metrics     []any             `json:"metrics"`
}

// Sources 根据当前授权范围汇总可查询的零售、营销与任务产出数据表。
func Sources(scope Scope) []SourceDescriptor {
	metricMap := map[string][]any{"retail_lines": {}}
	for _, m := range scope.Catalog {
		metricMap["retail_lines"] = append(metricMap["retail_lines"], m)
	}
	for _, m := range scope.Candidates {
		k := m["source"].(string)
		metricMap[k] = append(metricMap[k], m)
	}
	rows := []SourceDescriptor{{
		Name:        "retail_lines",
		Asset:       "retail_lines",
		Domain:      "零售",
		Process:     "交易",
		Description: "零售交易明细",
		Columns:     Columns,
		Metrics:     metricMap["retail_lines"],
	}}
	if len(scope.Stores) == 0 {
		for name, src := range Marketing {
			if metricMap[name] == nil {
				metricMap[name] = []any{}
			}
			rows = append(rows, SourceDescriptor{
				Name:        name,
				Asset:       "forgedata." + name,
				Domain:      "营销",
				Process:     "活动分析",
				Description: src.Description,
				Columns:     src.Columns,
				Metrics:     metricMap[name],
			})
		}
	}
	for name, output := range scope.Outputs {
		cols := map[string]string{}
		for _, col := range output.Columns {
			cols[col.Key] = col.Type
		}
		if metricMap[name] == nil {
			metricMap[name] = []any{}
		}
		rows = append(rows, SourceDescriptor{
			Name:        name,
			Asset:       name,
			Domain:      "数据开发",
			Process:     "任务产出",
			Description: output.Description,
			Columns:     cols,
			Metrics:     metricMap[name],
		})
	}
	return rows
}
