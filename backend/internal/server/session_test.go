//go:build integration

package server

import (
	"bytes"
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/identity"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/joho/godotenv"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
)

func TestSession(t *testing.T) {
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	d := platform.Open()
	defer d.Close()
	model, err := agent.NewModel("../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	s := New(d, model)
	if err := s.Auth.Bootstrap(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Router())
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
	var profile identity.Profile
	request("POST", "login", "", map[string]string{"username": platform.Env("BOOTSTRAP_USERNAME"), "password": platform.Env("BOOTSTRAP_PASSWORD")}, 200, &profile)
	tenant := profile.Memberships[0].Tenant
	request("GET", "conversations", "unauthorized", nil, 403, nil)
	var item struct{ ID string }
	request("POST", "conversations", tenant, nil, 201, &item)
	defer d.App.Exec("DELETE FROM conversations WHERE id=?", item.ID)
	request("PATCH", "conversations/"+item.ID, tenant, map[string]string{"title": "测试会话"}, 200, nil)
	var rows []struct{ ID, Title string }
	request("GET", "conversations", tenant, nil, 200, &rows)
	if len(rows) == 0 || rows[0].ID != item.ID || rows[0].Title != "测试会话" {
		t.Fatal(rows)
	}
	request("POST", "logout", "", nil, 204, nil)
	request("GET", "profile", "", nil, 401, nil)
	if _, err := d.Reader.Exec("UPDATE retail_lines SET quantity=quantity WHERE 0"); err == nil {
		t.Fatal("分析账号具备更新权限")
	}
}
