package blobsdk_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	blobsdk "github.com/sebastianjnuwu/blob/packages/sdk-golang"
)

func TestSystemRoutes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/health":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
		case "/version":
			_ = json.NewEncoder(w).Encode(map[string]any{"version": "1.0.0"})
		case "/metrics":
			if r.Header.Get("Authorization") != "Bearer tenant-key" {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "Unauthorized"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"uploads": 10})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := blobsdk.NewClient(blobsdk.Options{
		BaseURL: srv.URL,
		APIKey:  "tenant-key",
	})
	ctx := context.Background()

	h, err := client.Health(ctx)
	if err != nil || h["status"] != "ok" {
		t.Fatalf("Health failed: %v, %v", h, err)
	}
	v, err := client.Version(ctx)
	if err != nil || v["version"] != "1.0.0" {
		t.Fatalf("Version failed: %v, %v", v, err)
	}
	m, err := client.Metrics(ctx)
	if err != nil || m["uploads"] != float64(10) {
		t.Fatalf("Metrics failed: %v, %v", m, err)
	}
}
