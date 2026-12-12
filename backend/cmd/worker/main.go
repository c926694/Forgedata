package main

import (
	"context"
	"github.com/c926694/Forgedata/backend/internal/imports"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/retrieval"
	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"log"
	"net/http"
)

func main() {
	d := platform.Open()
	defer d.Close()
	go func() { log.Fatal(http.ListenAndServe("127.0.0.1:24101", promhttp.Handler())) }()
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
