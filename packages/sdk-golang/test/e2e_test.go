package blobsdk_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	blobsdk "github.com/sebastianjnuwu/blob/packages/sdk-golang"
)

func TestBlobClientE2E(t *testing.T) {
	baseURL := os.Getenv("BLOB_E2E_URL")
	masterToken := os.Getenv("BLOB_MASTER_TOKEN")
	if baseURL == "" || masterToken == "" {
		t.Skip("BLOB_E2E_URL or BLOB_MASTER_TOKEN not set")
	}

	ctx := context.Background()
	adminClient := blobsdk.NewClient(blobsdk.Options{
		BaseURL:     baseURL,
		MasterToken: masterToken,
	})

	if _, err := adminClient.Health(ctx); err != nil {
		t.Fatalf("Health failed: %v", err)
	}
	if _, err := adminClient.Version(ctx); err != nil {
		t.Fatalf("Version failed: %v", err)
	}

	email := fmt.Sprintf("go-e2e-%d@example.com", time.Now().UnixNano())
	created, err := adminClient.Admin.CreateUser(ctx, blobsdk.CreateTenantInput{
		Name:       "Go E2E User",
		Email:      email,
		QuotaBytes: 10 * 1024 * 1024,
		CreateKeys: true,
	})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	userMap, _ := created["user"].(map[string]any)
	userID, _ := userMap["id"].(string)
	if userID == "" {
		userID, _ = created["id"].(string)
	}
	if userID == "" {
		t.Fatalf("expected user id in response: %v", created)
	}
	defer func() {
		_, _ = adminClient.Admin.DeleteUser(ctx, userID)
	}()

	if _, err := adminClient.Admin.ListUsers(ctx, &blobsdk.ListTenantsOptions{Q: email}); err != nil {
		t.Fatalf("ListUsers failed: %v", err)
	}
	if _, err := adminClient.Admin.GetUser(ctx, userID); err != nil {
		t.Fatalf("GetUser failed: %v", err)
	}
	if _, err := adminClient.Admin.UpdateUser(ctx, userID, blobsdk.UpdateTenantInput{Name: "Go E2E Updated"}); err != nil {
		t.Fatalf("UpdateUser failed: %v", err)
	}
	if _, err := adminClient.Admin.UpdateQuota(ctx, userID, 20*1024*1024); err != nil {
		t.Fatalf("UpdateQuota failed: %v", err)
	}
	if _, err := adminClient.Admin.GetUsage(ctx, userID); err != nil {
		t.Fatalf("GetUsage failed: %v", err)
	}

	keyRes, err := adminClient.Admin.IssueKey(ctx, userID, blobsdk.IssueKeyInput{
		Type:   "bearer",
		Label:  "go-e2e",
		Scopes: "read,write,delete",
	})
	if err != nil {
		t.Fatalf("IssueKey failed: %v", err)
	}
	keyMap, _ := keyRes["key"].(map[string]any)
	token, _ := keyRes["token"].(string)
	if token == "" && keyMap != nil {
		token, _ = keyMap["token"].(string)
	}
	keyID, _ := keyRes["id"].(string)
	if keyID == "" && keyMap != nil {
		keyID, _ = keyMap["id"].(string)
	}
	if token == "" {
		t.Fatalf("expected bearer token in IssueKey response: %v", keyRes)
	}

	tenantClient := blobsdk.NewClient(blobsdk.Options{
		BaseURL: baseURL,
		APIKey:  token,
	})

	if _, err := tenantClient.Metrics(ctx); err != nil {
		t.Fatalf("Metrics failed: %v", err)
	}

	// Upload a 1x1 PNG (allowed MIME type)
	tinyPNG := "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\nIDATx\x9cc\x00\x01\x00\x00\x05\x00\x01\r\n-\xb4\x00\x00\x00\x00IEND\xaeB`\x82"
	pub := false
	up, err := tenantClient.Upload(ctx, strings.NewReader(tinyPNG), blobsdk.UploadOptions{
		Bucket:   "images",
		FileName: "hello.png",
		Public:   &pub,
	})
	if err != nil {
		t.Fatalf("Upload failed: %v", err)
	}

	if _, err := tenantClient.List(ctx, &blobsdk.ListBlobsOptions{Prefix: "e2e/"}); err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if _, err := tenantClient.Get(ctx, up.ID); err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	dl, err := tenantClient.Download(ctx, up.ID)
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	b, _ := io.ReadAll(dl.Body)
	_ = dl.Body.Close()
	if len(b) == 0 {
		t.Fatalf("expected non-empty download body")
	}
	if _, err := tenantClient.Update(ctx, up.ID, map[string]any{"filename": "renamed.png"}); err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if _, err := tenantClient.Sign(ctx, up.ID, blobsdk.SignOptions{ExpiresHours: 1}); err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	if _, err := tenantClient.RenameFolder(ctx, "e2e", "e2e-moved"); err != nil {
		t.Fatalf("RenameFolder failed: %v", err)
	}
	if _, err := tenantClient.Delete(ctx, up.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := tenantClient.DeleteFolder(ctx, "e2e-moved"); err != nil {
		t.Fatalf("DeleteFolder failed: %v", err)
	}
	if keyID != "" {
		if _, err := adminClient.Admin.RevokeKey(ctx, userID, keyID); err != nil {
			t.Fatalf("RevokeKey failed: %v", err)
		}
	}
}
