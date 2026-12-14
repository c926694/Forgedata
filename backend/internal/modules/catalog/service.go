package catalog

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"slices"
	"time"

	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/c926694/Forgedata/backend/internal/modules/retrieval"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/goccy/go-yaml"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

// CatalogEditor 定义由 Agent 执行自然语言目录修改的最小接口。
type CatalogEditor interface {
	EditCatalog(ctx context.Context, input map[string]any, out any) error
}

type Service struct {
	store    *Store
	engine   query.Engine
	editor   CatalogEditor
	cfg      config.Config
	redisOpt asynq.RedisClientOpt
}

func NewService(store *Store, engine query.Engine, editor CatalogEditor, cfg config.Config, redisOpt asynq.RedisClientOpt) *Service {
	return &Service{store: store, engine: engine, editor: editor, cfg: cfg, redisOpt: redisOpt}
}

func (s *Service) ListDatasets(ctx context.Context, p authctx.Principal) ([]Dataset, error) {
	rows, err := s.store.ListDatasets(ctx, p.Tenant)
	if err != nil {
		return nil, err
	}
	out := []Dataset{}
	for _, d := range rows {
		if _, ok := p.Scope(d.ID); ok {
			out = append(out, d)
		}
	}
	return out, nil
}

func (s *Service) GetAuthorizedDataset(ctx context.Context, p authctx.Principal, datasetID string) (Dataset, error) {
	if _, ok := p.Scope(datasetID); !ok {
		return Dataset{}, httputil.NewError(403, "没有数据集权限")
	}
	return s.store.FindDataset(ctx, p.Tenant, datasetID)
}

func (s *Service) CreateDataset(ctx context.Context, p authctx.Principal, name, sourceURI string) (string, error) {
	id := uuid.NewString()
	err := s.store.CreateDataset(ctx, id, p.Tenant, name, sourceURI)
	return id, err
}

func (s *Service) DatasetDetail(ctx context.Context, p authctx.Principal, datasetID string) (map[string]any, error) {
	d, err := s.GetAuthorizedDataset(ctx, p, datasetID)
	if err != nil {
		return nil, err
	}
	batches, err := s.store.ListBatches(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"dataset": d, "batches": batches, "canImport": true}, nil
}

func (s *Service) UploadCSV(ctx context.Context, p authctx.Principal, datasetID string, body io.Reader) (string, error) {
	d, err := s.GetAuthorizedDataset(ctx, p, datasetID)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(s.cfg.ImportsDir, 0700); err != nil {
		return "", err
	}
	batchID := uuid.NewString()
	filePath := s.cfg.ImportFile(batchID)
	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(f, body)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(filePath)
		return "", httputil.NewError(400, "CSV 上传失败，文件上限 512 MiB")
	}
	if err = s.store.CreateQueuedBatch(ctx, batchID, d.ID); err != nil {
		_ = os.Remove(filePath)
		return "", err
	}
	client := asynq.NewClient(s.redisOpt)
	defer client.Close()
	if _, err = client.Enqueue(asynq.NewTask(ImportTask, []byte(batchID)), asynq.MaxRetry(0), asynq.Timeout(30*time.Minute)); err != nil {
		_ = os.Remove(filePath)
		s.store.MarkBatchEnqueueFailed(context.WithoutCancel(ctx), batchID)
		return "", err
	}
	return batchID, nil
}

func (s *Service) PublishedCatalog(ctx context.Context, p authctx.Principal, datasetID string) (map[string]any, error) {
	d, err := s.GetAuthorizedDataset(ctx, p, datasetID)
	if err != nil {
		return nil, err
	}
	var date *time.Time
	if d.Batch != nil {
		date, err = s.store.BatchDataAt(ctx, *d.Batch)
		if err != nil {
			return nil, err
		}
	}
	dimensions := []map[string]any{}
	for _, f := range query.Dimensions {
		dimensions = append(dimensions, map[string]any{"field": f, "name": query.Columns[f], "description": query.Columns[f], "aliases": []string{}, "enabled": true})
	}
	metrics := query.Metrics
	if d.Batch != nil {
		scope, err := s.engine.Scope(ctx, p, d.ID)
		if err != nil {
			return nil, err
		}
		metrics = scope.Catalog
		if scope.Document != nil {
			dimensions = nil
			for _, v := range scope.Document.Dimensions {
				dimensions = append(dimensions, map[string]any(v))
			}
		}
	}
	return map[string]any{
		"dataset":  d,
		"snapshot": map[string]any{"id": d.Batch, "metrics": metrics, "dimensions": dimensions, "data_at": date},
	}, nil
}

