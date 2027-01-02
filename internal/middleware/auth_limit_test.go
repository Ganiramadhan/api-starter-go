package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

type attemptStore struct {
	mu     sync.Mutex
	counts map[string]int
}

func (s *attemptStore) AllowAuthAttempt(_ context.Context, key string, limit int64, _ time.Duration) (bool, time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[key]++
	return int64(s.counts[key]) <= limit, 42 * time.Second, nil
}

func TestAuthRateLimitSharedIPAndSpoofedHeader(t *testing.T) {
	store := &attemptStore{counts: make(map[string]int)}
	app := fiber.New()
	app.Post("/login", AuthRateLimit(store, 100), func(c *fiber.Ctx) error { return c.SendStatus(http.StatusOK) })
	request := func(email, forwarded string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"`+email+`"}`))
		req.Header.Set("X-Forwarded-For", forwarded)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Retry-After")
	}
	for i := 0; i < 10; i++ {
		if got, _ := request("a@example.com", "198.51.100.1"); got != 200 {
			t.Fatalf("attempt %d: %d", i, got)
		}
	}
	if got, retry := request("a@example.com", "198.51.100.2"); got != 429 || retry != "42" {
		t.Fatalf("spoofed header bypassed limit: status=%d retry-after=%s", got, retry)
	}
	if got, _ := request("b@example.com", "198.51.100.1"); got != 200 {
		t.Fatalf("different account on shared IP: %d", got)
	}
}
