package main

import (
	"context"
	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/development"
	"github.com/c926694/Forgedata/backend/internal/imports"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/query"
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
	rt, err := agent.NewRuntime(d, agent.NewModel(), "../skills")
	if err != nil {
		log.Fatal(err)
	}
	mux.HandleFunc(agent.Evaluation, rt.Evaluate)
	runner := development.Runner{Engine: query.Engine{DB: d}}
	mux.Handle(development.Task, runner)
	mux.Handle(development.Clock, runner)
	scheduler := asynq.NewScheduler(imports.Queue(), nil)
	if _, err := scheduler.Register("@every 1m", asynq.NewTask(development.Clock, nil)); err != nil {
		log.Fatal(err)
	}
	if err := scheduler.Start(); err != nil {
		log.Fatal(err)
	}
	defer scheduler.Shutdown()
	mux.Handle(imports.Task, imports.Worker{DB: d.App})
	server := asynq.NewServer(imports.Queue(), asynq.Config{Concurrency: 2})
	if err := server.Run(mux); err != nil {
		log.Fatal(err)
	}
}
