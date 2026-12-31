package dto

import (
	"encoding/json"
	"testing"
)

func TestPartialUpdate(t *testing.T) {
	for _, body := range []string{`{}`, `null`, `{"name":null}`, `{"name":" "}`, `{"role":""}`, `{"unknown":1}`} {
		var req UpdateUserRequest
		if err := json.Unmarshal([]byte(body), &req); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
	var req UpdateUserRequest
	if err := json.Unmarshal([]byte(`{"name":" Jane "}`), &req); err != nil {
		t.Fatal(err)
	}
	if req.Name != "Jane" || req.Email != "" {
		t.Fatalf("partial update: %+v", req)
	}
}
