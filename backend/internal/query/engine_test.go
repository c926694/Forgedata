package query

import "testing"

func TestMarketingScope(t *testing.T) {
	for name := range Marketing {
		stmt := "SELECT COUNT(*) FROM " + name
		restricted := Scope{Stores: []string{"Japan"}}
		if _, err := restricted.Inspect(stmt); err == nil {
			t.Fatal(name)
		}
		public := Scope{Domain: "营销"}
		if _, err := public.Inspect(stmt); err != nil {
			t.Fatal(err)
		}
	}
	s := Scope{Domain: "营销"}
	if _, err := s.Inspect("SELECT * FROM retail_lines"); err == nil {
		t.Fatal("跨业务域查询")
	}
}
func TestReadOnly(t *testing.T) {
	for _, q := range []string{"DELETE FROM retail_lines", "SELECT * FROM forgedata.retail_lines", "SELECT * FROM accounts", "SELECT sleep(1) FROM retail_lines", "SELECT * FROM retail_lines FOR UPDATE", "SELECT * FROM retail_lines; SELECT 1", "SELECT (SELECT count(*) FROM accounts) FROM retail_lines"} {
		if _, err := Inspect(q); err == nil {
			t.Fatal(q)
		}
	}
	for _, m := range Metrics {
		if _, err := Inspect("SELECT " + m.Formula + " AS value FROM retail_lines"); err != nil {
			t.Fatal(m.ID, err)
		}
	}
}
