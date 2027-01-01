package blobsdk_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	blobsdk "github.com/sebastianjnuwu/blob/packages/sdk-golang"
)

func TestMultipartModule(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/blob/initiate":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "mp-1"})
		case r.Method == http.MethodPut && r.URL.Path == "/blob/mp-1/chunk":
			_ = json.NewEncoder(w).Encode(map[string]any{"received": true})
		case r.Method == http.MethodGet && r.URL.Path == "/blob/mp-1/status":
			_ = json.NewEncoder(w).Encode(map[string]any{"chunks": 1})
		case r.Method == http.MethodPost && r.URL.Path == "/blob/mp-1/complete":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "mp-1", "filename": "big.bin"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := blobsdk.NewClient(blobsdk.Options{BaseURL: srv.URL, APIKey: "tenant-key"})
	ctx := context.Background()

	initRes, err := client.InitiateMultipart(ctx, blobsdk.InitiateMultipartInput{Bucket: "videos", Filename: "big.bin"})
	if err != nil || initRes["id"] != "mp-1" {
		t.Fatalf("InitiateMultipart failed: %v, %v", initRes, err)
	}
	if _, err := client.UploadChunk(ctx, "mp-1", 0, strings.NewReader("chunk-0")); err != nil {
		t.Fatalf("UploadChunk failed: %v", err)
	}
	if _, err := client.MultipartStatus(ctx, "mp-1"); err != nil {
		t.Fatalf("MultipartStatus failed: %v", err)
	}
	done, err := client.CompleteMultipart(ctx, "mp-1", nil)
	if err != nil || done.ID != "mp-1" {
		t.Fatalf("CompleteMultipart failed: %v, %v", done, err)
	}
}
