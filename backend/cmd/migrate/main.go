package main

import (
	"context"
	"log"
	"time"

	"bmsp-soar-middleware/internal/config"
	"bmsp-soar-middleware/internal/platform/database"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("invalid environment configuration")
	}
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("could not configure database")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if database.Migrate(ctx, db) != nil {
		log.Fatal("could not create webhook schema; check database connection and permissions")
	}
	log.Print("webhook schema ready")
}
