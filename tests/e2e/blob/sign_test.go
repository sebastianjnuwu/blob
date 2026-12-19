package blob

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"testing"
	"time"

	"blob/tests/e2e/testutil"

	"github.com/google/uuid"
)

type signedDownloadResponse struct {
	ID           string `json:"id"`
	ExpiresAt    string `json:"expires_at"`
	TTL          int64  `json:"ttl"`
	Download     string `json:"download"`
	View         string `json:"view"`
	GrantID      string `json:"grant_id"`
	MaxDownloads int64  `json:"max_downloads"`
}

func uploadBlobForSigning(t *testing.T, public bool) string {
	t.Helper()

	bucket := suite.Bucket(t, "signed-download")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("bucket", bucket); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("filename", "digital-file.txt"); err != nil {
		t.Fatal(err)
	}
	if public {
		if err := writer.WriteField("public", "true"); err != nil {
			t.Fatal(err)
		}
	}
	file, err := writer.CreateFormFile("file", "digital-file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("digital-file-content")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := testutil.BearerReq(t, http.MethodPut, suite.Base+"/blob", suite.Bearer, "", "")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Body = io.NopCloser(&body)
	req.ContentLength = int64(body.Len())
	status, responseBody := testutil.Do(t, req)
	if status != http.StatusOK {
		t.Fatalf("upload blob: status=%d body=%s", status, responseBody)
	}

	var uploaded struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(responseBody, &uploaded); err != nil {
		t.Fatalf("decode uploaded blob response: %v", err)
	}
	if _, err := uuid.Parse(uploaded.ID); err != nil {
		t.Fatalf("invalid uploaded blob ID %q: %v", uploaded.ID, err)
	}

	t.Cleanup(func() {
		_, _ = testutil.Do(t, testutil.BearerReq(t, http.MethodDelete, suite.Base+"/blob/"+uploaded.ID, suite.Bearer, "", ""))
	})
	return uploaded.ID
}

func createSignedDownloadGrant(t *testing.T, blobID, grantID string, maxDownloads int64) signedDownloadResponse {
	t.Helper()
	body, err := json.Marshal(map[string]interface{}{
		"expires_hours": 48,
		"max_downloads": maxDownloads,
		"grant_id":      grantID,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := testutil.BearerReq(t, http.MethodPost, suite.Base+"/blob/"+blobID+"/sign", suite.Bearer, string(body), "application/json")
	status, responseBody := testutil.Do(t, req)
	if status != http.StatusOK {
		t.Fatalf("sign blob: status=%d body=%s", status, responseBody)
	}

	var signed signedDownloadResponse
	if err := json.Unmarshal(responseBody, &signed); err != nil {
		t.Fatalf("decode signed response: %v", err)
	}
	return signed
}

func TestSignCustomExpiryAndDownloadLimit(t *testing.T) {
	blobID := uploadBlobForSigning(t, false)
	grantID := uuid.NewString()

	signed := createSignedDownloadGrant(t, blobID, grantID, 1)
	if signed.GrantID != grantID {
		t.Fatalf("grant_id = %q, want %q", signed.GrantID, grantID)
	}
	if signed.MaxDownloads != 1 {
		t.Fatalf("max_downloads = %d, want 1", signed.MaxDownloads)
	}
	if signed.View != "" {
		t.Fatalf("capped grant unexpectedly returned a view URL: %q", signed.View)
	}
	if signed.TTL <= 47*60*60 || signed.TTL > 48*60*60 {
		t.Fatalf("ttl = %d, want a value close to %d seconds", signed.TTL, 48*60*60)
	}
	expiresAt, err := time.Parse(time.RFC3339, signed.ExpiresAt)
	if err != nil {
		t.Fatalf("parse expires_at: %v", err)
	}
	if remaining := time.Until(expiresAt); remaining < 47*time.Hour {
		t.Fatalf("signed URL lifetime is too short: %v", remaining)
	}

	editReq := testutil.BearerReq(t, http.MethodPost, suite.Base+"/blob/"+blobID, suite.Bearer, `{"public":true}`, "application/json")
	status, responseBody := testutil.Do(t, editReq)
	if status != http.StatusConflict {
		t.Fatalf("make blob public with active grant: status=%d body=%s", status, responseBody)
	}

	status, content := testutil.Do(t, mustRequest(t, http.MethodGet, signed.Download))
	if status != http.StatusOK || string(content) != "digital-file-content" {
		t.Fatalf("first download: status=%d content=%q", status, content)
	}

	reissued := createSignedDownloadGrant(t, blobID, grantID, 1)
	if reissued.ExpiresAt != signed.ExpiresAt {
		t.Fatalf("re-sign changed the original expiry: got %q want %q", reissued.ExpiresAt, signed.ExpiresAt)
	}
	status, _ = testutil.Do(t, mustRequest(t, http.MethodGet, reissued.Download))
	if status != http.StatusGone {
		t.Fatalf("download after limit: status=%d, want %d", status, http.StatusGone)
	}
}

func TestSignDownloadLimitRejectsPublicBlob(t *testing.T) {
	blobID := uploadBlobForSigning(t, true)
	grantID := uuid.NewString()
	body, err := json.Marshal(map[string]interface{}{
		"expires_hours": 48,
		"max_downloads": 1,
		"grant_id":      grantID,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := testutil.BearerReq(t, http.MethodPost, suite.Base+"/blob/"+blobID+"/sign", suite.Bearer, string(body), "application/json")
	status, responseBody := testutil.Do(t, req)
	if status != http.StatusBadRequest {
		t.Fatalf("sign public blob: status=%d body=%s, want %d", status, responseBody, http.StatusBadRequest)
	}
}

func TestSignDownloadLimitIsAtomic(t *testing.T) {
	blobID := uploadBlobForSigning(t, false)
	signed := createSignedDownloadGrant(t, blobID, uuid.NewString(), 1)

	type result struct {
		status int
		err    error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			req, err := http.NewRequest(http.MethodGet, signed.Download, nil)
			if err != nil {
				results <- result{err: err}
				return
			}
			response, err := http.DefaultClient.Do(req)
			if err != nil {
				results <- result{err: err}
				return
			}
			defer response.Body.Close()
			_, _ = io.Copy(io.Discard, response.Body)
			results <- result{status: response.StatusCode}
		}()
	}

	statuses := map[int]int{}
	for range 2 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		statuses[got.status]++
	}
	if statuses[http.StatusOK] != 1 || statuses[http.StatusGone] != 1 {
		t.Fatalf("concurrent statuses = %v, want one 200 and one 410", statuses)
	}
}

func mustRequest(t *testing.T, method, rawURL string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	return req
}
