//go:build integration

package server

import (
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type authenticated struct{ tenant, token string }

func (a authenticated) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("X-Tenant-ID", a.tenant)
	req.AddCookie(&http.Cookie{Name: cookie, Value: a.token})
	return http.DefaultTransport.RoundTrip(req)
}
func TestMCP(t *testing.T) {
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	db := platform.Open()
	defer db.Close()
	runtime, err := agent.NewRuntime(db, agent.NewModel(), "../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, runtime)
	srv := httptest.NewServer(s.Router())
	defer srv.Close()
	ctx := t.Context()
	token, err := s.Auth.Login(ctx, platform.Env("BOOTSTRAP_USERNAME"), platform.Env("BOOTSTRAP_PASSWORD"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Auth.Logout(ctx, token)
	profile, err := s.Auth.Profile(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	tenant := profile.Memberships[0].Tenant
	var dataset string
	if err = db.App.Get(&dataset, "SELECT id FROM datasets WHERE tenant_id=? AND name LIKE 'UCI Online Retail II%' AND active_batch IS NOT NULL LIMIT 1", tenant); err != nil {
		t.Fatal(err)
	}
	cl := mcp.NewClient(&mcp.Implementation{Name: "integration", Version: "1"}, nil)
	session, err := cl.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/api/mcp", HTTPClient: &http.Client{Transport: authenticated{tenant, token}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 3 {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"get_metric_definition", map[string]any{"metricId": "units"}, "销量"},
		{"search_metadata", map[string]any{"query": "France"}, "France"},
		{"query_metrics", map[string]any{"metricId": "gross_sales", "from": "2011-11-01", "to": "2011-11-30", "filters": []query.Filter{{Field: "country", Values: []string{"France"}}}}, "31758.71"},
	} {
		item.args["datasetId"] = dataset
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: item.name, Arguments: item.args})
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(res)
		if err != nil || res.IsError || !strings.Contains(string(b), item.want) {
			t.Fatal(item.name, string(b), err)
		}
	}
}
