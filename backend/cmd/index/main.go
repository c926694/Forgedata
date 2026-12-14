package main

import (
	"context"
	"log"

	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/mysql"
	"github.com/c926694/Forgedata/backend/internal/modules/retrieval"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := mysql.Connect(cfg.MySQL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := retrieval.Catalog(ctx); err != nil {
		log.Fatal(err)
	}
	var batches []string
	if err := db.App.Select(&batches, "SELECT active_batch FROM datasets WHERE active_batch IS NOT NULL"); err != nil {
		log.Fatal(err)
	}
	for _, b := range batches {
		if err := retrieval.Values(ctx, db.App, b); err != nil {
			log.Fatal(err)
		}
		log.Println("完成索引", b)
	}
}
