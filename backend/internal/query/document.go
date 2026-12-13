package query

import (
	"encoding/json"
	"errors"
	"slices"
	"sort"
)

type Entry map[string]any
type Document struct {
	Tables     []structTable `json:"tables"`
	Dimensions []Entry       `json:"dimensions"`
	Metrics    []Entry       `json:"metrics"`
}
type structTable struct {
	Schema      string  `json:"schema"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Columns     []Entry `json:"columns"`
	Semantics   Entry   `json:"semantics,omitempty"`
}

func DefaultDocument() (Document, error) {
	t := structTable{Schema: "forgedata", Name: "retail_lines", Description: "零售交易明细"}
	var keys []string
	for k := range Columns {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		typ := "varchar"
		switch k {
		case "quantity":
			typ = "int"
		case "unit_price":
			typ = "decimal"
		case "occurred_on":
			typ = "date"
		}
		t.Columns = append(t.Columns, Entry{"name": k, "type": typ, "description": Columns[k], "role": "field", "enabled": true, "sync_values": typ == "varchar", "aliases": []string{}})
	}
	d := Document{Tables: []structTable{t}}
	for _, k := range Dimensions {
		d.Dimensions = append(d.Dimensions, Entry{"name": Columns[k], "field": k, "description": Columns[k], "enabled": true, "aliases": []string{}})
	}
	raw, err := json.Marshal(Metrics)
	if err != nil {
		return d, err
	}
	if err = json.Unmarshal(raw, &d.Metrics); err != nil {
		return d, err
	}
	for _, m := range d.Metrics {
		m["enabled"] = true
	}
	return d, nil
}
func (d Document) Active() ([]Metric, error) {
	if len(d.Tables) != 1 || d.Tables[0].Name != "retail_lines" || len(d.Tables[0].Columns) != len(Columns) {
		return nil, errors.New("请保留交易表及其字段")
	}
	seen := map[string]bool{}
	for _, col := range d.Tables[0].Columns {
		k, _ := col["name"].(string)
		if Columns[k] == "" || seen[k] {
			return nil, errors.New("字段不存在或重复")
		}
		seen[k] = true
	}
	dims := []string{}
	for _, v := range d.Dimensions {
		k, _ := v["field"].(string)
		if Columns[k] == "" || slices.Contains(dims, k) {
			return nil, errors.New("维度不存在或重复")
		}
		if v["enabled"] == true {
			dims = append(dims, k)
		}
	}
	active := []Metric{}
	seen = map[string]bool{}
	for _, v := range d.Metrics {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		var m Metric
		if err = json.Unmarshal(raw, &m); err != nil {
			return nil, err
		}
		if m.ID == "" || seen[m.ID] || m.Name == "" || m.Formula == "" {
			return nil, errors.New("指标编号重复或缺少名称、公式")
		}
		seen[m.ID] = true
		if v["enabled"] == false {
			continue
		}
		for _, k := range m.Dimensions {
			if !slices.Contains(dims, k) {
				return nil, errors.New("指标引用了未启用维度 " + k)
			}
		}
		active = append(active, m)
	}
	return active, nil
}
