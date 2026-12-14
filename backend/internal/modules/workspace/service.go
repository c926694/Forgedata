package workspace

import (
	"context"
	"encoding/json"
	"time"

	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/agent/eval"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

type Service struct {
	store    *Store
	agent    *agent.Runtime
	redisOpt asynq.RedisClientOpt
}

func NewService(store *Store, runtime *agent.Runtime, redisOpt asynq.RedisClientOpt) *Service {
	return &Service{store: store, agent: runtime, redisOpt: redisOpt}
}

func (s *Service) ListConversations(ctx context.Context, p authctx.Principal) ([]Conversation, error) {
	return s.store.ListConversations(ctx, p.Tenant, p.Account)
}

func (s *Service) CreateConversation(ctx context.Context, p authctx.Principal) (string, error) {
	id := uuid.NewString()
	err := s.store.CreateConversation(ctx, id, p.Tenant, p.Account)
	return id, err
}

func (s *Service) RenameConversation(ctx context.Context, p authctx.Principal, id, title string) error {
	n, err := s.store.RenameConversation(ctx, p.Tenant, p.Account, id, title)
	if err != nil {
		return err
	}
	if n == 0 {
		return httputil.NewError(404, "会话不存在")
	}
	return nil
}

func (s *Service) ListPreferences(ctx context.Context, p authctx.Principal) ([]Preference, error) {
	rows, err := s.store.ListPreferences(ctx, p.Tenant, p.Account)
	if err != nil {
		return nil, err
	}
	visible := rows[:0]
	for _, row := range rows {
		if _, ok := p.Scope(row.Dataset); ok {
			visible = append(visible, row)
		}
	}
	return visible, nil
}

func (s *Service) SetPreference(ctx context.Context, p authctx.Principal, in SetPreferenceInput) error {
	scope, err := s.agent.Engine.Scope(ctx, p, in.Dataset)
	if err != nil {
		return err
	}
	// 只接受当前授权门店实际存在的维度值。
	exists, err := s.store.DimensionValueExists(ctx, scope.Batch, in.Name, in.Value, scope.Stores)
	if err != nil {
		return err
	}
	if !exists {
		return httputil.NewError(400, "取值不存在或没有访问权限")
	}
	return s.store.UpsertPreference(ctx, p.Tenant, p.Account, in.Dataset, in.Name, in.Value)
}

func (s *Service) DeletePreference(ctx context.Context, p authctx.Principal, datasetID, name string) error {
	return s.store.DeletePreference(ctx, p.Tenant, p.Account, datasetID, name)
}

func (s *Service) RunQuery(ctx context.Context, p authctx.Principal, req agent.Request, notify func(agent.Event)) (agent.Result, error) {
	return s.agent.Run(ctx, p, req, notify)
}

func (s *Service) CancelRun(p authctx.Principal, runID string) bool {
	return s.agent.Cancel(p, runID)
}

func (s *Service) ListRuns(ctx context.Context, p authctx.Principal, conversationID string) ([]agent.Record, error) {
	return s.agent.Records(ctx, p, "", conversationID)
}

func (s *Service) ListResultSummaries(ctx context.Context, p authctx.Principal, conversationID string) ([]map[string]any, error) {
	rows, err := s.agent.Records(ctx, p, "", conversationID)
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	for _, row := range rows {
		if row.Status == "succeeded" && row.Intent != nil && (*row.Intent == "query" || *row.Intent == "analysis") {
			items = append(items, map[string]any{"id": row.ID, "question": row.Question, "created_at": row.Created})
		}
	}
	return items, nil
}

func (s *Service) GetRun(ctx context.Context, p authctx.Principal, id string) (agent.Record, error) {
	rows, err := s.agent.Records(ctx, p, id, "")
	if err != nil {
		return agent.Record{}, err
	}
	if len(rows) == 0 {
		return agent.Record{}, httputil.NewError(404, "找不到运行记录")
	}
	return rows[0], nil
}

func (s *Service) SaveFeedback(ctx context.Context, p authctx.Principal, runID string, fb Feedback) error {
	if _, err := s.GetRun(ctx, p, runID); err != nil {
		return err
	}
	return s.store.UpsertFeedback(ctx, runID, fb)
}

func (s *Service) GetRunEvidence(ctx context.Context, p authctx.Principal, runID string) (map[string]any, error) {
	record, err := s.GetRun(ctx, p, runID)
	if err != nil {
		return nil, err
	}
	evidence := record.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage("[]")
	}
	out := map[string]any{"steps": evidence}
	fb, found, err := s.store.FindFeedback(ctx, runID)
	if err != nil {
		return nil, err
	}
	if found {
		out["feedback"] = fb
	}
	return out, nil
}

func (s *Service) SuggestSQL(ctx context.Context, p authctx.Principal, in SuggestSQLInput) (map[string]any, error) {
	if in.DatasetID == "" {
		if len(in.Columns) == 0 {
			return nil, httputil.NewError(400, "请选择结果列")
		}
		statement, err := s.agent.ResultSQL(ctx, in.Question, in.Columns)
		if err != nil {
			return nil, err
		}
		return map[string]any{"sql": statement}, nil
	}
	req := agent.Request{DatasetID: in.DatasetID, Question: in.Question, Editor: in.Editor, InitialSQL: in.InitialSQL}
	if req.Editor == nil {
		req.Editor = &agent.Editor{}
	}
	result, err := s.agent.Run(ctx, p, req, nil)
	if err != nil {
		return nil, err
	}
	if result.Status == "failed" {
		return nil, httputil.NewError(400, result.Message)
	}
	return map[string]any{"runId": result.ID, "sql": result.SQL, "message": result.Message}, nil
}

func (s *Service) ListEvaluations(ctx context.Context, p authctx.Principal) ([]json.RawMessage, error) {
	return s.store.ListEvaluations(ctx, p.Tenant)
}

func (s *Service) CreateEvaluation(ctx context.Context, p authctx.Principal, in EvaluationInput) (string, error) {
	scope, err := s.agent.Engine.Scope(ctx, p, in.DatasetID)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(in.Cases)
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	if err = s.store.InsertEvaluation(ctx, id, p.Tenant, p.Account, in.DatasetID, scope.Batch, in.Name, raw); err != nil {
		return "", err
	}
	client := asynq.NewClient(s.redisOpt)
	defer client.Close()
	if _, err = client.Enqueue(asynq.NewTask(eval.Task, []byte(id)), asynq.MaxRetry(0), asynq.Timeout(2*time.Hour)); err != nil {
		if updateErr := s.store.MarkEvaluationFailed(ctx, id, err.Error()); updateErr != nil {
			return "", updateErr
		}
		return "", err
	}
	return id, nil
}
