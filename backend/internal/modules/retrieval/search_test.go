//go:build integration

package retrieval

import (
	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/mysql"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"testing"
)

func TestRetrieval(t *testing.T) {
	cfg, err := config.Load("../../../../.env")
	if err != nil {
		t.Fatal(err)
	}
	db, err := mysql.Connect(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var scope query.Scope
	if err := db.App.Get(&scope.Batch, "SELECT active_batch FROM datasets WHERE name LIKE 'UCI Online Retail II%' AND active_batch IS NOT NULL LIMIT 1"); err != nil {
		t.Fatal(err)
	}
	scope.Stores = []string{"France"}
	matches, err := Search(t.Context(), scope, "France Japan 国家销量")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches.Metrics) == 0 || len(matches.Fields) == 0 || len(matches.Values) == 0 {
		t.Fatal(matches)
	}
	for _, hit := range matches.Values {
		if hit["store"] != "France" {
			t.Fatal(hit)
		}
	}
	t.Log(matches.Metrics[0], matches.Fields[0], matches.Values[0])
}
