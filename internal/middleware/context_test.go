package middleware

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestRequestContextDeadlineAndCancellation(t *testing.T) {
	app := fiber.New()
	app.Use(RequestContext(time.Second))
	var seen context.Context
	app.Get("/", func(c *fiber.Ctx) error {
		seen = c.UserContext()
		if _, ok := seen.Deadline(); !ok {
			t.Error("missing deadline")
		}
		return c.SendStatus(200)
	})
	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if seen.Err() != context.Canceled {
		t.Fatal("request context was not canceled")
	}
}
