//go:build integration

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"

	"github.com/c926694/Forgedata/backend/internal/agent/history"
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
	first := ask("仅查询法国2011年11月销量，返回一列合计。")
	second := ask("仅查询法国2011年12月销量，返回一列合计。")
	saved := ask("回看前面查过的法国2011年11月和12月销量，把这两项并排列出来，不要重算。")
	original, ok := saved.Payload.(history.Results)
	if !ok || len(original.Items) != 2 || original.Recalculated {
		t.Fatalf("回看失败 %s", saved.Message)
	}
	for _, item := range original.Items {
		if item.Source["runId"] != first.ID && item.Source["runId"] != second.ID {
			t.Fatal(item.Source)
		}
	}
	replay := ask("把这两项都换成日本，分别重新计算。")
	rebuilt, ok := replay.Payload.(history.Results)
	if !ok || len(rebuilt.Items) != 2 || !rebuilt.Recalculated {
		t.Fatalf("重算失败 %s", replay.Message)
	}
	multi := ask("仅查询法国2011年11月的销量和订单量，返回两列。")
	if multi.Status != "succeeded" {
		t.Fatal(multi)
	}
	partial := ask("只展示刚才那次查询里的订单量这一列，不要重算。")
	partialHist, ok := partial.Payload.(history.Results)
	if !ok || len(partialHist.Items) != 1 || partialHist.Recalculated || len(partialHist.Items[0].Result.Columns) != 1 || partialHist.Items[0].Source["runId"] != multi.ID {
		t.Fatalf("部分列回看失败 %+v", partial)
	}
	otherConv := uuid.NewString()
	if _, err = db.App.ExecContext(ctx, "INSERT INTO conversations(id,tenant_id,account_id,title) VALUES(?,?,?,'跨会话测试')", otherConv, p.Tenant, p.Account); err != nil {
		t.Fatal(err)
	}
	otherReq := Request{DatasetID: req.DatasetID, ConversationID: otherConv, Question: "回看刚才查过的法国2011年11月和12月销量，两项并排列出来。"}
	blockedCross, err := rt.Run(ctx, p, otherReq, nil)
	if err != nil || blockedCross.Status != "clarification" {
		t.Fatalf("未要求跨会话时应拒绝跨越会话 %+v %v", blockedCross, err)
	}
	otherReq.Question = "请从另一个会话找出之前查过的法国2011年11月和12月销量，两项并排列出，不要重算。"
	crossRes, err := rt.Run(ctx, p, otherReq, nil)
	crossHist, ok := crossRes.Payload.(history.Results)
	if err != nil || crossRes.Status != "succeeded" || !ok || len(crossHist.Items) != 2 || crossHist.Recalculated {
		t.Fatalf("明确跨会话回看失败 %+v %v", crossRes, err)
	}
	prefRes := ask("以后帮我把默认查询国家设为法国。")
	prefPayload, ok := prefRes.Payload.(Data)
	if !ok || prefPayload["kind"] != "preference_proposal" || prefPayload["name"] != "country" || prefPayload["value"] != "France" {
		t.Fatalf("默认条件提议失败 %+v", prefRes)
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
