//go:build integration

package bootstrap

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/modules/catalog"
	"github.com/c926694/Forgedata/backend/internal/modules/development"
	"github.com/c926694/Forgedata/backend/internal/modules/workbench"
	"github.com/c926694/Forgedata/backend/internal/modules/workspace"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

func openTestApp(t *testing.T) *App {
	t.Helper()
	cfg, err := config.Load("../../../.env")
	if err != nil {
		t.Fatal(err)
	}
	cfg.SkillsDir = "../../../skills"
	app, err := New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	return app
}

func TestSession(t *testing.T) {
	app := openTestApp(t)
	if err := app.Modules.Identity.Bootstrap(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Router())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	cl := http.Client{Jar: jar}
	request := func(method, path, tenant string, body any, status int, out any) {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r, err := http.NewRequest(method, srv.URL+"/api/"+path, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Tenant-ID", tenant)
		res, err := cl.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s: %d", path, res.StatusCode)
		}
		if out != nil {
			if err = json.NewDecoder(res.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
	}

	request("GET", "profile", "", nil, 401, nil)
	var profile authctx.Profile
	request("POST", "login", "", map[string]string{"username": app.Config.Admin.Username, "password": app.Config.Admin.Password}, 200, &profile)
	tenant := profile.Memberships[0].Tenant
	request("GET", "conversations", "unauthorized", nil, 403, nil)
	var item struct{ ID string }
	request("POST", "conversations", tenant, nil, 201, &item)
	defer app.DB.App.Exec("DELETE FROM conversations WHERE id=?", item.ID)
	request("PATCH", "conversations/"+item.ID, tenant, map[string]string{"title": "测试会话"}, 200, nil)
	var rows []struct{ ID, Title string }
	request("GET", "conversations", tenant, nil, 200, &rows)
	if len(rows) == 0 || rows[0].ID != item.ID || rows[0].Title != "测试会话" {
		t.Fatal(rows)
	}
	var ds struct{ ID string }
	request("POST", "admin/datasets", tenant, map[string]string{"name": "目录验证" + item.ID, "source": "UCI Online Retail II"}, 201, &ds)
	defer app.DB.App.Exec("DELETE FROM datasets WHERE id=?", ds.ID)
	defer app.DB.App.Exec("DELETE FROM catalogs WHERE dataset_id=?", ds.ID)
	defer app.DB.App.Exec("DELETE FROM proposals WHERE dataset_id=?", ds.ID)
	var batch string
	if err := app.DB.App.Get(&batch, "SELECT active_batch FROM datasets WHERE tenant_id=? AND active_batch IS NOT NULL AND name LIKE 'UCI Online Retail II%' LIMIT 1", tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.App.Exec("UPDATE datasets SET active_batch=? WHERE id=?", batch, ds.ID); err != nil {
		t.Fatal(err)
	}
	t.Run("跨会话筛选与评价", func(t *testing.T) {
		dataset := ds.ID
		u, err := url.Parse(srv.URL + "/api/profile")
		if err != nil {
			t.Fatal(err)
		}
		current, err := app.Modules.Identity.ProfileBySession(t.Context(), jar.Cookies(u)[0].Value)
		if err != nil {
			t.Fatal(err)
		}
		p, err := current.Authorize(tenant)
		if err != nil {
			t.Fatal(err)
		}
		request("PUT", "preferences", tenant, map[string]string{"datasetId": dataset, "name": "country", "value": "France"}, 200, nil)
		defer request("DELETE", "preferences/"+dataset+"/country", tenant, nil, 204, nil)
		var settings []struct{ Value string }
		request("GET", "preferences", tenant, nil, 200, &settings)
		if len(settings) == 0 || settings[0].Value != "France" {
			t.Fatal(settings)
		}
		result, err := app.Modules.Agent.Run(t.Context(), p, agent.Request{ConversationID: item.ID, DatasetID: dataset, Question: "按默认筛选条件查询订单数量"}, nil)
		if err != nil || result.Status != "succeeded" || !strings.Contains(result.SQL, "France") {
			t.Fatal(result, err)
		}
		defer app.DB.App.Exec("DELETE FROM runs WHERE id=?", result.ID)
		path := "runs/" + result.ID
		request("POST", path+"/feedback", tenant, workspace.Feedback{Rating: 1, Reason: "符合预期"}, 200, nil)
		defer app.DB.App.Exec("DELETE FROM feedback WHERE run_id=?", result.ID)
		var evidence struct{ Feedback workspace.Feedback }
		request("GET", path+"/evidence", tenant, nil, 200, &evidence)
		if evidence.Feedback.Rating != 1 {
			t.Fatal(evidence)
		}
	})
	path := "datasets/" + ds.ID
	var row catalog.Proposal
	request("POST", path+"/catalog-proposals", tenant, nil, 201, &row)
	proposal := path + "/catalog-proposals/" + row.ID
	request("POST", proposal+"/turn", tenant, map[string]any{"text": "为 orders 添加别名 成交单数，保留原有别名", "version": 1}, 200, nil)
	request("GET", proposal, tenant, nil, 200, &row)
	if !row.Ready || !strings.Contains(row.YAML, "成交单数") {
		t.Fatal(row.Messages)
	}
	request("POST", proposal+"/submit", tenant, map[string]int{"version": row.Version}, 200, &row)
	request("POST", "admin/"+proposal+"/review", tenant, map[string]any{"version": row.Version, "decision": "accept", "revision": 0}, 200, &row)
	var result json.RawMessage
	request("GET", "catalog/"+ds.ID, tenant, nil, 200, &result)
	if strings.Contains(string(result), "成交单数") {
		t.Fatal("草稿提前生效")
	}
	request("POST", "admin/"+path+"/publish", tenant, map[string]int{"revision": 1}, 200, nil)
	request("GET", "catalog/"+ds.ID, tenant, nil, 200, &result)
	if !strings.Contains(string(result), "成交单数") {
		t.Fatal("发布后未找到别名")
	}
	metric := map[string]any{"id": "units", "formula": "SUM(quantity)", "dimensions": []string{"country"}, "name": "含退货销量", "description": "交易净件数", "aliases": []string{"净件数"}}
	var edited struct{ Version int }
	for range 2 {
		request("PUT", "admin/"+path+"/metric", tenant, metric, 200, &edited)
		if edited.Version != 2 {
			t.Fatal(edited)
		}
	}
	dimension := map[string]any{"field": "country", "name": "交易市场", "description": "交易所属市场", "aliases": []string{"市场"}, "enabled": true}
	request("PUT", "admin/"+path+"/dimension", tenant, dimension, 200, nil)
	dimension["enabled"] = false
	request("PUT", "admin/"+path+"/dimension", tenant, dimension, 400, nil)
	request("GET", "admin/"+path+"/catalog-draft", tenant, nil, 200, &result)
	if !strings.Contains(string(result), "交易市场") {
		t.Fatal("缺少维度变更")
	}
	var draft struct {
		YAML     string
		Revision int
	}
	if err := json.Unmarshal(result, &draft); err != nil {
		t.Fatal(err)
	}
	original := "# 交易市场目录说明\n" + draft.YAML
	request("PUT", "admin/"+path+"/catalog-draft", tenant, map[string]any{"revision": draft.Revision, "yaml": original}, 200, nil)
	request("GET", "admin/"+path+"/catalog-draft", tenant, nil, 200, &draft)
	if draft.YAML != original {
		t.Fatal("草稿未保留 YAML 原文")
	}
	var job struct{ ID string }
	request("POST", "admin/development/save", tenant, map[string]any{"datasetId": ds.ID, "name": "订单计数", "layer": "ads", "sql": "SELECT COUNT(*) AS total FROM retail_lines"}, 201, &job)
	defer app.DB.App.Exec("DELETE FROM jobs WHERE id=?", job.ID)
	request("POST", "admin/development/action", tenant, map[string]any{"id": job.ID, "action": "publish", "day": "2011-11-01"}, 200, nil)
	attempt := uuid.NewString()
	if _, err := app.DB.App.Exec("INSERT INTO attempts(id,job_id,business_day,state) VALUES(?,?,'2011-11-01','queued')", attempt, job.ID); err != nil {
		t.Fatal(err)
	}
	defer app.DB.App.Exec("DELETE FROM attempts WHERE id=?", attempt)
	runner := app.Modules.Development.Runner()
	if err := runner.ProcessTask(t.Context(), asynq.NewTask(development.Task, []byte(attempt))); err != nil {
		t.Fatal(err)
	}
	request("GET", "admin/development/"+ds.ID+"/assets", tenant, nil, 200, &result)
	if !strings.Contains(string(result), "total") {
		t.Fatal(string(result))
	}
	statement := "SELECT total FROM job_" + strings.ReplaceAll(job.ID, "-", "")
	request("POST", "sql/execute", tenant, map[string]string{"datasetId": ds.ID, "sql": statement}, 200, &result)
	defer app.DB.App.Exec("DELETE FROM queries WHERE dataset_id=?", ds.ID)
	if !strings.Contains(string(result), "1062984") {
		t.Fatal(string(result))
	}
	var member struct{ ID string }
	request("POST", "admin/members", tenant, map[string]any{"username": item.ID, "displayName": "评测服务", "role": "service", "password": uuid.NewString(), "grants": map[string][]string{ds.ID: {"France"}}}, 200, &member)
	defer app.DB.App.Exec("DELETE FROM accounts WHERE id=?", member.ID)
	request("GET", "admin/members", tenant, nil, 200, &result)
	request("POST", "admin/members/"+member.ID+"/token", tenant, nil, 200, &result)
	request("POST", "admin/governance/assign", tenant, map[string]string{"datasetId": ds.ID, "asset": "job_" + strings.ReplaceAll(job.ID, "-", ""), "domain": "数据开发", "process": "验证", "owner": member.ID}, 204, nil)
	defer app.DB.App.Exec("DELETE FROM assignments WHERE owner=?", member.ID)
	request("GET", "admin/governance/"+ds.ID, tenant, nil, 200, &result)
	var application struct{ ID string }
	request("POST", "access", tenant, map[string]any{"datasetId": ds.ID, "stores": []string{"France"}, "reason": "验证退回流程"}, 201, &application)
	defer app.DB.App.Exec("DELETE FROM access_requests WHERE id=?", application.ID)
	request("GET", "access", tenant, nil, 200, &result)
	request("POST", "access/"+application.ID, tenant, map[string]bool{"approve": false}, 204, nil)
	request("GET", "admin/audit", tenant, nil, 200, &result)
	request("DELETE", "admin/members/"+member.ID, tenant, nil, 200, nil)
	t.Setenv("CAMPAIGNS_FILE", "../../../.local/campaigns.json")
	request("GET", "campaigns", tenant, nil, 200, &result)
	var campaigns []workbench.Campaign
	if err := json.Unmarshal(result, &campaigns); err != nil || len(campaigns) != 27 || campaigns[0].Matched != 371 {
		t.Fatal(err, len(campaigns))
	}
	request("GET", "campaigns/13/audiences", tenant, nil, 200, &result)
	request("POST", "campaigns/analyze", tenant, map[string]string{"question": "哪场活动匹配核销件数最多？"}, 200, &result)
	if !strings.Contains(string(result), "371") {
		t.Fatal(string(result))
	}
	board := uuid.NewString()
	defer app.DB.App.Exec("DELETE FROM cards WHERE board=? AND tenant_id=?", board, tenant)
	var cc, sc struct{ ID string }
	request("POST", "campaigns/13/cards", tenant, map[string]string{"board": board}, 201, &cc)
	request("POST", "sql/cards", tenant, map[string]string{"board": board, "title": "销量", "chart": "table", "datasetId": ds.ID, "sql": "SELECT SUM(IF(quantity>0,quantity,0)) AS units FROM retail_lines"}, 201, &sc)
	request("GET", "cards", tenant, nil, 200, &result)
	request("POST", "cards/"+cc.ID+"/query", tenant, map[string]any{}, 200, &result)
	if !strings.Contains(string(result), "matched") {
		t.Fatal("缺少核销数据")
	}
	request("POST", "cards/"+sc.ID+"/query", tenant, map[string]any{"filter": map[string]any{"field": "country", "values": []string{"Japan"}}}, 200, &result)
	if !strings.Contains(string(result), "33327") {
		t.Fatal(string(result))
	}
	request("POST", "cards/reorder", tenant, map[string]string{"id": sc.ID, "target": cc.ID}, 204, nil)
	request("POST", "boards/update", tenant, map[string]string{"action": "share", "board": board}, 204, nil)
	request("POST", "boards/update", tenant, map[string]string{"action": "delete", "board": board}, 204, nil)
	var local struct{ SQL string }
	request("POST", "sql/suggest", tenant, map[string]any{"question": "计算销量总和", "columns": []string{"销量"}}, 200, &local)
	if !strings.Contains(strings.ToLower(local.SQL), "results") {
		t.Fatal(local.SQL)
	}
	var script struct{ ID string }
	request("POST", "sql/scripts", tenant, map[string]string{"name": "结果汇总", "sql": local.SQL}, 201, &script)
	defer app.DB.App.Exec("DELETE FROM queries WHERE id=?", script.ID)
	request("GET", "sql/scripts", tenant, nil, 200, &result)
	if !strings.Contains(string(result), script.ID) {
		t.Fatal("未返回结果脚本")
	}
	request("POST", "logout", "", nil, 204, nil)
	request("GET", "profile", "", nil, 401, nil)
	if _, err := app.DB.Reader.Exec("UPDATE retail_lines SET quantity=quantity WHERE 0"); err == nil {
		t.Fatal("分析账号具备更新权限")
	}
}
