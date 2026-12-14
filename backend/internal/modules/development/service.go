package development

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

// Diagnoser 定义由 Agent 诊断失败任务的最小接口。
type Diagnoser interface {
	Diagnose(ctx context.Context, input map[string]any) (string, error)
}

type Service struct {
	store     *Store
	engine    query.Engine
	diagnoser Diagnoser
	redisOpt  asynq.RedisClientOpt
}

func NewService(store *Store, engine query.Engine, diagnoser Diagnoser, redisOpt asynq.RedisClientOpt) *Service {
	return &Service{store: store, engine: engine, diagnoser: diagnoser, redisOpt: redisOpt}
}

func (s *Service) Runner() Runner {
	return Runner{Engine: s.engine, RedisOpt: s.redisOpt}
}

func (s *Service) Overview(ctx context.Context, p authctx.Principal, datasetID string) (map[string]any, error) {
	if err := s.ensureDatasetReadable(ctx, p, datasetID); err != nil {
		return nil, err
	}
	jobs, err := s.store.ListJobs(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(jobs))
	for i, j := range jobs {
		ids = append(ids, j.ID)
		jobs[i].Inputs = []string{"retail_lines"}
	}
	attempts, err := s.store.ListAttempts(ctx, ids)
	if err != nil {
		return nil, err
	}
	scope, err := s.engine.Scope(ctx, p, datasetID)
	if err != nil {
		return nil, err
	}
	candidates, err := s.store.ListCandidates(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"jobs":       jobs,
		"attempts":   attempts,
		"catalog":    query.Sources(scope),
		"usage":      map[string]any{},
		"candidates": candidates,
	}, nil
}

func (s *Service) ListAssets(ctx context.Context, p authctx.Principal, datasetID string) ([]map[string]any, error) {
	scope, err := s.engine.Scope(ctx, p, datasetID)
	if err != nil {
		return nil, err
	}
	names := []string{"retail_lines"}
	if len(scope.Stores) == 0 {
		for name := range query.Marketing {
			names = append(names, name)
		}
	}
	out := []map[string]any{}
	for _, name := range names {
		fields, size, err := s.store.TableSchemaMetadata(ctx, name)
		if err != nil {
			return nil, err
		}
		batch := scope.Batch
		if name != "retail_lines" {
			batch = "Complete Journey 2017"
		}
		out = append(out, map[string]any{"name": name, "batch": batch, "owner": "forgedata", "bytes": size, "fields": fields, "partitions": []any{}})
	}
	for name, o := range scope.Outputs {
		cols := []map[string]any{}
		for _, col := range o.Columns {
			cols = append(cols, map[string]any{"attname": col.Key, "description": col.Label, "type": col.Type})
		}
		out = append(out, map[string]any{"name": name, "batch": scope.Batch, "owner": o.Description, "bytes": len(o.Rows), "fields": cols, "partitions": []any{}})
	}
	return out, nil
}

func (s *Service) SaveJob(ctx context.Context, p authctx.Principal, in SaveJobInput) (string, error) {
	scope, err := s.engine.Scope(ctx, p, in.Dataset)
	if err != nil {
		return "", err
	}
	scope.Day = time.Now().Format(time.DateOnly)
	if err = s.engine.Check(ctx, scope, in.SQL); err != nil {
		return "", httputil.NewError(400, err.Error())
	}
	if in.Parent != nil {
		parentName, err := s.store.FindLiveJobName(ctx, in.Dataset, *in.Parent)
		if err != nil {
			return "", err
		}
		if parentName == in.Name {
			return "", httputil.NewError(400, "不能依赖同名任务")
		}
	}
	prior, err := s.store.FindLatestJobID(ctx, in.Dataset, in.Name)
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	err = s.store.InsertJob(ctx, id, p.Tenant, in.Dataset, p.Account, in.Name, in.Layer, in.SQL, in.Parent, prior, in.Hour, in.Min)
	return id, err
}