func (s *Service) RefreshValues(ctx context.Context, p authctx.Principal, datasetID string) error {
	scope, err := s.engine.Scope(ctx, p, datasetID)
	if err != nil {
		return err
	}
	return retrieval.Values(ctx, s.engine.Reader, scope.Batch)
}

func (s *Service) loadCatalogState(ctx context.Context, datasetID string) (DraftState, error) {
	doc, err := query.DefaultDocument()
	if err != nil {
		return DraftState{}, err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return DraftState{}, err
	}
	return s.store.EnsureCatalogState(ctx, datasetID, raw)
}

func (s *Service) validateCatalog(ctx context.Context, datasetID string, doc query.Document) error {
	metrics, err := doc.Active()
	if err != nil {
		return httputil.NewError(400, err.Error())
	}
	for _, m := range metrics {
		if err = s.engine.Check(ctx, query.Scope{Dataset: datasetID}, "SELECT "+m.Formula+" AS metric_value FROM retail_lines"); err != nil {
			return httputil.NewError(400, m.Name+"："+err.Error())
		}
	}
	return nil
}

func (s *Service) GetDraft(ctx context.Context, p authctx.Principal, datasetID string) (DraftResponse, error) {
	d, err := s.GetAuthorizedDataset(ctx, p, datasetID)
	if err != nil {
		return DraftResponse{}, err
	}
	st, err := s.loadCatalogState(ctx, datasetID)
	if err != nil {
		return DraftResponse{}, err
	}
	return buildDraftResponse(d, st)
}

func (s *Service) SaveDraftYAML(ctx context.Context, p authctx.Principal, datasetID string, revision *int, yamlText string) (DraftResponse, error) {
	d, err := s.GetAuthorizedDataset(ctx, p, datasetID)
	if err != nil {
		return DraftResponse{}, err
	}
	st, err := s.loadCatalogState(ctx, datasetID)
	if err != nil {
		return DraftResponse{}, err
	}
	if revision == nil || st.Revision != *revision {
		return DraftResponse{}, httputil.NewError(409, "目录已更新")
	}
	var doc query.Document
	if err = yaml.Unmarshal([]byte(yamlText), &doc); err != nil {
		return DraftResponse{}, httputil.NewError(400, err.Error())
	}
	// 计算变更指标的新版本号并校验全部启用指标公式。
	if err = versionMetrics(st.Draft, doc); err != nil {
		return DraftResponse{}, err
	}
	if err = s.validateCatalog(ctx, datasetID, doc); err != nil {
		return DraftResponse{}, err
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return DraftResponse{}, err
	}
	n, err := s.store.UpdateCatalogDraft(ctx, datasetID, data, &yamlText, st.Revision)
	if err != nil {
		return DraftResponse{}, err
	}
	if n == 0 {
		return DraftResponse{}, httputil.NewError(409, "目录已更新")
	}
	st.DraftYAML = &yamlText
	st.Draft = data
	st.Revision++
	return buildDraftResponse(d, st)
}

