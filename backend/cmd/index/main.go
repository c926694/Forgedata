package main

import (
	"context"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/retrieval"
	"log"
)

func main() {
	d := platform.Open()
	defer d.Close()
	ctx := context.Background()
	if err := retrieval.Catalog(ctx); err != nil {
		log.Fatal(err)
	}
	var batches []string
	if err := d.App.Select(&batches, "SELECT active_batch FROM datasets WHERE active_batch IS NOT NULL"); err != nil {
		log.Fatal(err)
	}
	for _, b := range batches {
		if err := retrieval.Values(ctx, d.App, b); err != nil {
			log.Fatal(err)
		}
		log.Println("完成索引", b)
	}
}
