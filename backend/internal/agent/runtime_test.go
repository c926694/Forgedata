//go:build integration

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"

	"github.com/c926694/Forgedata/backend/internal/agent/llm"
	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/mysql"
	redisinfra "github.com/c926694/Forgedata/backend/internal/infra/redis"
	"github.com/c926694/Forgedata/backend/internal/modules/identity"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/google/uuid"
)

func openTestRuntime(t *testing.T) (config.Config, *mysql.Pool, *Runtime, func()) {
	t.Helper()
	cfg, err := config.Load("../../../.env")
	if err != nil {
		t.Fatal(err)
	}
	db, err := mysql.Connect(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := redisinfra.Connect(t.Context(), cfg.Redis)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	client, err := llm.NewClient(cfg.OpenAI)
	if err != nil {
		_ = cache.Close()
		_ = db.Close()
		t.Fatal(err)
	}
	rt, err := NewRuntime(query.NewEngine(db.App, db.Reader, cache), client, "../../../skills")
	if err != nil {
		_ = cache.Close()
		_ = db.Close()
		t.Fatal(err)
	}
	return cfg, db, rt, func() {
		_ = cache.Close()
		_ = db.Close()
	}
}

func TestAgent(t *testing.T) {
	ctx := t.Context()
	cfg, db, rt, cleanup := openTestRuntime(t)
	defer cleanup()
	authSvc := identity.NewService(identity.NewStore(db.App, rt.Engine.Cache), rt.Engine, cfg, redisinfra.AsynqOpt(cfg.Redis))
	token, profile, err := authSvc.Login(ctx, "127.0.0.1", cfg.Admin.Username, cfg.Admin.Password)
	if err != nil {
		t.Fatal(err)
	}
	defer authSvc.Logout(context.Background(), token)
	p, err := profile.Authorize(profile.Memberships[0].Tenant)
	if err != nil {
		t.Fatal(err)
	}

	req := Request{ConversationID: uuid.NewString()}
	err = db.App.Get(&req.DatasetID, "SELECT id FROM datasets WHERE tenant_id=? AND name LIKE 'UCI Online Retail II%' AND active_batch IS NOT NULL LIMIT 1", p.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.App.Exec("INSERT INTO conversations(id,tenant_id,account_id,title) VALUES(?,?,?,'问数回归')", req.ConversationID, p.Tenant, p.Account)
	if err != nil {
		t.Fatal(err)
	}
	ask := func(q string) Result {
		t.Helper()
		req.Question = q
		res, err := rt.Run(ctx, p, req, nil)
		if err != nil || res.Status != "succeeded" {
			t.Fatal(res, err)
		}
		return res
	}
	var classified bool
	req.Question = "你好"
	hello, err := rt.Run(ctx, p, req, func(e Event) {
		if e.Stage == "intent.recognized" {
			classified = true
		}
		if e.Stage == "skills_selected" || e.Stage == "model_usage" && e.Detail["operation"] == "skill.select" {
			t.Error("简单问候触发了 Skill 选择请求")
		}
		if e.Stage == "skill_loaded" {
			t.Errorf("简单问候加载了 %v", e.Detail)
		}
	})
	if err != nil || !classified || hello.Status != "succeeded" {
		t.Fatal(hello, err)
	}
	for i, q := range []string{"日本的销量是多少？只返回一列销量。", "换成法国，其他条件不变。"} {
		res := ask(q)
		rows := res.Payload.(query.Table).Rows
		if len(rows) != 1 || len(rows[0]) != 1 {
			t.Fatal(rows)
		}
		for _, v := range rows[0] {
			n, err := strconv.ParseFloat(fmt.Sprint(v), 64)
			if err != nil || n != []float64{33327, 275288}[i] {
				t.Fatal(rows, err)
			}
		}
	}
	prev := ask("回看刚才的结果，不需要重算。")
	if prev.SQL == "" {
		t.Fatal(prev)
	}
	res := ask("请分别使用两条独立的 SQL，统计全部记录按国家排名前五和按商品排名前五的行数，汇总分析。")
	records, err := rt.Records(ctx, p, res.ID, "")
	if err != nil || len(records) != 1 {
		t.Fatal(err)
	}
	var events []Event
	if err = json.Unmarshal(records[0].Events, &events); err != nil {
		t.Fatal(err)
	}
	loaded := map[string]bool{}
	for _, event := range events {
		if event.Stage == "skill_loaded" {
			action := event.Detail["action"].(string)
			if action == "intent" {
				t.Errorf("意图识别提前加载了 %v", event.Detail["name"])
			}
			loaded[action+"/"+event.Detail["name"].(string)] = true
		}
	}
	for _, action := range []string{"analysis.plan/analysis-plan", "sql.generate/sql-generation", "sql.review/sql-review"} {
		if !loaded[action] {
			t.Fatalf("运行记录缺少 Skill %s", action)
		}
	}
	claimed := 0
	for _, e := range events {
		if e.Stage == "task.claimed" {
			claimed++
		}
		if e.Stage == "task.completed" {
			break
		}
	}
	if claimed < 2 {
		t.Fatal("未并发执行独立查询")
	}
	req.Question = "查询销量"
	cancelled, err := rt.Run(ctx, p, req, func(e Event) {
		if e.Stage == "accepted" {
			rt.Cancel(p, e.Detail["runId"].(string))
		}
	})
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatal(cancelled, err)
	}
}
