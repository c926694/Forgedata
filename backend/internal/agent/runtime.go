package agent

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/c926694/Forgedata/backend/internal/identity"
	"github.com/c926694/Forgedata/backend/internal/monitoring"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/c926694/Forgedata/backend/internal/retrieval"
	"github.com/google/uuid"
	"log/slog"
	"sync"
	"time"
)

type Data = map[string]any
type Event struct {
	Stage  string    `json:"stage"`
	Detail Data      `json:"detail"`
	At     time.Time `json:"at"`
}
type Turn struct {
	Question string `json:"question"`
	Message  string `json:"message"`
	SQL      string `json:"sql"`
}
type Editor struct {
	SQL     string `json:"sql" binding:"max=16000"`
	Day     string `json:"day" binding:"omitempty,datetime=2006-01-02"`
	Explain bool   `json:"explain"`
	History []Turn `json:"history" binding:"max=6"`
}
type Request struct {
	evaluationBatch string
	profile         string
	DatasetID       string  `json:"datasetId" binding:"required,uuid"`
	ConversationID  string  `json:"conversationId" binding:"omitempty,uuid"`
	Question        string  `json:"question" binding:"required,max=1000"`
	Source          string  `json:"source"`
	Domain          string  `json:"domain"`
	Editor          *Editor `json:"editor"`
	InitialSQL      string  `json:"initialSql" binding:"max=16000"`
}
type Result struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Payload any    `json:"payload,omitempty"`
	SQL     string `json:"sql,omitempty"`
}
type Runtime struct {
	Engine  query.Engine
	model   *Model
	skills  skillCatalog
	running sync.Map
}

func NewRuntime(db *platform.DB, model *Model, root string) (*Runtime, error) {
	skills, err := discoverSkills(root)
	if err != nil {
		return nil, err
	}
	return &Runtime{Engine: query.Engine{DB: db}, model: model, skills: skills}, nil
}

type execution struct {
	*Runtime
	Request
	scope       query.Scope
	history     []Turn
	preferences []struct{ Name, Value string }
	matches     retrieval.Matches
	id          string
	route       string
	events      []Event
	evidence    []Evidence
	notify      func(Event)
	mu          sync.Mutex
}

func (r *execution) event(stage string, d Data) {
	// 多个子任务共享同一条 SSE 连接。
	r.mu.Lock()
	defer r.mu.Unlock()
	e := Event{stage, d, time.Now().UTC()}
	r.events = append(r.events, e)
	if r.notify != nil {
		r.notify(e)
	}
}

type active struct {
	tenant, account string
	cancel          context.CancelFunc
}

func (rt *Runtime) Cancel(p identity.Principal, id string) bool {
	v, ok := rt.running.Load(id)
	if !ok {
		return false
	}
	a := v.(active)
	if a.account != p.Account || a.tenant != p.Tenant {
		return false
	}
	a.cancel()
	return true
}
func scopeKey(stores []string) string {
	b, _ := json.Marshal(stores)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (rt *Runtime) Run(parent context.Context, p identity.Principal, req Request, notify func(Event)) (Result, error) {
	ctx, cancel := context.WithTimeout(parent, 150*time.Second)
	defer cancel()
	scope, err := rt.Engine.Scope(ctx, p, req.DatasetID)
	if err != nil {
		return Result{}, err
	}
	scope.Source = req.Source
	scope.Domain = req.Domain
	if scope.IsMarketing() && len(scope.Stores) > 0 {
		return Result{}, errors.New("当前门店授权不支持营销明细")
	}
	scope.RequireMatches = req.Editor == nil && req.InitialSQL == ""
	if req.evaluationBatch != "" && req.evaluationBatch != scope.Batch {
		return Result{}, fmt.Errorf("评测批次已更换")
	}
	scope.NoCache = req.profile == "baseline" || req.profile == "memory_disabled"
	r := &execution{Runtime: rt, Request: req, id: uuid.NewString(), scope: scope, notify: notify, evidence: []Evidence{}}
	if req.Editor != nil {
		r.scope.Day = req.Editor.Day
	} else if req.evaluationBatch == "" && !scope.IsMarketing() {
		// 评测只使用用例内的对话，个人设置可能在评测期间变化。
		if err = rt.Engine.DB.App.SelectContext(ctx, &r.preferences, "SELECT name,value FROM preferences WHERE tenant_id=? AND account_id=? AND dataset_id=?", p.Tenant, p.Account, req.DatasetID); err != nil {
			return Result{}, err
		}
	}
	if err = r.begin(ctx, p); err != nil {
		return Result{}, err
	}
	rt.running.Store(r.id, active{p.Tenant, p.Account, cancel})
	defer rt.running.Delete(r.id)
	r.event("accepted", Data{"runId": r.id, "status": "success"})
	result, err := r.execute(ctx)
	result.ID = r.id
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		result = Result{ID: r.id, Status: "cancelled", Message: "查询已取消"}
	case ctx.Err() != nil:
		result = Result{ID: r.id, Status: "failed", Message: "执行超时"}
	case err != nil:
		slog.Error("问数失败", "run", r.id, "error", err)
		result = Result{ID: r.id, Status: "failed", Message: "问数执行失败，请查看运行详情"}
	case result.Status == "":
		result.Status = "succeeded"
	}
	r.event("run."+result.Status, Data{"runId": r.id})
	monitoring.Runs.WithLabelValues(result.Status).Inc()
	// 取消后仍需保存最终状态。
	save, stop := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer stop()
	return result, r.finish(save, result)
}
