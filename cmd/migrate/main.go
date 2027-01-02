package main

import (
	"log"

	"github.com/ganiramadhan/starter-go/internal/config"
	"github.com/ganiramadhan/starter-go/internal/platform/database"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	db, err := database.Connect(database.Config(cfg.Database))
	if err != nil {
		log.Fatal("database connection failed")
	}

	if err := database.MigrateAll(db); err != nil {
		_ = database.Close(db)
		log.Fatalf("migration failed: %v", err)
	}
	if err := database.Close(db); err != nil {
		log.Fatal("database close failed")
	}
	log.Print("migration completed")
}