func (s *Service) PerformAction(ctx context.Context, p authctx.Principal, in JobActionInput) (string, error) {
	j, err := s.store.FindJob(ctx, p.Tenant, in.ID)
	if err != nil {
		return "", err
	}
	if in.Action == "publish" {
		if j.State != "draft" {
			return "", httputil.NewError(400, "需要草稿版本")
		}
		// 推断任务输出列结构并将草稿切换为上线状态。
		if err = s.publishJob(ctx, p, j); err != nil {
			return "", err
		}
		return j.ID, nil
	}
	if j.State != "live" {
		return "", httputil.NewError(400, "需要上线版本")
	}
	var retry *string
	if in.Action != "run" {
		prevJobID, prevErr, err := s.store.FindFailedAttemptForReview(ctx, in.Attempt, in.Day)
		if err != nil {
			return "", err
		}
		original, err := s.store.FindJobByIdentity(ctx, prevJobID, j.Dataset, j.Name)
		if err != nil {
			return "", err
		}
		if in.Action == "diagnose" {
			proposal, err := s.diagnoser.Diagnose(ctx, map[string]any{"error": prevErr, "original": original, "current": j, "day": in.Day})
			if err != nil {
				return "", err
			}
			if err = s.store.SaveAttemptProposal(ctx, in.Attempt, proposal); err != nil {
				return "", err
			}
			return in.Attempt, nil
		}
		if in.Action == "approve" {
			retry = &in.Attempt
		}
	}
	resultID := in.Attempt
	if in.Action != "return" {
		resultID, err = s.Runner().Queue(ctx, j, in.Day, retry, nil)
		if err != nil {
			return "", httputil.NewError(400, err.Error())
		}
	}
	if in.Action != "run" {
		if err = s.store.MarkAttemptReviewed(ctx, in.Attempt, p.Account); err != nil {
			return "", err
		}
	}
	return resultID, nil
}

func (s *Service) publishJob(ctx context.Context, p authctx.Principal, j Job) error {
	scope, err := s.engine.Scope(ctx, p, j.Dataset)
	if err != nil {
		return err
	}
	scope.Day = time.Now().Format(time.DateOnly)
	cols, err := s.engine.Describe(ctx, scope, j.SQL)
	if err != nil {
		return err
	}
	outputs := make([]map[string]any, 0, len(cols))
	for _, col := range cols {
		outputs = append(outputs, map[string]any{"name": col.Key, "type": col.Type})
	}
	raw, err := json.Marshal(outputs)
	if err != nil {
		return err
	}
	return s.store.PublishJob(ctx, j, raw)
}

func (s *Service) SubmitMetric(ctx context.Context, p authctx.Principal, in SubmitMetricInput) (string, error) {
	scope, err := s.engine.Scope(ctx, p, in.DatasetID)
	if err != nil {
		return "", err
	}
	if _, err = scope.Inspect(in.SQL); err != nil {
		return "", httputil.NewError(400, err.Error())
	}
	if err = s.engine.Check(ctx, scope, in.SQL); err != nil {
		return "", httputil.NewError(400, err.Error())
	}
	id := uuid.NewString()
	err = s.store.InsertCandidateMetric(ctx, id, in.DatasetID, in.Name, scope.Source, in.Unit, in.Definition, in.SQL)
	return id, err
}

func (s *Service) ReviewMetric(ctx context.Context, p authctx.Principal, in ReviewMetricInput) error {
	datasetID, err := s.store.FindCandidateDataset(ctx, in.ID)
	if err != nil {
		return err
	}
	if err = s.ensureDatasetReadable(ctx, p, datasetID); err != nil {
		return err
	}
	prior := "pending"
	if in.State == "disabled" {
		prior = "published"
	}
	n, err := s.store.UpdateCandidateState(ctx, in.ID, in.State, prior)
	if err != nil {
		return err
	}
	if n == 0 {
		return httputil.NewError(409, "审核状态已更新")
	}
	return nil
}

func (s *Service) ensureDatasetReadable(ctx context.Context, p authctx.Principal, datasetID string) error {
	if _, ok := p.Scope(datasetID); !ok {
		return httputil.NewError(403, "没有数据集权限")
	}
	exists, err := s.store.DatasetExists(ctx, p.Tenant, datasetID)
	if err != nil {
		return err
	}
	if !exists {
		return sql.ErrNoRows
	}
	return nil
}
