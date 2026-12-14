//go:build integration

package query

import (
	"fmt"
	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/mysql"
	redisinfra "github.com/c926694/Forgedata/backend/internal/infra/redis"
	"strconv"
	"strings"
	"testing"
)

func TestOnlineRetailII(t *testing.T) {
	cfg, err := config.Load("../../../../.env")
	if err != nil {
		t.Fatal(err)
	}
	db, err := mysql.Connect(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cache, err := redisinfra.Connect(t.Context(), cfg.Redis)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	e := NewEngine(db.App, db.Reader, cache)
	var scope Scope
	if err := db.App.Get(&scope, "SELECT tenant_id tenant,id dataset,active_batch batch FROM datasets WHERE name LIKE 'UCI Online Retail II%' AND active_batch IS NOT NULL ORDER BY last_published_at DESC LIMIT 1"); err != nil {
		t.Fatal(err)
	}
	expressions := []string{"COUNT(*) AS total"}
	for _, m := range Metrics {
		expressions = append(expressions, m.Formula+" AS "+m.ID)
	}
	statement := "SELECT " + strings.Join(expressions, ",") + " FROM retail_lines"
	ctx := t.Context()
	if err := e.Check(ctx, scope, statement); err != nil {
		t.Fatal(err)
	}
	table, err := e.Execute(ctx, scope, statement)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(table.Rows)
	for name, want := range map[string]float64{"total": 1062984, "units": 11489920, "orders": 40297, "gross_sales": 20972968.138, "refund_amount": 1527041.43} {
		value, err := strconv.ParseFloat(fmt.Sprint(table.Rows[0][name]), 64)
		if err != nil || value != want {
			t.Fatal(name, value, err)
		}
	}
	table, err = e.Execute(ctx, scope, statement)
	if err != nil || !table.Cached {
		t.Fatal("缓存未命中", err)
	}
	first, more, err := e.DimensionValues(ctx, scope, "sku", 1, Plan{})
	if err != nil || !more || len(first) != 50 {
		t.Fatal(len(first), more, err)
	}
	second, _, err := e.DimensionValues(ctx, scope, "sku", 2, Plan{})
	if err != nil || len(second) != 50 || first[49] == second[0] {
		t.Fatal(second, err)
	}
	scope.Stores = []string{"France"}
	countries, more, err := e.DimensionValues(ctx, scope, "country", 1, Plan{})
	if err != nil || more || len(countries) != 1 || countries[0] != "France" {
		t.Fatal(countries, more, err)
	}
	scope.Catalog = Metrics
	scope.RequireMatches = true
	empty, err := e.Metric(ctx, scope, Plan{MetricID: "units", From: "2020-01-01"})
	if err != nil || len(empty.Rows) != 0 {
		t.Fatal(empty.Rows, err)
	}
	table, err = e.Execute(ctx, scope, "SELECT DISTINCT store FROM retail_lines")
	if err != nil || len(table.Rows) != 1 || table.Rows[0]["store"] != "France" {
		t.Fatal(table, err)
	}
}
