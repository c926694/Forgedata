//go:build integration

package bootstrap

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/c926694/Forgedata/backend/internal/middleware"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type authenticated struct{ tenant, token string }

func (a authenticated) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("X-Tenant-ID", a.tenant)
	req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: a.token})
	return http.DefaultTransport.RoundTrip(req)
}

func TestMCP(t *testing.T) {
	app := openTestApp(t)
	srv := httptest.NewServer(app.Router())
	defer srv.Close()
	ctx := t.Context()
	token, profile, err := app.Modules.Identity.Login(ctx, "127.0.0.1", app.Config.Admin.Username, app.Config.Admin.Password)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Modules.Identity.Logout(ctx, token)
	tenant := profile.Memberships[0].Tenant
	var dataset string
	if err = app.DB.App.Get(&dataset, "SELECT id FROM datasets WHERE tenant_id=? AND name LIKE 'UCI Online Retail II%' AND active_batch IS NOT NULL LIMIT 1", tenant); err != nil {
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
