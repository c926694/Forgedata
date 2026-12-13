package server

import (
	"context"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/c926694/Forgedata/backend/internal/retrieval"
	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
)

type searchInput struct {
	Dataset string `json:"datasetId"`
	Query   string `json:"query"`
}
type metricInput struct {
	Dataset string `json:"datasetId"`
	Metric  string `json:"metricId"`
}

func (s *Server) mcp(c *gin.Context) {
	p := principal(c)
	engine := s.Agent.Engine
	srv := mcp.NewServer(&mcp.Implementation{Name: "forgedata", Version: "1.0.0"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "search_metadata", Description: "检索授权的指标、字段和取值"}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchInput) (*mcp.CallToolResult, retrieval.Matches, error) {
		scope, err := engine.Scope(ctx, p, in.Dataset)
		if err != nil {
			return nil, retrieval.Matches{}, err
		}
		out, err := retrieval.Search(ctx, scope, in.Query)
		return nil, out, err
	})
	mcp.AddTool(srv, &mcp.Tool{Name: "get_metric_definition", Description: "读取指标定义"}, func(ctx context.Context, _ *mcp.CallToolRequest, in metricInput) (*mcp.CallToolResult, query.Metric, error) {
		scope, err := engine.Scope(ctx, p, in.Dataset)
		if err != nil {
			return nil, query.Metric{}, err
		}
		m, err := scope.Definition(in.Metric)
		return nil, m, err
	})
	mcp.AddTool(srv, &mcp.Tool{Name: "query_metrics", Description: "执行参数化指标查询"}, func(ctx context.Context, _ *mcp.CallToolRequest, in query.Plan) (*mcp.CallToolResult, query.Table, error) {
		scope, err := engine.Scope(ctx, p, in.DatasetID)
		if err != nil {
			return nil, query.Table{}, err
		}
		t, err := engine.Metric(ctx, scope, in)
		return nil, t, err
	})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	h.ServeHTTP(c.Writer, c.Request)
}
