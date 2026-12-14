package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/jmoiron/sqlx"
)

type Candidate struct {
	ID       string          `json:"-"`
	Question string          `json:"question"`
	SQL      string          `json:"sql"`
	Columns  json.RawMessage `json:"columns"`
	Created  time.Time       `json:"at" db:"created_at"`
	Index    int             `json:"index"`
}

type Selection struct {
	Index   int
	Columns []string
}

type Item struct {
	Source map[string]any `json:"source"`
	Result query.Table    `json:"result"`
}

type Results struct {
	Kind         string `json:"kind"`
	Recalculated bool   `json:"recalculated"`
	Items        []Item `json:"items"`
}

type Scope struct {
	Tenant          string
	Account         string
	ConversationID  string
	DatasetID       string
	AccessScopeKey  string
	Profile         string
	EvaluationBatch string
}

// LatestRaw 读取当前会话下最近一次成功运行的结果 JSON。
func LatestRaw(ctx context.Context, db *sqlx.DB, sc Scope) ([]byte, error) {
	if sc.Profile == "memory_disabled" {
		return nil, sql.ErrNoRows
	}
	var raw []byte
	err := db.GetContext(ctx, &raw, "SELECT result FROM runs WHERE tenant_id=? AND account_id=? AND conversation_id=? AND dataset_id=? AND access_scope=? AND status='succeeded' AND intent IN ('query','analysis','history','rerun_history') AND result->'$.payload' IS NOT NULL ORDER BY created_at DESC LIMIT 1", sc.Tenant, sc.Account, sc.ConversationID, sc.DatasetID, sc.AccessScopeKey)
	return raw, err
}

// Candidates 查询授权范围内的历史查询摘要，并按规范化 SQL 去重保留最新记录。
func Candidates(ctx context.Context, db *sqlx.DB, sc Scope, otherConversations bool) ([]Candidate, error) {
	if sc.Profile == "memory_disabled" {
		return nil, nil
	}
	q := "SELECT id,question,result->>'$.sql' AS `sql`,result->'$.payload.columns' AS `columns`,created_at FROM runs WHERE tenant_id=? AND account_id=? AND dataset_id=? AND access_scope=? AND status='succeeded' AND intent='query' AND result->>'$.payload.kind'='combined_query'"
	args := []any{sc.Tenant, sc.Account, sc.DatasetID, sc.AccessScopeKey}
	if otherConversations && sc.EvaluationBatch == "" {
		q += " AND conversation_id<>?"
	} else {
		q += " AND conversation_id=?"
	}
	args = append(args, sc.ConversationID)
	var raw []Candidate
	if err := db.SelectContext(ctx, &raw, q+" ORDER BY created_at DESC LIMIT 50", args...); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	candidates := make([]Candidate, 0, len(raw))
	for _, item := range raw {
		key := strings.ToLower(strings.Join(strings.Fields(item.SQL), " "))
		if key != "" && seen[key] {
			continue
		}
		if key != "" {
			seen[key] = true
		}
		item.Index = len(candidates) + 1
		candidates = append(candidates, item)
	}
	return candidates, nil
}

// LoadPayloads 按编号集合读取已选历史运行的完整表格 JSON。
func LoadPayloads(ctx context.Context, db *sqlx.DB, ids []string) (map[string][]byte, error) {
	var rows []struct {
		ID      string
		Payload []byte
	}
	q, args, err := sqlx.In("SELECT id,result->'$.payload' payload FROM runs WHERE id IN (?)", ids)
	if err != nil {
		return nil, err
	}
	if err = db.SelectContext(ctx, &rows, q, args...); err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(rows))
	for _, row := range rows {
		out[row.ID] = row.Payload
	}
	return out, nil
}

// ProjectColumns 按指定列 key 裁剪历史结果表格，若存在无效列名则返回 false。
func ProjectColumns(table *query.Table, columns []string) bool {
	if len(columns) == 0 {
		return true
	}
	wanted := make([]string, 0, len(columns))
	for _, col := range columns {
		if !slices.Contains(wanted, col) {
			wanted = append(wanted, col)
		}
	}
	table.Columns = slices.DeleteFunc(table.Columns, func(c query.Column) bool {
		return !slices.Contains(wanted, c.Key)
	})
	if len(table.Columns) != len(wanted) {
		return false
	}
	for _, row := range table.Rows {
		for k := range row {
			if !slices.Contains(wanted, k) {
				delete(row, k)
			}
		}
	}
	return true
}

// ValidatePreferenceValue 校验默认筛选维度及其取值在当前授权批次内真实存在。
func ValidatePreferenceValue(ctx context.Context, reader *sqlx.DB, scope query.Scope, name, value string) (label string, exists bool, err error) {
	labels := map[string]string{"store": "门店", "country": "国家", "channel": "渠道"}
	label, ok := labels[name]
	value = strings.TrimSpace(value)
	if !ok || value == "" || len(value) > 180 {
		return "", false, nil
	}
	q := "SELECT 1 FROM retail_lines WHERE batch_id=? AND " + name + "=?"
	args := []any{scope.Batch, value}
	if len(scope.Stores) > 0 {
		q += " AND store IN (?)"
		args = append(args, scope.Stores)
	}
	q, args, err = sqlx.In(q+" LIMIT 1", args...)
	if err != nil {
		return label, false, err
	}
	var found int
	err = reader.GetContext(ctx, &found, q, args...)
	if err == sql.ErrNoRows {
		return label, false, nil
	}
	if err != nil {
		return label, false, err
	}
	return label, true, nil
}

// SelectIDs 校验模型返回的历史候选编号范围与唯一性。
func SelectIDs(candidates []Candidate, items []Selection) ([]string, error) {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if item.Index < 1 || item.Index > len(candidates) {
			return nil, fmt.Errorf("历史候选编号超出范围")
		}
		id := candidates[item.Index-1].ID
		if slices.Contains(ids, id) {
			return nil, fmt.Errorf("历史候选重复")
		}
		ids = append(ids, id)
	}
	return ids, nil
}
