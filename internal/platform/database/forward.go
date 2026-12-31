package database

import (
	"context"
	"embed"
	"time"

	"gorm.io/gorm"
)

var forwardMigrations embed.FS

func MigrateForward(db *gorm.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(748194603)").Error; err != nil {
			return err
		}
		sql, err := forwardMigrations.ReadFile("migrations/000001_users_list_index.up.sql")
		if err != nil {
			return err
		}
		return tx.Exec(string(sql)).Error
	})
}
