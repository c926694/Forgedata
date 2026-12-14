package query

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/c926694/Forgedata/backend/internal/infra/metrics"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/jmoiron/sqlx"
	"github.com/pingcap/tidb/pkg/parser"
	"github.com/pingcap/tidb/pkg/parser/ast"
	"github.com/pingcap/tidb/pkg/parser/format"
	_ "github.com/pingcap/tidb/pkg/parser/test_driver"
	"github.com/redis/go-redis/v9"
	"slices"
	"strings"
	"time"
)

type Scope struct {
	Domain                      string
	From, To                    string
	Filter                      Filter
	RequireMatches              bool
	Outputs                     map[string]Output
	Source                      string
	Candidates                  []map[string]any
	NoCache                     bool
	Revision                    int
	Catalog                     []Metric
	Document                    *Document
	Tenant, Dataset, Batch, Day string
	Stores                      []string
}
type Engine struct {
	App    *sqlx.DB
	Reader *sqlx.DB
	Cache  *redis.Client
}

func NewEngine(app, reader *sqlx.DB, cache *redis.Client) Engine {
	return Engine{App: app, Reader: reader, Cache: cache}
}

type Column struct {
	Type  string `json:"type"`
	Key   string `json:"key"`
	Label string `json:"label"`
}
type Table struct {
	Kind      string           `json:"kind"`
	Source    string           `json:"source"`
	Columns   []Column         `json:"columns"`
	Rows      []map[string]any `json:"rows"`
	Metrics   []Metric         `json:"metrics"`
	Truncated bool             `json:"truncated"`
	Cached    bool             `json:"cached"`
	Elapsed   int64            `json:"elapsed"`
}

func (e Engine) Scope(ctx context.Context, p authctx.Principal, id string) (Scope, error) {
	stores, ok := p.Scope(id)
	if !ok {
		return Scope{}, errors.New("没有数据集权限")
	}
	scope := Scope{Tenant: p.Tenant, Dataset: id, Stores: stores}
	err := e.App.GetContext(ctx, &scope.Batch, "SELECT active_batch FROM datasets WHERE id=? AND tenant_id=? AND active_batch IS NOT NULL", id, p.Tenant)
	if err != nil {
		return scope, err
	}
	scope.Outputs, err = e.Outputs(ctx, scope)
	if err != nil {
		return scope, err
	}
	var candidates [][]byte
	if err = e.App.SelectContext(ctx, &candidates, "SELECT JSON_OBJECT('id',id,'name',name,'unit',unit,'source',source,'sql',sql_text,'description',definition,'aliases',JSON_ARRAY()) FROM candidates WHERE dataset_id=? AND state='published'", id); err != nil {
		return scope, err
	}
	for _, data := range candidates {
		var item map[string]any
		if err = json.Unmarshal(data, &item); err != nil {
			return scope, err
		}
		scope.Candidates = append(scope.Candidates, item)
	}
	scope.Catalog = Metrics
	var version struct {
		Published []byte
		Revision  int
	}
	err = e.App.GetContext(ctx, &version, "SELECT published,published_revision AS revision FROM catalogs WHERE dataset_id=? AND published IS NOT NULL", id)
	if err == sql.ErrNoRows {
		return scope, nil
	}
	if err != nil {
		return scope, err
	}
	scope.Revision = version.Revision
	if err = json.Unmarshal(version.Published, &scope.Document); err != nil {
		return scope, err
	}
	scope.Catalog, err = scope.Document.Active()
	return scope, err
}

type inspector struct {
	sum   bool
	err   error
	scope *Scope
}

func (v *inspector) Enter(node ast.Node) (ast.Node, bool) {
	switch n := node.(type) {
	case *ast.AggregateFuncExpr:
		if strings.EqualFold(n.F, "sum") {
			v.sum = true
		}
	case *ast.TableName:
		if n.Schema.O != "" || !v.scope.allows(n.Name.O) {
			v.err = errors.New("该数据表不在可查询范围内")
		} else {
			v.scope.Source = n.Name.O
		}
	case *ast.VariableExpr, *ast.SubqueryExpr, ast.ParamMarkerExpr:
		v.err = errors.New("不支持变量、子查询或占位符")
	case *ast.FuncCallExpr:
		if n.Schema.O != "" || !slices.Contains(strings.Fields("round abs floor ceil date_format year month day date date_sub date_add lower upper length substring if ifnull nullif coalesce concat cast"), n.FnName.L) {
			v.err = fmt.Errorf("不支持函数 %s", n.FnName.O)
		}
	}
	return node, v.err != nil
}
func (v *inspector) Leave(node ast.Node) (ast.Node, bool) { return node, v.err == nil }

