package app

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ganiramadhan/starter-go/internal/config"
	"github.com/ganiramadhan/starter-go/pkg/validator"
)

func TestHTTPHealthSwaggerAndErrors(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		a := &App{cfg: &config.Config{App: config.AppConfig{SwaggerEnabled: enabled, RequestTimeout: time.Second, AuthIPLimit: 100}}, validator: validator.New()}
		a.initHTTP()
		for _, tc := range []struct {
			path   string
			code   int
			native bool
		}{
			{"/healthz", 200, false}, {"/readyz", 503, false}, {"/health", 404, false}, {"/not-found", 404, false},
			{"/api/v1/users/me", 401, false}, {"/swagger/index.html", 200, true}, {"/swagger/doc.json", 200, true},
		} {
			want := tc.code
			if tc.native && !enabled {
				want = 404
			}
			req := httptest.NewRequest("GET", tc.path, nil)
			resp, err := a.fiber.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != want {
				t.Fatalf("%s: %d %s", tc.path, resp.StatusCode, body)
			}
			if resp.Header.Get("X-Request-ID") == "" {
				t.Error("missing request ID")
			}
			if tc.native && enabled {
				if strings.HasSuffix(tc.path, "doc.json") {
					var spec map[string]any
					if err := json.Unmarshal(body, &spec); err != nil || spec["swagger"] != "2.0" {
						t.Fatal("Swagger specification unavailable")
					}
				} else if !strings.Contains(string(body), "swagger-ui") || !strings.Contains(string(body), "'Bearer ' + value") {
					t.Fatal("Swagger UI unavailable")
				}
				continue
			}
			var envelope map[string]any
			if err := json.Unmarshal(body, &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope["code"] != float64(want) || envelope["status"] != (want < 400) {
				t.Fatalf("bad envelope: %s", body)
			}
			if _, ok := envelope["data"]; !ok {
				t.Error("missing data")
			}
			if _, ok := envelope["meta"]; ok {
				t.Error("unexpected meta")
			}
		}
	}
}
