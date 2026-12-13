package query

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jmoiron/sqlx"
	"regexp"
	"strings"
)

type Output struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Columns     []Column        `json:"columns"`
	Rows        json.RawMessage `json:"-"`
}

var fieldName = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]{0,63}$")

func (e Engine) Outputs(ctx context.Context, s Scope) (map[string]Output, error) {
	out := map[string]Output{}
	// 任务汇总可能不再包含门店字段，仅允许拥有全量权限的账号读取。
	if len(s.Stores) > 0 {
		return out, nil
	}
	var jobs []struct{ ID, Name string }
	if err := e.DB.App.SelectContext(ctx, &jobs, "SELECT id,name FROM jobs WHERE dataset_id=? AND state='live'", s.Dataset); err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return out, nil
	}
	names := map[string]string{}
	ids := []string{}
	for _, j := range jobs {
		names[j.ID] = j.Name
		ids = append(ids, j.ID)
	}
	q, args, err := sqlx.In("SELECT job_id AS job,result FROM attempts WHERE job_id IN (?) AND batch_id=? AND state='succeeded' ORDER BY business_day DESC,finished_at DESC", ids, s.Batch)
	if err != nil {
		return nil, err
	}
	rows, err := e.DB.App.QueryxContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var raw []byte
		if err = rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		name := "job_" + strings.ReplaceAll(id, "-", "")
		if _, ok := out[name]; ok {
			continue
		}
		var table struct {
			Columns   []Column
			Rows      json.RawMessage
			Truncated bool
		}
		if err = json.Unmarshal(raw, &table); err != nil {
			return nil, err
		}
		if table.Truncated {
			delete(names, id)
			continue
		}
		if names[id] != "" {
			out[name] = Output{name, names[id], table.Columns, table.Rows}
		}
		if len(out) == len(jobs) {
			break
		}
	}
	return out, rows.Err()
}
func (o Output) bind(normalized string) (string, []any, error) {
	fields := []string{}
	for _, col := range o.Columns {
		if !fieldName.MatchString(col.Key) {
			return "", nil, fmt.Errorf("不支持的产出列名 %s", col.Key)
		}
		typ := "VARCHAR(4096)"
		switch col.Type {
		case "INT", "BIGINT", "DECIMAL", "DOUBLE", "FLOAT", "UNSIGNED BIGINT":
			typ = "DECIMAL(40,10)"
		case "DATE":
			typ = "DATE"
		}
		fields = append(fields, fmt.Sprintf("`%s` %s PATH '$.%s'", col.Key, typ, col.Key))
	}
	return "WITH " + o.Name + " AS (SELECT * FROM JSON_TABLE(?, '$[*]' COLUMNS(" + strings.Join(fields, ",") + ")) AS data_rows) SELECT * FROM (" + normalized + ") AS result LIMIT 501", []any{string(o.Rows)}, nil
}
func (e Engine) Describe(ctx context.Context, s Scope, statement string) ([]Column, error) {
	q, args, err := s.prepare(statement)
	if err != nil {
		return nil, err
	}
	rows, err := e.DB.Reader.QueryContext(ctx, "SELECT * FROM ("+q+") AS preview LIMIT 0", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	result := []Column{}
	for _, c := range cols {
		result = append(result, Column{c.DatabaseTypeName(), c.Name(), c.Name()})
	}
	return result, nil
}
