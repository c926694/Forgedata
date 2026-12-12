package main

import (
	"github.com/c926694/Forgedata/backend/internal/imports"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/hibiken/asynq"
	"log"
)

func main() {
	d := platform.Open()
	defer d.Close()
	mux := asynq.NewServeMux()
	mux.Handle(imports.Task, imports.Worker{DB: d.App})
	server := asynq.NewServer(imports.Queue(), asynq.Config{Concurrency: 2})
	if err := server.Run(mux); err != nil {
		log.Fatal(err)
	}
}
