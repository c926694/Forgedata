//go:build integration

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/c926694/Forgedata/backend/internal/identity"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/joho/godotenv"
	"os"
	"strconv"
	"testing"
)

func TestEvaluation(t *testing.T) {
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	db := platform.Open()
	defer db.Close()
	rt, err := NewRuntime(db, NewModel(), "../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../tests/evaluation.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []Case
	if err = json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 11 {
		t.Fatal(len(cases))
	}
	id := uuid.NewString()
	var account string
	if err = db.App.Get(&account, "SELECT id FROM accounts WHERE username=?", platform.Env("BOOTSTRAP_USERNAME")); err != nil {
		t.Fatal(err)
	}
	_, err = db.App.Exec("INSERT INTO evaluations(id,tenant_id,account_id,dataset_id,batch_id,name,cases,status) SELECT ?,tenant_id,?,id,active_batch,'Online Retail II',?,'queued' FROM datasets WHERE name LIKE 'UCI Online Retail II%' AND active_batch IS NOT NULL LIMIT 1", id, account, data)
	if err != nil {
		t.Fatal(err)
	}
	if err = rt.Evaluate(t.Context(), asynq.NewTask(Evaluation, []byte(id))); err != nil {
		t.Fatal(err)
	}
	var report []byte
	if err = db.App.Get(&report, "SELECT report FROM evaluations WHERE id=? AND status='completed'", id); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Profiles []struct {
			Name                                      string
			Total, Passed, DatabaseQueries, CacheHits int
		}
	}
	if err = json.Unmarshal(report, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Profiles) != 4 {
		t.Fatal(out)
	}
	for _, p := range out.Profiles {
		if p.Total != 22 {
			t.Fatal(p)
		}
		t.Log(p)
	}
}
func TestAgent(t *testing.T) {
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	db := platform.Open()
	defer db.Close()
	s := identity.Store{DB: db.App}
	token, err := s.Login(ctx, platform.Env("BOOTSTRAP_USERNAME"), platform.Env("BOOTSTRAP_PASSWORD"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Logout(context.Background(), token)
	profile, err := s.Profile(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	p, err := profile.Authorize(profile.Memberships[0].Tenant)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := NewRuntime(db, NewModel(), "../../../skills")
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
