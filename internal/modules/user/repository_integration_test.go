//go:build integration

package user

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ganiramadhan/starter-go/internal/domain"
	"github.com/ganiramadhan/starter-go/internal/middleware"
	"github.com/ganiramadhan/starter-go/internal/modules/auth"
	"github.com/ganiramadhan/starter-go/internal/platform/database"
	"github.com/ganiramadhan/starter-go/pkg/jwt"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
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
	// Simulate an existing installation before token_version was introduced.
	if err := db.Exec(`CREATE TABLE users (
		id uuid PRIMARY KEY, name varchar(255) NOT NULL, email varchar(255) NOT NULL,
		photo varchar(500), password varchar(255) NOT NULL, role varchar(50) NOT NULL,
		created_at timestamptz, updated_at timestamptz, deleted_at timestamptz
	)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateAll(db); err != nil {
		t.Fatal(err)
	}
	if !db.Migrator().HasColumn(&database.UserModel{}, "token_version") {
		t.Fatal("migration did not add token_version")
	}
	if err := database.MigrateAll(db); err != nil {
		t.Fatal(err)
	}
	var migrationCount int64
	if err := db.Table("schema_migrations").Where("name = ?", "000001_users_list_index.up.sql").Count(&migrationCount).Error; err != nil {
		t.Fatal(err)
	}
	if migrationCount != 1 || !db.Migrator().HasIndex(&database.UserModel{}, "idx_users_active_created_id") {
		t.Fatalf("forward migration not recorded exactly once: count=%d", migrationCount)
	}
	r := database.NewUserRepository(db)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	first := &domain.User{Name: "First", Email: "first@example.com", Password: string(hash), Role: "user"}
	if err := r.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	jwtManager := jwt.New("integration-test-secret-with-32-bytes", time.Hour)
	login, err := auth.NewService(r, jwtManager).Login(ctx, auth.LoginInput{Email: first.Email, Password: "test-password"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/me", middleware.AuthRequired(jwtManager, r), func(c *fiber.Ctx) error { return c.SendStatus(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+login.Token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fresh login token rejected: %d", resp.StatusCode)
	}
	first.TokenVersion = 1
	if err := r.Update(ctx, first); err != nil {
		t.Fatal(err)
	}
	if persisted, err := r.FindByID(ctx, first.ID); err != nil || persisted.TokenVersion != 1 {
		t.Fatalf("token version not persisted: user=%+v err=%v", persisted, err)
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
	if err := r.Delete(ctx, first.ID, stale.UpdatedAt); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale delete: %v", err)
	}
	users, total, err := r.FindAll(ctx, 2, 10, "")
	if err != nil || total != 1 || len(users) != 0 {
		t.Fatalf("page: len=%d total=%d error=%v", len(users), total, err)
	}
	if err := r.Delete(ctx, first.ID, first.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if err := r.Update(ctx, first); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted update: %v", err)
	}
	if err := r.Delete(ctx, first.ID, first.UpdatedAt); !errors.Is(err, domain.ErrNotFound) {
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
	if err := db.Exec("UPDATE schema_migrations SET checksum = ? WHERE name = ?", "invalid", "000001_users_list_index.up.sql").Error; err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateAll(db); err == nil || !strings.Contains(err.Error(), "changed after being applied") {
		t.Fatalf("modified migration was not rejected: %v", err)
	}
}
