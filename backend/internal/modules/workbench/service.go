package workbench

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"

	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/google/uuid"
)

type Service struct {
	store  *Store
	engine query.Engine
	agent  *agent.Runtime
	cfg    config.Config
}

func NewService(store *Store, engine query.Engine, runtime *agent.Runtime, cfg config.Config) *Service {
	return &Service{store: store, engine: engine, agent: runtime, cfg: cfg}
}

func (s *Service) ListSources(ctx context.Context, p authctx.Principal, datasetID string) ([]query.SourceDescriptor, error) {
	if err := s.ensureDatasetReadable(ctx, p, datasetID); err != nil {
		return nil, err
	}
	scope, err := s.engine.Scope(ctx, p, datasetID)
	if err != nil {
		return nil, err
	}
	return query.Sources(scope), nil
}

func (s *Service) ListScripts(ctx context.Context, p authctx.Principal, datasetID string) ([]SavedQuery, error) {
	rows, err := s.store.ListQueries(ctx, p.Tenant, p.Account, datasetID)
	if err != nil {
		return nil, err
	}
	result := []SavedQuery{}
	for _, r := range rows {
		if r.Dataset != nil {
			if _, ok := p.Scope(*r.Dataset); !ok {
				continue
			}
		}
		result = append(result, r)
	}
	return result, nil
}

func (s *Service) SaveScript(ctx context.Context, p authctx.Principal, in SaveScriptInput) (string, error) {
	if in.Dataset != nil {
		if err := s.ensureDatasetReadable(ctx, p, *in.Dataset); err != nil {
			return "", err
		}
	}
	id := uuid.NewString()
	err := s.store.InsertScript(ctx, id, p.Tenant, p.Account, in.Dataset, in.Name, in.SQL)
	return id, err
}

func (s *Service) ExecuteSQL(ctx context.Context, p authctx.Principal, in ExecuteSQLInput) (query.Table, error) {
	scope, err := s.engine.Scope(ctx, p, in.Dataset)
	if err != nil {
		return query.Table{}, httputil.NewError(403, "数据集不可用")
	}
	table, err := s.engine.Execute(ctx, scope, in.SQL)
	if err != nil {
		return query.Table{}, httputil.NewError(400, err.Error())
	}
	if err = s.store.InsertQueryHistory(ctx, uuid.NewString(), p.Tenant, p.Account, in.Dataset, in.SQL, len(table.Rows), table.Elapsed); err != nil {
		return query.Table{}, err
	}
	return table, nil
}

func (s *Service) SaveCard(ctx context.Context, p authctx.Principal, runID string, in Card) (string, error) {
	statements := []string{}
	if runID != "" {
		// 从已保存的问数运行记录提取可刷新 SQL 语句。
		ds, stmts, err := s.extractRunStatements(ctx, p, runID)
		if err != nil {
			return "", err
		}
		in.Dataset = &ds
		statements = stmts
	} else if in.SQL != "" {
		statements = append(statements, in.SQL)
	}
	if in.Dataset == nil || len(statements) == 0 {
		return "", httputil.NewError(400, "需要可刷新的查询结果")
	}
	scope, err := s.engine.Scope(ctx, p, *in.Dataset)
	if err != nil {
		return "", err
	}
	for _, stmt := range statements {
		if err = s.engine.Check(ctx, scope, stmt); err != nil {
			return "", httputil.NewError(400, err.Error())
		}
	}
	raw, err := json.Marshal(statements)
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	err = s.store.InsertCard(ctx, id, p.Tenant, p.Account, *in.Dataset, in.Board, in.Title, in.Chart, in.Shared, raw, scope.Revision)
	return id, err
}

func (s *Service) extractRunStatements(ctx context.Context, p authctx.Principal, runID string) (string, []string, error) {
	records, err := s.agent.Records(ctx, p, runID, "")
	if err != nil {
		return "", nil, err
	}
	if len(records) == 0 {
		return "", nil, httputil.NewError(404, "找不到回答")
	}
	statements := []string{}
	var evidence []agent.Evidence
	if err = json.Unmarshal(records[0].Evidence, &evidence); err != nil {
		return "", nil, err
	}
	for _, ev := range evidence {
		statements = append(statements, ev.SQL)
	}
	if len(statements) == 0 {
		var result agent.Result
		if err = json.Unmarshal(records[0].Result, &result); err != nil {
			return "", nil, err
		}
		if result.SQL != "" {
			statements = append(statements, result.SQL)
		}
	}
	return records[0].DatasetID, statements, nil
}

func (s *Service) ListCards(ctx context.Context, p authctx.Principal) ([]Card, error) {
	rows, err := s.store.ListVisibleCards(ctx, p.Tenant, p.Account, "")
	if err != nil {
		return nil, err
	}
	return filterVisibleCards(p, rows), nil
}