// 只接受单表 SELECT，使用语法树重新输出 MySQL 语句。
func Inspect(statement string) (string, error) { var s Scope; return s.Inspect(statement) }
func (s *Scope) Inspect(statement string) (string, error) {
	stmt, err := parser.New().ParseOneStmt(statement, "utf8mb4", "utf8mb4_bin")
	if err != nil {
		return "", err
	}
	sel, ok := stmt.(*ast.SelectStmt)
	if !ok || sel.From == nil || sel.From.TableRefs.Right != nil || sel.With != nil || sel.LockInfo != nil || sel.SelectIntoOpt != nil || len(sel.TableHints) > 0 {
		return "", errors.New("只允许单表只读查询")
	}
	src, ok := sel.From.TableRefs.Left.(*ast.TableSource)
	if !ok {
		return "", errors.New("缺少来源表")
	}
	if _, ok := src.Source.(*ast.TableName); !ok {
		return "", errors.New("仅允许直接查询数据表")
	}
	v := &inspector{scope: s}
	sel.Accept(v)
	if v.err != nil {
		return "", v.err
	}
	// 没有匹配明细时，COALESCE(SUM(...),0) 与真实合计为零需要分别展示。
	if s.RequireMatches && v.sum && sel.Where != nil && sel.GroupBy == nil && sel.Having == nil {
		guard, err := parser.New().ParseOneStmt("SELECT 1 HAVING COUNT(*)>0", "utf8mb4", "utf8mb4_bin")
		if err != nil {
			return "", err
		}
		sel.Having = guard.(*ast.SelectStmt).Having
	}
	var b strings.Builder
	if err := sel.Restore(format.NewRestoreCtx(format.DefaultRestoreFlags, &b)); err != nil {
		return "", err
	}
	return b.String(), nil
}

// 同名 CTE 只暴露授权批次、门店和业务列，业务日期由任务传入。
func (s *Scope) prepare(statement string) (string, []any, error) {
	normalized, err := s.Inspect(statement)
	if err != nil {
		return "", nil, err
	}
	if src, ok := Marketing[s.Source]; ok {
		return s.bindMarketing(src, normalized)
	}
	if output, ok := s.Outputs[s.Source]; ok {
		return output.bind(normalized)
	}
	return s.bind(normalized, nil)
}
func (s Scope) bind(normalized string, params []any) (string, []any, error) {
	args := []any{}
	fields := "order_id,store,country,sku,product,channel,occurred_on,quantity,unit_price"
	if s.Day != "" {
		fields += ",CAST(? AS DATE) AS business_day"
		args = append(args, s.Day)
	}
	q := "WITH retail_lines AS (SELECT " + fields + " FROM forgedata.retail_lines WHERE batch_id=?"
	args = append(args, s.Batch)
	if len(s.Stores) > 0 {
		q += " AND store IN (?)"
		args = append(args, s.Stores)
	}
	if s.From != "" {
		q += " AND occurred_on>=?"
		args = append(args, s.From)
	}
	if s.To != "" {
		q += " AND occurred_on<=?"
		args = append(args, s.To)
	}
	if len(s.Filter.Values) > 0 {
		if !slices.Contains(Dimensions, s.Filter.Field) {
			return "", nil, errors.New("无效筛选维度")
		}
		q += " AND " + s.Filter.Field + " IN (?)"
		args = append(args, s.Filter.Values)
	}
	prefix, args, err := sqlx.In(q, args...)
	return prefix + ") SELECT * FROM (" + normalized + ") AS result LIMIT 501", append(args, params...), err
}
func (e Engine) Check(ctx context.Context, s Scope, statement string) error {
	q, args, err := s.prepare(statement)
	if err != nil {
		return err
	}
	rows, err := e.Reader.QueryContext(ctx, "EXPLAIN "+q, args...)
	if err != nil {
		return err
	}
	return rows.Close()
}
func (e Engine) Execute(ctx context.Context, s Scope, statement string) (Table, error) {
	start := time.Now()
	var t Table
	q, args, err := s.prepare(statement)
	if err != nil {
		metrics.ObserveStage("query", start, err)
		return t, err
	}
	t, err = e.run(ctx, s, q, args, start)
	metrics.ObserveStage("query", start, err)
	return t, err
}
func (e Engine) run(ctx context.Context, s Scope, q string, args []any, start time.Time) (Table, error) {
	var t Table
	keyData, err := json.Marshal([]any{s, q, args})
	if err != nil {
		return t, err
	}
	key := fmt.Sprintf("result:%x", sha256.Sum256(keyData))
	var b []byte
	if !s.NoCache {
		b, err = e.Cache.Get(ctx, key).Bytes()
		if err == nil {
			if err = json.Unmarshal(b, &t); err != nil {
				return t, err
			}
			t.Cached = true
			metrics.Queries.WithLabelValues("true").Inc()
			t.Elapsed = time.Since(start).Milliseconds()
			return t, nil
		}
		if !errors.Is(err, redis.Nil) {
			return t, err
		}
	}
	rows, err := e.Reader.QueryxContext(ctx, q, args...)
	metrics.Queries.WithLabelValues("false").Inc()
	if err != nil {
		return t, err
	}
	defer rows.Close()
	names, err := rows.ColumnTypes()
	if err != nil {
		return t, err
	}
	t = Table{Kind: "combined_query", Source: s.Source, Rows: []map[string]any{}, Metrics: []Metric{}}
	for _, name := range names {
		t.Columns = append(t.Columns, Column{name.DatabaseTypeName(), name.Name(), name.Name()})
	}
	for rows.Next() {
		if len(t.Rows) == 500 {
			t.Truncated = true
			break
		}
		record := map[string]any{}
		if err = rows.MapScan(record); err != nil {
			return t, err
		}
		for k, val := range record {
			switch x := val.(type) {
			case []byte:
				record[k] = string(x)
			case time.Time:
				record[k] = x.Format(time.DateOnly)
			}
		}
		t.Rows = append(t.Rows, record)
	}
	if err = rows.Err(); err != nil {
		return t, err
	}
	t.Elapsed = time.Since(start).Milliseconds()
	if s.NoCache {
		return t, nil
	}
	b, err = json.Marshal(t)
	if err != nil {
		return t, err
	}
	return t, e.Cache.Set(ctx, key, b, 5*time.Minute).Err()
}
