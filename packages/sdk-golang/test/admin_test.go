package blobsdk_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	blobsdk "github.com/sebastianjnuwu/blob/packages/sdk-golang"
)

func TestAdminModule(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer master-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/admin/users":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"user": map[string]any{"id": "u-1"}})
		case r.Method == http.MethodGet && r.URL.Path == "/admin/users":
			_ = json.NewEncoder(w).Encode(map[string]any{"users": []map[string]any{{"id": "u-1"}}})
		case r.Method == http.MethodGet && r.URL.Path == "/admin/users/u-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "u-1"})
		case r.Method == http.MethodPatch && r.URL.Path == "/admin/users/u-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "u-1", "name": "Alice Updated"})
		case r.Method == http.MethodPatch && r.URL.Path == "/admin/users/u-1/quota":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "u-1", "quota_bytes": 2048})
		case r.Method == http.MethodGet && r.URL.Path == "/admin/users/u-1/usage":
			_ = json.NewEncoder(w).Encode(map[string]any{"used_bytes": 100, "quota_bytes": 2048, "object_count": 2, "utilization_percent": 4.88})
		case r.Method == http.MethodPost && r.URL.Path == "/admin/users/u-1/keys":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "k-1", "token": "secret"})
		case r.Method == http.MethodDelete && r.URL.Path == "/admin/users/u-1/keys/k-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"revoked": true})
		case r.Method == http.MethodDelete && r.URL.Path == "/admin/users/u-1":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "deleting"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := blobsdk.NewClient(blobsdk.Options{BaseURL: srv.URL, MasterToken: "master-token"})
	ctx := context.Background()

	if _, err := client.Admin.CreateUser(ctx, blobsdk.CreateTenantInput{Name: "Alice", Email: "a@example.com", QuotaBytes: 1024, CreateKeys: true}); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	if _, err := client.Admin.ListUsers(ctx, &blobsdk.ListTenantsOptions{Q: "a@example.com"}); err != nil {
		t.Fatalf("ListUsers failed: %v", err)
	}
	if _, err := client.Admin.GetUser(ctx, "u-1"); err != nil {
		t.Fatalf("GetUser failed: %v", err)
	}
	if upd, err := client.Admin.UpdateUser(ctx, "u-1", blobsdk.UpdateTenantInput{Name: "Alice Updated"}); err != nil || upd.Name != "Alice Updated" {
		t.Fatalf("UpdateUser failed: %v, %v", upd, err)
	}
	if q, err := client.Admin.UpdateQuota(ctx, "u-1", 2048); err != nil || q.QuotaBytes != 2048 {
		t.Fatalf("UpdateQuota failed: %v, %v", q, err)
	}
	if u, err := client.Admin.GetUsage(ctx, "u-1"); err != nil || u.ObjectCount != 2 {
		t.Fatalf("GetUsage failed: %v, %v", u, err)
	}
	if _, err := client.Admin.IssueKey(ctx, "u-1", blobsdk.IssueKeyInput{Type: "bearer", Label: "ci"}); err != nil {
		t.Fatalf("IssueKey failed: %v", err)
	}
	if _, err := client.Admin.RevokeKey(ctx, "u-1", "k-1"); err != nil {
		t.Fatalf("RevokeKey failed: %v", err)
	}
	if _, err := client.Admin.DeleteUser(ctx, "u-1"); err != nil {
		t.Fatalf("DeleteUser failed: %v", err)
	}
}