func (s *Service) EditSingleItem(ctx context.Context, p authctx.Principal, datasetID string, isMetric bool, in ItemEditInput) (query.Entry, error) {
	if _, err := s.GetAuthorizedDataset(ctx, p, datasetID); err != nil {
		return nil, err
	}
	st, err := s.loadCatalogState(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	var doc query.Document
	if err = json.Unmarshal(st.Draft, &doc); err != nil {
		return nil, err
	}
	// 应用单项指标或维度修改到草稿文档。
	item, err := applySingleItemEdit(&doc, isMetric, in)
	if err != nil {
		return nil, err
	}
	if err = versionMetrics(st.Draft, doc); err != nil {
		return nil, err
	}
	if err = s.validateCatalog(ctx, datasetID, doc); err != nil {
		return nil, err
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	n, err := s.store.UpdateCatalogDraft(ctx, datasetID, data, nil, st.Revision)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, httputil.NewError(409, "目录已更新")
	}
	return item, nil
}

func (s *Service) PublishDraft(ctx context.Context, p authctx.Principal, datasetID string, revision *int) (DraftState, error) {
	d, err := s.GetAuthorizedDataset(ctx, p, datasetID)
	if err != nil {
		return DraftState{}, err
	}
	st, err := s.loadCatalogState(ctx, datasetID)
	if err != nil {
		return DraftState{}, err
	}
	if revision != nil && st.Revision != *revision {
		return DraftState{}, httputil.NewError(409, "目录已更新")
	}
	if d.Batch == nil {
		return DraftState{}, httputil.NewError(400, "请导入数据")
	}
	var doc query.Document
	if err = json.Unmarshal(st.Draft, &doc); err != nil {
		return DraftState{}, err
	}
	metrics, err := doc.Active()
	if err != nil {
		return DraftState{}, err
	}
	if err = retrieval.Publish(ctx, retrieval.Collection(datasetID, st.Revision), metrics, &doc); err != nil {
		return DraftState{}, err
	}
	if err = s.store.PublishCatalog(ctx, datasetID, st.Revision); err != nil {
		return DraftState{}, err
	}
	return st, nil
}

func applySingleItemEdit(doc *query.Document, isMetric bool, in ItemEditInput) (query.Entry, error) {
	key, value, rows := "field", in.Field, &doc.Dimensions
	item := query.Entry{"name": in.Name, "description": in.Description, "aliases": in.Aliases, "enabled": in.Enabled == nil || *in.Enabled}
	if isMetric {
		if in.ID == "" || in.Formula == "" || len(in.Dimensions) == 0 {
			return nil, httputil.NewError(400, "请提供指标编号、公式和维度")
		}
		key, value, rows = "id", in.ID, &doc.Metrics
		item["formula"] = in.Formula
		item["dimensions"] = in.Dimensions
		if in.Unit != "" {
			item["unit"] = in.Unit
		}
	} else if in.Enabled == nil || !slices.Contains(query.Dimensions, in.Field) {
		return nil, httputil.NewError(400, "请提供有效维度及启用状态")
	}
	item[key] = value
	idx := slices.IndexFunc(*rows, func(v query.Entry) bool { return v[key] == value })
	if idx < 0 {
		*rows = append(*rows, item)
	} else {
		(*rows)[idx] = item
	}
	return item, nil
}

// 指标版本只在该指标的定义变化时递增。
func versionMetrics(previous []byte, doc query.Document) error {
	var old, now query.Document
	if err := json.Unmarshal(previous, &old); err != nil {
		return err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &now); err != nil {
		return err
	}
	for i, m := range now.Metrics {
		version := 1
		for _, v := range old.Metrics {
			if v["id"] == m["id"] {
				if n, ok := v["version"].(float64); ok {
					version = int(n)
				}
				delete(m, "version")
				delete(v, "version")
				if !reflect.DeepEqual(m, v) {
					version++
				}
				break
			}
		}
		doc.Metrics[i]["version"] = version
	}
	return nil
}

func catalogYAML(original *string, doc []byte) (string, error) {
	if original != nil {
		return *original, nil
	}
	data, err := yaml.JSONToYAML(doc)
	return string(data), err
}
func buildDraftResponse(d Dataset, st DraftState) (DraftResponse, error) {
	body, err := catalogYAML(st.DraftYAML, st.Draft)
	if err != nil {
		return DraftResponse{}, err
	}
	resp := DraftResponse{
		Catalog:  json.RawMessage(st.Draft),
		YAML:     body,
		Revision: st.Revision,
	}
	if st.Published != nil || d.Batch != nil {
		raw := st.Published
		if raw == nil {
			doc, err := query.DefaultDocument()
			if err != nil {
				return DraftResponse{}, err
			}
			raw, err = json.Marshal(doc)
			if err != nil {
				return DraftResponse{}, err
			}
		}
		pub, err := catalogYAML(st.PublishedYAML, raw)
		if err != nil {
			return DraftResponse{}, err
		}
		resp.Published = map[string]any{
			"catalog":  json.RawMessage(raw),
			"yaml":     pub,
			"revision": st.PublishedRevision,
			"batchId":  d.Batch,
		}
	}
	return resp, nil
}
