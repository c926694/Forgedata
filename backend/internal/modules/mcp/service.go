package mcp

import (
	"context"

	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/c926694/Forgedata/backend/internal/modules/retrieval"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type searchInput struct {
	Dataset string `json:"datasetId"`
	Query   string `json:"query"`
}

type metricInput struct {
	Dataset string `json:"datasetId"`
	Metric  string `json:"metricId"`
}

type Service struct {
	engine query.Engine
}

func NewService(engine query.Engine) *Service {
	return &Service{engine: engine}
}

func (s *Service) NewServer(p authctx.Principal) *sdk.Server {
	srv := sdk.NewServer(&sdk.Implementation{Name: "forgedata", Version: "1.0.0"}, nil)
	sdk.AddTool(srv, &sdk.Tool{Name: "search_metadata", Description: "检索授权的指标、字段和取值"}, func(ctx context.Context, _ *sdk.CallToolRequest, in searchInput) (*sdk.CallToolResult, retrieval.Matches, error) {
		scope, err := s.engine.Scope(ctx, p, in.Dataset)
		if err != nil {
			return nil, retrieval.Matches{}, err
		}
		out, err := retrieval.Search(ctx, scope, in.Query)
		return nil, out, err
	})
	sdk.AddTool(srv, &sdk.Tool{Name: "get_metric_definition", Description: "读取指标定义"}, func(ctx context.Context, _ *sdk.CallToolRequest, in metricInput) (*sdk.CallToolResult, query.Metric, error) {
		scope, err := s.engine.Scope(ctx, p, in.Dataset)
		if err != nil {
			return nil, query.Metric{}, err
		}
		m, err := scope.Definition(in.Metric)
		return nil, m, err
	})
	sdk.AddTool(srv, &sdk.Tool{Name: "query_metrics", Description: "执行参数化指标查询"}, func(ctx context.Context, _ *sdk.CallToolRequest, in query.Plan) (*sdk.CallToolResult, query.Table, error) {
		scope, err := s.engine.Scope(ctx, p, in.DatasetID)
		if err != nil {
			return nil, query.Table{}, err
		}
		t, err := s.engine.Metric(ctx, scope, in)
		return nil, t, err
	})
	return srv
}
