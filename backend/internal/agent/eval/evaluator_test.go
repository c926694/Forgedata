//go:build integration

package eval

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/agent/llm"
	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/mysql"
	redisinfra "github.com/c926694/Forgedata/backend/internal/infra/redis"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

func TestEvaluation(t *testing.T) {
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
	client, err := llm.NewClient(cfg.OpenAI)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := agent.NewRuntime(query.NewEngine(db.App, db.Reader, cache), client, "../../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../../tests/evaluation.json")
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
	if err = db.App.Get(&account, "SELECT id FROM accounts WHERE username=?", cfg.Admin.Username); err != nil {
		t.Fatal(err)
	}
	_, err = db.App.Exec("INSERT INTO evaluations(id,tenant_id,account_id,dataset_id,batch_id,name,cases,status) SELECT ?,tenant_id,?,id,active_batch,'Online Retail II',?,'queued' FROM datasets WHERE name LIKE 'UCI Online Retail II%' AND active_batch IS NOT NULL LIMIT 1", id, account, data)
	if err != nil {
		t.Fatal(err)
	}
	runner := NewRunner(rt)
	if err = runner.Evaluate(t.Context(), asynq.NewTask(Task, []byte(id))); err != nil {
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
