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

	if err := database.Migrate(db); err != nil {
		_ = database.Close(db)
		log.Fatal("migration failed")
	}
	if err := database.MigrateForward(db); err != nil {
		_ = database.Close(db)
		log.Fatal("forward migration failed")
	}
	if err := database.Close(db); err != nil {
		log.Fatal("database close failed")
	}
	log.Print("migration completed")
}
