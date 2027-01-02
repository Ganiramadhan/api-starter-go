package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

//go:embed migrations/*.up.sql
var forwardMigrations embed.FS

// MigrateAll serializes schema changes across application instances.
func MigrateAll(db *gorm.DB) error {
	return withMigrationLock(db, func(tx *gorm.DB) error {
		if err := Migrate(tx); err != nil {
			return err
		}
		return applyForward(tx)
	})
}

func withMigrationLock(db *gorm.DB, run func(*gorm.DB) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(748194603)").Error; err != nil {
			return fmt.Errorf("acquire migration lock: %w", err)
		}
		return run(tx)
	})
}

func applyForward(tx *gorm.DB) error {
	if err := tx.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, checksum text, applied_at timestamptz NOT NULL DEFAULT now())`).Error; err != nil {
		return fmt.Errorf("create migration ledger: %w", err)
	}
	if err := tx.Exec(`ALTER TABLE schema_migrations ADD COLUMN IF NOT EXISTS checksum text`).Error; err != nil {
		return fmt.Errorf("upgrade migration ledger: %w", err)
	}
	files, err := forwardMigrations.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("list forward migrations: %w", err)
	}
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".up.sql") {
			continue
		}
		statement, err := forwardMigrations.ReadFile("migrations/" + file.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", file.Name(), err)
		}
		hash := sha256.Sum256(statement)
		checksum := hex.EncodeToString(hash[:])
		var recorded sql.NullString
		err = tx.Raw("SELECT checksum FROM schema_migrations WHERE name = ?", file.Name()).Row().Scan(&recorded)
		if err == nil {
			if recorded.Valid && recorded.String != checksum {
				return fmt.Errorf("migration %s changed after being applied", file.Name())
			}
			if !recorded.Valid {
				if err := tx.Exec("UPDATE schema_migrations SET checksum = ? WHERE name = ?", checksum, file.Name()).Error; err != nil {
					return fmt.Errorf("backfill migration checksum %s: %w", file.Name(), err)
				}
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("read migration ledger %s: %w", file.Name(), err)
		}
		if err := tx.Exec(string(statement)).Error; err != nil {
			return fmt.Errorf("apply migration %s: %w", file.Name(), err)
		}
		if err := tx.Exec("INSERT INTO schema_migrations (name, checksum) VALUES (?, ?)", file.Name(), checksum).Error; err != nil {
			return fmt.Errorf("record migration %s: %w", file.Name(), err)
		}
	}
	return nil
}
