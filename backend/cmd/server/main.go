package main

import (
	"context"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/c926694/Forgedata/backend/internal/server"
	"log"
)

func main() {
	db := platform.Open()
	defer db.Close()
	app := server.New(db)
	if err := app.Auth.Bootstrap(context.Background()); err != nil {
		log.Fatal(err)
	}
	log.Fatal(app.Router().Run("127.0.0.1:24100"))
}
