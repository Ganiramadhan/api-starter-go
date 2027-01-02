package storage

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUploadUsesGeneratedImageName(t *testing.T) {
	var uploadedPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("unexpected method: %s", r.Method)
		}
		uploadedPath = r.URL.Path
		w.Header().Set("ETag", `"test"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	store, err := NewS3(S3Config{AccessKey: "test", SecretKey: "test", Region: "us-east-1", Endpoint: server.URL, Bucket: "test", UsePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", "../unsafe.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("png-data")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	form, err := multipart.NewReader(&body, writer.Boundary()).ReadForm(1024)
	if err != nil {
		t.Fatal(err)
	}
	defer form.RemoveAll()
	file := form.File["image"][0]
	file.Header.Set("Content-Type", "image/png")
	key, err := store.Upload(context.Background(), file, "temp/users/test")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(key, "temp/users/test/") || !strings.HasSuffix(key, ".png") || strings.Contains(key, "unsafe") || !strings.HasSuffix(uploadedPath, key) {
		t.Fatalf("unexpected upload key: %q path=%q", key, uploadedPath)
	}
}

func TestCopyKeepsSourceUntilDatabaseDecision(t *testing.T) {
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		if r.Method != http.MethodPut {
			t.Errorf("unexpected method: %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, `<CopyObjectResult><ETag>"test"</ETag><LastModified>2027-01-02T00:00:00Z</LastModified></CopyObjectResult>`)
	}))
	defer server.Close()
	store, err := NewS3(S3Config{AccessKey: "test", SecretKey: "test", Region: "us-east-1", Endpoint: server.URL, Bucket: "test", UsePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Copy(context.Background(), "temp/users/source.png", "users/destination.png"); err != nil {
		t.Fatal(err)
	}
	if len(methods) != 1 || methods[0] != http.MethodPut {
		t.Fatalf("copy removed source before database commit: %v", methods)
	}
}

func TestCleanupTemporary(t *testing.T) {
	var removed []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("list-type") {
			if r.URL.Query().Get("prefix") != "temp/users/" {
				t.Errorf("unexpected prefix: %s", r.URL.Query().Get("prefix"))
			}
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprint(w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>temp/users/old.png</Key><LastModified>2027-01-01T00:00:00Z</LastModified></Contents><Contents><Key>temp/users/new.png</Key><LastModified>2027-01-04T00:00:00Z</LastModified></Contents></ListBucketResult>`)
			return
		}
		if r.Method == http.MethodDelete {
			removed = append(removed, r.URL.Path)
			w.WriteHeader(204)
			return
		}
		t.Errorf("unexpected request: %s %s", r.Method, r.URL)
	}))
	defer server.Close()
	store, err := NewS3(S3Config{AccessKey: "test", SecretKey: "test", Region: "us-east-1", Endpoint: server.URL, Bucket: "test", UsePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	n, err := store.CleanupTemporary(context.Background(), time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(removed) != 1 || !strings.HasSuffix(removed[0], "/temp/users/old.png") {
		t.Fatalf("removed=%v count=%d", removed, n)
	}
}
