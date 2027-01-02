package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ganiramadhan/starter-go/internal/middleware"
	"github.com/ganiramadhan/starter-go/pkg/validator"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type stubService struct{}

func (stubService) Login(_ context.Context, input LoginInput) (*Result, error) {
	return &Result{Token: "token", User: UserResult{ID: uuid.New(), Name: "Alice", Email: input.Email, Role: "user"}}, nil
}
func (stubService) Register(_ context.Context, input RegisterInput) (*Result, error) {
	return &Result{Token: "token", User: UserResult{ID: uuid.New(), Name: input.Name, Email: input.Email, Role: "user"}}, nil
}
func (stubService) ChangePassword(context.Context, uuid.UUID, ChangePasswordInput) error { return nil }

func TestLoginResponseContract(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Post("/login", NewHandler(stubService{}, validator.New()).Login)
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"alice@example.com","password":"secret123"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var envelope struct {
		Status bool `json:"status"`
		Data   struct {
			Token string `json:"token"`
			User  struct {
				Email string `json:"email"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || !envelope.Status || envelope.Data.Token != "token" || envelope.Data.User.Email != "alice@example.com" {
		t.Fatalf("unexpected login response: %+v", envelope)
	}
}
