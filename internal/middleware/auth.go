package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/ganiramadhan/starter-go/internal/constants"
	"github.com/ganiramadhan/starter-go/internal/domain"
	"github.com/ganiramadhan/starter-go/pkg/httpx"
	"github.com/ganiramadhan/starter-go/pkg/jwt"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type AuthUserRepository interface {
	FindByID(context.Context, uuid.UUID) (*domain.User, error)
}

func AuthRequired(j *jwt.Manager, users AuthUserRepository) fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := strings.TrimSpace(c.Get("Authorization"))
		if header == "" {
			return fiber.NewError(http.StatusUnauthorized, constants.ErrUnauthorized)
		}
		if !strings.HasPrefix(header, "Bearer ") {
			return fiber.NewError(http.StatusUnauthorized, constants.ErrInvalidToken)
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		if token == "" {
			return fiber.NewError(http.StatusUnauthorized, constants.ErrInvalidToken)
		}
		claims, err := j.Validate(token)
		if err != nil {
			return fiber.NewError(http.StatusUnauthorized, constants.ErrInvalidToken)
		}
		u, err := users.FindByID(c.UserContext(), claims.UserID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fiber.NewError(http.StatusUnauthorized, constants.ErrInvalidToken)
			}
			return err
		}
		if u == nil || u.TokenVersion != claims.Version || u.Role != claims.Role || u.Email != claims.Email {
			return fiber.NewError(http.StatusUnauthorized, constants.ErrInvalidToken)
		}
		c.Locals(httpx.LocalUserID, claims.UserID)
		c.Locals(httpx.LocalRole, u.Role)
		return c.Next()
	}
}

func RequireAdmin(c *fiber.Ctx) error {
	if httpx.Role(c) != "admin" {
		return fiber.NewError(http.StatusForbidden, constants.ErrForbidden)
	}
	return c.Next()
}
