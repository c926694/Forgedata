package main

import (
	"context"
	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/server"
	"log"
)

func main() {
	db := platform.Open()
	defer db.Close()
	runtime, err := agent.NewRuntime(db, agent.NewModel(), "../skills")
	if err != nil {
		log.Fatal(err)
	}
	app := server.New(db, runtime)
	if err := app.Auth.Bootstrap(context.Background()); err != nil {
		log.Fatal(err)
	}
	log.Fatal(app.Router().Run("127.0.0.1:24100"))
}
