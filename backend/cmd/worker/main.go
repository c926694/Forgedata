package main

import (
	"context"
	"github.com/c926694/Forgedata/backend/internal/imports"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/retrieval"
	"github.com/hibiken/asynq"
	"log"
)

func main() {
	d := platform.Open()
	defer d.Close()
	if err := retrieval.Catalog(context.Background()); err != nil {
		log.Fatal(err)
	}
	mux := asynq.NewServeMux()
	mux.Handle(imports.Task, imports.Worker{DB: d.App})
	server := asynq.NewServer(imports.Queue(), asynq.Config{Concurrency: 2})
	if err := server.Run(mux); err != nil {
		log.Fatal(err)
	}
}
