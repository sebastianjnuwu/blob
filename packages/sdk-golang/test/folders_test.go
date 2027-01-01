package blobsdk_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	blobsdk "github.com/sebastianjnuwu/blob/packages/sdk-golang"
)

func TestFoldersModule(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/blob/folders/rename":
			_ = json.NewEncoder(w).Encode(map[string]any{"moved": 3})
		case r.Method == http.MethodDelete && r.URL.Path == "/blob/folders":
			if r.URL.Query().Get("prefix") != "promos/2026" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"deleted": 3})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := blobsdk.NewClient(blobsdk.Options{BaseURL: srv.URL, APIKey: "tenant-key"})
	ctx := context.Background()

	ren, err := client.RenameFolder(ctx, "banners", "promos/2026")
	if err != nil || ren["moved"] != float64(3) {
		t.Fatalf("RenameFolder failed: %v, %v", ren, err)
	}
	del, err := client.DeleteFolder(ctx, "promos/2026")
	if err != nil || del["deleted"] != float64(3) {
		t.Fatalf("DeleteFolder failed: %v, %v", del, err)
	}
}
