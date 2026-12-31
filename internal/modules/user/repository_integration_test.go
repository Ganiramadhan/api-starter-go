package user

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ganiramadhan/starter-go/internal/domain"
	"github.com/ganiramadhan/starter-go/internal/platform/database"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestRepositoryPostgres(t *testing.T) {
	raw := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(raw)
	if err != nil || raw == "" || !strings.HasSuffix(u.Path, "_test") || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("TEST_DATABASE_URL must explicitly name a dedicated PostgreSQL database ending in _test")
	}
	db, err := gorm.Open(postgres.Open(raw), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot connect to test database")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	// Each invocation owns a unique schema, never application tables.
	schema := "audit_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := db.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
	}()
	sqlDB.SetMaxOpenConns(1)
	if err := db.Exec("SET search_path TO " + schema).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateForward(db); err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateForward(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("DROP INDEX idx_users_active_created_id").Error; err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateForward(db); err != nil {
		t.Fatal(err)
	}
	r := NewRepository(db)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	first := &domain.User{Name: "First", Email: "first@example.com", Password: "hash", Role: "user"}
	if err := r.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	duplicate := &domain.User{Name: "Duplicate", Email: first.Email, Password: "hash", Role: "user"}
	if err := r.Create(ctx, duplicate); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Fatalf("duplicate: %v", err)
	}
	stale, err := r.FindByID(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	first.Name = "Updated"
	if err := r.Update(ctx, first); err != nil {
		t.Fatal(err)
	}
	stale.Name = "Lost update"
	if err := r.Update(ctx, stale); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("concurrent update: %v", err)
	}
	users, total, err := r.FindAll(ctx, 2, 10, "")
	if err != nil || total != 1 || len(users) != 0 {
		t.Fatalf("page: len=%d total=%d error=%v", len(users), total, err)
	}
	if err := r.Delete(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.Update(ctx, first); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted update: %v", err)
	}
	if err := r.Delete(ctx, first.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("repeat delete: %v", err)
	}
	if err := r.Create(ctx, duplicate); err != nil {
		t.Fatalf("reuse soft-deleted email: %v", err)
	}
	canceled, stop := context.WithCancel(context.Background())
	stop()
	if _, err := r.FindByID(canceled, duplicate.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("context: %v", err)
	}
}