func (s *Service) QueryCard(ctx context.Context, p authctx.Principal, cardID string, in QueryCardInput) (any, error) {
	rows, err := s.store.ListVisibleCards(ctx, p.Tenant, p.Account, cardID)
	if err != nil {
		return nil, err
	}
	visible := filterVisibleCards(p, rows)
	if len(visible) == 0 {
		return nil, httputil.NewError(404, "卡片不存在")
	}
	row := visible[0]
	if row.Campaign != nil {
		return s.campaignCardTable(*row.Campaign)
	}
	scope, err := s.engine.Scope(ctx, p, *row.Dataset)
	if err != nil {
		return nil, err
	}
	scope.From, scope.To, scope.Filter = in.From, in.To, in.Filter
	var statements []string
	if err = json.Unmarshal(row.Statements, &statements); err != nil {
		return nil, err
	}
	tables := make([]query.Table, 0, len(statements))
	for _, stmt := range statements {
		t, err := s.engine.Execute(ctx, scope, stmt)
		if err != nil {
			return nil, err
		}
		tables = append(tables, t)
	}
	if len(tables) == 1 {
		return tables[0], nil
	}
	return map[string]any{"kind": "query_tables", "tables": tables}, nil
}

func (s *Service) DeleteCard(ctx context.Context, p authctx.Principal, cardID string) error {
	return s.store.DeleteCard(ctx, p.Tenant, p.Account, cardID)
}

func (s *Service) UpdateCard(ctx context.Context, p authctx.Principal, cardID string, in Card) error {
	return s.store.UpdateCard(ctx, p.Tenant, p.Account, cardID, in)
}

func (s *Service) BoardAction(ctx context.Context, p authctx.Principal, in BoardActionInput) error {
	return s.store.BatchBoardAction(ctx, p.Tenant, p.Account, in.Board, in.Action)
}

func (s *Service) ReorderCards(ctx context.Context, p authctx.Principal, in ReorderCardsInput) error {
	rows, err := s.store.FindCardPair(ctx, p.Tenant, p.Account, in.ID, in.Target)
	if err != nil {
		return err
	}
	if len(rows) != 2 || rows[0].Board != rows[1].Board {
		return httputil.NewError(400, "请选择同一看板的两张卡片")
	}
	return s.store.SwapCardPositions(ctx, rows[0], rows[1])
}

func (s *Service) loadCampaigns() ([]Campaign, error) {
	path := os.Getenv("CAMPAIGNS_FILE")
	if path == "" {
		path = s.cfg.CampaignsFile
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return []Campaign{}, nil
	}
	if err != nil {
		return nil, err
	}
	var rows []Campaign
	err = json.Unmarshal(data, &rows)
	return rows, err
}

func (s *Service) ListCampaigns() ([]Campaign, error) {
	rows, err := s.loadCampaigns()
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Products = nil
		rows[i].Audiences = nil
	}
	return rows, nil
}

func (s *Service) CampaignDetail(id string, audiences bool) ([]map[string]any, error) {
	rows, err := s.loadCampaigns()
	if err != nil {
		return nil, err
	}
	for _, item := range rows {
		if item.ID != id {
			continue
		}
		if audiences {
			return item.Audiences, nil
		}
		return item.Products, nil
	}
	return nil, httputil.NewError(404, "活动不存在")
}

func (s *Service) SaveCampaignCard(ctx context.Context, p authctx.Principal, campaignID, board string) (string, error) {
	if _, err := s.CampaignDetail(campaignID, false); err != nil {
		return "", err
	}
	id := uuid.NewString()
	err := s.store.InsertCampaignCard(ctx, id, p.Tenant, p.Account, board, "活动 "+campaignID+" 核销商品", campaignID)
	return id, err
}

func (s *Service) AnalyzeCampaign(ctx context.Context, in AnalyzeCampaignInput) (AnalyzeCampaignOutput, error) {
	rows, err := s.loadCampaigns()
	if err != nil {
		return AnalyzeCampaignOutput{}, err
	}
	if len(rows) == 0 {
		return AnalyzeCampaignOutput{}, httputil.NewError(400, "请导入活动数据")
	}
	for i := range rows {
		rows[i].Products = rows[i].Products[:min(3, len(rows[i].Products))]
	}
	var out AnalyzeCampaignOutput
	if err = s.agent.Campaign(ctx, map[string]any{"question": in.Question, "current": in.Current, "campaigns": rows, "previous": in.Previous}, &out); err != nil {
		return AnalyzeCampaignOutput{}, err
	}
	for _, row := range rows {
		if row.ID == out.Campaign {
			return out, nil
		}
	}
	return AnalyzeCampaignOutput{}, httputil.NewError(502, "模型未选中有效活动")
}

func (s *Service) campaignCardTable(campaignID string) (query.Table, error) {
	products, err := s.CampaignDetail(campaignID, false)
	if err != nil {
		return query.Table{}, err
	}
	table := query.Table{Kind: "combined_query", Source: "campaigns", Rows: products, Metrics: []query.Metric{}}
	for _, pair := range [][2]string{{"product", "商品"}, {"sku", "商品编号"}, {"units", "销量"}, {"matched", "匹配件数"}, {"remaining", "未匹配件数"}, {"orders", "匹配订单"}} {
		table.Columns = append(table.Columns, query.Column{Key: pair[0], Label: pair[1]})
	}
	return table, nil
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

func filterVisibleCards(p authctx.Principal, rows []Card) []Card {
	visible := rows[:0]
	for _, row := range rows {
		if row.Dataset != nil {
			if _, ok := p.Scope(*row.Dataset); !ok {
				continue
			}
		}
		row.Owned = row.Account == p.Account
		visible = append(visible, row)
	}
	return visible
}
