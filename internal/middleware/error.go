package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/ganiramadhan/starter-go/internal/domain"
	"github.com/ganiramadhan/starter-go/internal/dto"
	"github.com/ganiramadhan/starter-go/pkg/httpx"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrorHandler is the central Fiber error handler. It maps:
//   - *fiber.Error          -> the embedded status & message
//   - validator failures    -> 422 with field-level details
//   - domain.Err* sentinels -> appropriate HTTP status
//   - everything else       -> 500
//
// All responses use the standard APIResponse envelope.
func ErrorHandler(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	message := "Internal server error"
	var data any

	var fe *fiber.Error
	switch {
	case errors.As(err, &fe):
		code = fe.Code
		message = fe.Message
	case errors.Is(err, domain.ErrNotFound):
		code = fiber.StatusNotFound
		message = domain.ErrNotFound.Error()
	case errors.Is(err, context.DeadlineExceeded):
		code = fiber.StatusGatewayTimeout
		message = "Request timed out"
	case errors.Is(err, domain.ErrConflict):
		code = fiber.StatusConflict
		message = domain.ErrConflict.Error()
	case errors.Is(err, domain.ErrAlreadyExists):
		code = fiber.StatusConflict
		message = domain.ErrAlreadyExists.Error()
	case errors.Is(err, domain.ErrInvalidCredentials):
		code = fiber.StatusUnauthorized
		message = domain.ErrInvalidCredentials.Error()
	case errors.Is(err, domain.ErrUnauthorized):
		code = fiber.StatusUnauthorized
		message = domain.ErrUnauthorized.Error()
	case errors.Is(err, domain.ErrInvalidInput):
		code = fiber.StatusBadRequest
		message = domain.ErrInvalidInput.Error()
	default:
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				code = fiber.StatusConflict
				message = friendlyUniqueMessage(pgErr)
			case "23503":
				code = fiber.StatusBadRequest
				message = "Related record not found or still in use"
			case "23502":
				code = fiber.StatusBadRequest
				message = "Required field is missing"
			}
		}
	}

	if ve := httpx.ValidationFromCtx(c); ve != nil {
		data = fiber.Map{"errors": ve.Errors}
	}

	if code >= 500 {
		message = http.StatusText(code)
		if code == 504 {
			message = "Request timed out"
		}
		slog.Error("request failed", "request_id", c.GetRespHeader("X-Request-ID"), "status", code)
	}
	return httpx.Respond(c, dto.APIResponse{
		Status:  "error",
		Code:    code,
		Message: message,
		Data:    data,
	})
}

func friendlyUniqueMessage(pgErr *pgconn.PgError) string {
	col := guessUniqueColumn(pgErr.ConstraintName)
	label := strings.ReplaceAll(col, "_", " ")
	if label == "" {
		label = "value"
	}
	return "This " + label + " is already in use"
}

func guessUniqueColumn(constraint string) string {
	constraint = strings.TrimPrefix(constraint, "idx_")
	constraint = strings.TrimPrefix(constraint, "uniq_")
	constraint = strings.TrimSuffix(constraint, "_key")
	parts := strings.Split(constraint, "_")
	if len(parts) >= 2 {
		return parts[len(parts)-1]
	}
	return constraint
}
