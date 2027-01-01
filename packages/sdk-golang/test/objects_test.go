package blobsdk_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	blobsdk "github.com/sebastianjnuwu/blob/packages/sdk-golang"
)

func TestObjectsModule(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tenant-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/blob":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "blob-1", "bucket": "images", "filename": "a.txt"})
		case r.Method == http.MethodGet && r.URL.Path == "/blob":
			_ = json.NewEncoder(w).Encode(map[string]any{"blobs": []map[string]any{{"id": "blob-1"}}, "total": 1})
		case r.Method == http.MethodGet && r.URL.Path == "/blob/blob-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "blob-1", "filename": "a.txt"})
		case r.Method == http.MethodGet && r.URL.Path == "/blob/blob-1/download":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("hello blob"))
		case r.Method == http.MethodPost && r.URL.Path == "/blob/blob-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "blob-1", "filename": "b.txt"})
		case r.Method == http.MethodPost && r.URL.Path == "/blob/blob-1/sign":
			_ = json.NewEncoder(w).Encode(map[string]any{"download_url": "https://example.com/signed"})
		case r.Method == http.MethodDelete && r.URL.Path == "/blob/blob-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"deleted": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := blobsdk.NewClient(blobsdk.Options{BaseURL: srv.URL, APIKey: "tenant-key"})
	ctx := context.Background()

	if got := client.GetViewURL("blob-1"); got != srv.URL+"/blob/blob-1/view" {
		t.Fatalf("unexpected GetViewURL: %s", got)
	}
	if got := client.GetDownloadURL("blob-1", &blobsdk.DownloadURLParams{GrantID: "g1", Expires: 123, Signature: "sig"}); !strings.Contains(got, "grant_id=g1") {
		t.Fatalf("unexpected GetDownloadURL: %s", got)
	}

	pub := true
	up, err := client.Upload(ctx, strings.NewReader("hello blob"), blobsdk.UploadOptions{
		Bucket:   "images",
		FileName: "a.txt",
		Public:   &pub,
	})
	if err != nil || up.ID != "blob-1" {
		t.Fatalf("Upload failed: %v, %v", up, err)
	}

	list, err := client.List(ctx, &blobsdk.ListBlobsOptions{Bucket: "images", Page: 1, Limit: 20})
	if err != nil || list.Total != 1 {
		t.Fatalf("List failed: %v, %v", list, err)
	}

	gotObj, err := client.Get(ctx, "blob-1")
	if err != nil || gotObj.ID != "blob-1" {
		t.Fatalf("Get failed: %v, %v", gotObj, err)
	}

	dlRes, err := client.Download(ctx, "blob-1")
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	body, _ := io.ReadAll(dlRes.Body)
	_ = dlRes.Body.Close()
	if string(body) != "hello blob" {
		t.Fatalf("unexpected download body: %q", string(body))
	}

	upd, err := client.Update(ctx, "blob-1", map[string]any{"filename": "b.txt"})
	if err != nil || upd.Filename != "b.txt" {
		t.Fatalf("Update failed: %v, %v", upd, err)
	}

	signed, err := client.Sign(ctx, "blob-1", blobsdk.SignOptions{ExpiresHours: 24})
	if err != nil || signed["download_url"] != "https://example.com/signed" {
		t.Fatalf("Sign failed: %v, %v", signed, err)
	}

	del, err := client.Delete(ctx, "blob-1")
	if err != nil || del["deleted"] != true {
		t.Fatalf("Delete failed: %v, %v", del, err)
	}
}
