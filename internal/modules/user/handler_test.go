package user

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ganiramadhan/starter-go/internal/middleware"
	"github.com/ganiramadhan/starter-go/pkg/validator"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func TestHandlerContracts(t *testing.T) {
	_, storage, service := newSvc()
	h := NewHandler(service, storage, validator.New())
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler, BodyLimit: 1024})
	app.Get("/users", h.List)
	app.Post("/users", h.Create)
	app.Get("/users/:id", h.Get)
	app.Put("/users/:id", h.Update)
	app.Delete("/users/:id", h.Delete)
	request := func(method, path, body string, code int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Response-Version", "2")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var envelope map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != code || envelope["code"] != float64(code) || envelope["status"] != (code < 400) {
			t.Fatalf("%s %s: status=%d envelope=%v", method, path, resp.StatusCode, envelope)
		}
		if _, ok := envelope["data"]; !ok {
			t.Fatal("missing data")
		}
		return envelope
	}
	empty := request("GET", "/users", "", 200)
	if data, ok := empty["data"].([]any); !ok || len(data) != 0 {
		t.Fatal("empty collection must be []")
	}
	if empty["meta"].(map[string]any)["total_pages"] != float64(0) {
		t.Fatal("bad empty pagination")
	}
	created := request("POST", "/users", `{"name":" Alice ","email":"alice@example.com","password":"secret123"}`, 201)
	data := created["data"].(map[string]any)
	if data["name"] != "Alice" {
		t.Fatal("name not normalized")
	}
	if _, ok := data["password"]; ok {
		t.Fatal("password leaked")
	}
	if _, ok := created["meta"]; ok {
		t.Fatal("non-page response has meta")
	}
	id := data["id"].(string)
	request("POST", "/users", `{"name":"Alice","email":"alice@example.com","password":"secret123"}`, 409)
	request("GET", "/users/invalid", "", 400)
	request("GET", "/users/"+uuid.NewString(), "", 404)
	request("PUT", "/users/"+id, `{"name":null}`, 400)
	request("PUT", "/users/"+id, `{}`, 400)
	updated := request("PUT", "/users/"+id, `{"name":"Renamed"}`, 200)
	if updated["data"].(map[string]any)["email"] != "alice@example.com" {
		t.Fatal("omitted field changed")
	}
	deleted := request("DELETE", "/users/"+id, "", 200)
	if deleted["data"] != nil {
		t.Fatal("delete must return null data")
	}
	request("GET", "/users/"+id, "", 404)
	// App.Test reports fasthttp parser rejection directly rather than returning
	// the wire-level 413 response for an oversized body.
	oversized := httptest.NewRequest("POST", "/users", strings.NewReader(strings.Repeat("x", 2048)))
	if _, err := app.Test(oversized); err == nil || !strings.Contains(err.Error(), "body size exceeds") {
		t.Fatalf("body limit not enforced: %v", err)
	}
}
