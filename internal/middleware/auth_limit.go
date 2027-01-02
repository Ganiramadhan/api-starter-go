package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

type AuthAttemptStore interface {
	AllowAuthAttempt(context.Context, string, int64, time.Duration) (bool, time.Duration, error)
}

// AuthRateLimit limits attempts per route and client IP across application instances.
func AuthRateLimit(store AuthAttemptStore, ipLimit int64) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if store == nil {
			return fiber.NewError(http.StatusServiceUnavailable, "Authentication temporarily unavailable")
		}
		ipHash := sha256.Sum256([]byte(c.IP()))
		prefix := "auth-limit:" + c.Path() + ":" + hex.EncodeToString(ipHash[:])
		broadAllowed, retryAfter, err := store.AllowAuthAttempt(c.UserContext(), prefix+":all", ipLimit, 15*time.Minute)
		if err != nil {
			return fiber.NewError(http.StatusServiceUnavailable, "Authentication temporarily unavailable")
		}
		if !broadAllowed {
			setRetryAfter(c, retryAfter)
			return fiber.NewError(http.StatusTooManyRequests, "Too many authentication attempts")
		}
		var body struct {
			Email string `json:"email"`
		}
		if json.Unmarshal(c.Body(), &body) != nil || strings.TrimSpace(body.Email) == "" {
			return c.Next()
		}
		identifierHash := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(body.Email))))
		key := prefix + ":" + hex.EncodeToString(identifierHash[:])
		allowed, retryAfter, err := store.AllowAuthAttempt(c.UserContext(), key, 10, 15*time.Minute)
		if err != nil {
			return fiber.NewError(http.StatusServiceUnavailable, "Authentication temporarily unavailable")
		}
		if !allowed {
			setRetryAfter(c, retryAfter)
			return fiber.NewError(http.StatusTooManyRequests, "Too many authentication attempts")
		}
		return c.Next()
	}
}

func setRetryAfter(c *fiber.Ctx, remaining time.Duration) {
	seconds := int64((remaining + time.Second - 1) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	c.Set("Retry-After", strconv.FormatInt(seconds, 10))
}
