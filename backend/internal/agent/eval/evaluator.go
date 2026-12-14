package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/infra/metrics"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const Task = "agent:evaluate"

type Case struct {
	Name  string `binding:"required,max=160"`
	Turns []struct {
		Question string `binding:"required,max=1000"`
		Expected struct {
			Status                       string `binding:"oneof=succeeded failed clarification"`
			Intent                       string
			Scalar                       *float64
			MessageIncludes, SQLIncludes []string
			NoQuery                      bool
			Rows                         []map[string]any
		}
	} `binding:"min=1,max=8,dive"`
}

type Runner struct {
	Runtime *agent.Runtime
}

func NewRunner(rt *agent.Runtime) *Runner {
	return &Runner{Runtime: rt}
}

func (r *Runner) Evaluate(ctx context.Context, t *asynq.Task) error {
	id := string(t.Payload())
	db := r.Runtime.Engine.App
	if _, err := db.ExecContext(ctx, "UPDATE evaluations SET status='running' WHERE id=?", id); err != nil {
		return err
	}
	report, err := r.runBatch(ctx, id)
	if err != nil {
		metrics.Jobs.WithLabelValues("evaluation", "failed").Inc()
		_, saveErr := db.ExecContext(context.WithoutCancel(ctx), "UPDATE evaluations SET status='failed',error=?,finished_at=NOW() WHERE id=?", err.Error(), id)
		if saveErr != nil {
			return saveErr
		}
		return err
	}
	_, err = db.ExecContext(ctx, "UPDATE evaluations SET status='completed',report=?,finished_at=NOW() WHERE id=?", report, id)
	if err == nil {
		metrics.Jobs.WithLabelValues("evaluation", "succeeded").Inc()
	}
	return err
}

func (r *Runner) runBatch(ctx context.Context, id string) ([]byte, error) {
	db := r.Runtime.Engine.App
	var job struct {
		Tenant, Account, Dataset, Batch string
		Cases                           []byte
	}
	if err := db.GetContext(ctx, &job, "SELECT tenant_id tenant,account_id account,dataset_id dataset,batch_id batch,cases FROM evaluations WHERE id=?", id); err != nil {
		return nil, err
	}
	p := authctx.Principal{Account: job.Account, Tenant: job.Tenant}
	if err := db.GetContext(ctx, &p.Role, "SELECT role FROM memberships WHERE tenant_id=? AND account_id=? AND role='admin'", p.Tenant, p.Account); err != nil {
		return nil, err
	}
	var cases []Case
	if err := json.Unmarshal(job.Cases, &cases); err != nil {
		return nil, err
	}
	profiles := []agent.Data{}
	for _, profile := range []string{"baseline", "memory_disabled", "cache_warmup", "cache_enabled"} {
		turns := []agent.Data{}
		checks := map[string]map[string]int{}
		var times []int64
		passed, hits, queries, tokens, rejected, repaired := 0, 0, 0, 0, 0, 0
		for _, group := range cases {
			conversation := uuid.NewString()
			if _, err := db.ExecContext(ctx, "INSERT INTO conversations(id,tenant_id,account_id,title) VALUES(?,?,?,?)", conversation, p.Tenant, p.Account, "评测 "+group.Name); err != nil {
				return nil, err
			}
			for _, turn := range group.Turns {
				req := agent.Request{
					DatasetID:       job.Dataset,
					ConversationID:  conversation,
					Question:        turn.Question,
					EvaluationBatch: job.Batch,
					Profile:         profile,
				}
				start := time.Now()
				intent, sqlText := "", ""
				before := rejected
				result, err := r.Runtime.Run(ctx, p, req, func(e agent.Event) {
					switch e.Stage {
					case "intent.recognized":
						intent = e.Detail["action"].(string)
					case "cache":
						if e.Detail["hit"] == true {
							hits++
						} else {
							queries++
						}
					case "model_usage":
						tokens += int(e.Detail["inputTokens"].(int64) + e.Detail["outputTokens"].(int64))
					case "review.rejected":
						rejected++
					case "exploration_result":
						sqlText += fmt.Sprint(e.Detail["sql"])
					}
				})
				if err != nil {
					return nil, err
				}
				times = append(times, time.Since(start).Milliseconds())
				expected := turn.Expected
				tests := map[string]bool{"status": result.Status == expected.Status}
				if expected.Intent != "" {
					tests["intent"] = intent == expected.Intent
				}
				if expected.NoQuery {
					tests["noQuery"] = sqlText == ""
				}
				for _, v := range expected.MessageIncludes {
					tests["回答包含 "+v] = strings.Contains(result.Message, v)
				}
				for _, v := range expected.SQLIncludes {
					tests["SQL 包含 "+v] = strings.Contains(strings.ToLower(sqlText), strings.ToLower(v))
				}
				if expected.Scalar != nil {
					table, ok := result.Payload.(query.Table)
					tests["scalar"] = false
					if ok && len(table.Rows) == 1 && len(table.Rows[0]) == 1 {
						for _, v := range table.Rows[0] {
							tests["scalar"] = fmt.Sprint(v) == fmt.Sprint(*expected.Scalar)
						}
					}
				}
				if expected.Rows != nil {
					table, ok := result.Payload.(query.Table)
					tests["rows"] = ok && len(table.Rows) == len(expected.Rows)
					if tests["rows"] {
						for i, row := range expected.Rows {
							if len(row) != len(table.Rows[i]) {
								tests["rows"] = false
							}
							for k, v := range row {
								actual, exists := table.Rows[i][k]
								if !exists || fmt.Sprint(actual) != fmt.Sprint(v) {
									tests["rows"] = false
								}
							}
						}
					}
				}
				success := true
				for k, ok := range tests {
					if checks[k] == nil {
						checks[k] = map[string]int{"passed": 0}
					}
					checks[k]["total"]++
					if ok {
						checks[k]["passed"]++
					} else {
						success = false
					}
				}
				if success {
					passed++
					if before < rejected && tests["rows"] {
						repaired++
					}
				}
				turns = append(turns, agent.Data{"name": group.Name + " " + turn.Question, "runId": result.ID, "checks": tests})
			}
		}
		slices.Sort(times)
		profiles = append(profiles, agent.Data{
			"name": profile, "passed": passed, "total": len(times),
			"p95Ms": times[(len(times)*95-1)/100], "checks": checks, "turns": turns,
			"databaseQueries": queries, "cacheHits": hits, "tokens": tokens,
			"rejected": rejected, "repaired": repaired,
		})
	}
	return json.Marshal(agent.Data{"model": r.Runtime.ModelName(), "profiles": profiles})
}
