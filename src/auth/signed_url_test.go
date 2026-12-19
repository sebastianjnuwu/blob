package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestSignAndVerifySignature(t *testing.T) {
	secret := "secret"
	id := "object-id"
	now := time.Unix(1700000000, 0)
	expires := now.Add(15 * time.Minute)
	sig := Sign(secret, id, ActionDownload, expires)
	if sig == "" {
		t.Fatal("expected signature")
	}
	if !VerifySignature(secret, id, ActionDownload, strconv.FormatInt(expires.Unix(), 10), sig, now) {
		t.Fatal("valid signature rejected")
	}
	if VerifySignature(secret, id, ActionView, strconv.FormatInt(expires.Unix(), 10), sig, now) {
		t.Fatal("signature leaked across action")
	}
	if VerifySignature(secret+"x", id, ActionDownload, strconv.FormatInt(expires.Unix(), 10), sig, now) {
		t.Fatal("signature leaked across secret")
	}
}

func TestVerifySignatureRejectsExpired(t *testing.T) {
	secret := "secret"
	id := "object-id"
	now := time.Unix(1700000000, 0)
	expires := now.Add(-time.Minute)
	sig := Sign(secret, id, ActionDownload, expires)
	if VerifySignature(secret, id, ActionDownload, strconv.FormatInt(expires.Unix(), 10), sig, now) {
		t.Fatal("expired signature accepted")
	}
}

func TestVerifySignatureRejectsMalformed(t *testing.T) {
	if VerifySignature("secret", "id", ActionDownload, "not-a-number", "sig", time.Now()) {
		t.Fatal("malformed expires accepted")
	}
	if VerifySignature("secret", "id", ActionDownload, fmt.Sprint(time.Now().Unix()), "", time.Now()) {
		t.Fatal("empty signature accepted")
	}
}

func TestGrantSignatureIsBoundToGrantID(t *testing.T) {
	secret := "secret"
	id := "object-id"
	grantID := "bb715d1b-a806-4e22-bd1f-6dd256f227ba"
	now := time.Unix(1700000000, 0)
	expires := now.Add(48 * time.Hour)
	signature := SignGrant(secret, id, ActionDownload, expires, grantID)
	expiresStr := strconv.FormatInt(expires.Unix(), 10)

	if !VerifyGrantSignature(secret, id, ActionDownload, expiresStr, signature, grantID, now) {
		t.Fatal("valid grant signature rejected")
	}
	if VerifyGrantSignature(secret, id, ActionDownload, expiresStr, signature, "other-grant", now) {
		t.Fatal("grant signature accepted for a different grant")
	}
	if VerifySignature(secret, id, ActionDownload, expiresStr, signature, now) {
		t.Fatal("grant signature accepted as a legacy signature")
	}
}

func TestValidSignedURLReadsGrantIDFromQuery(t *testing.T) {
	previousSecret := signedSecret
	signedSecret = "secret"
	t.Cleanup(func() {
		signedSecret = previousSecret
	})

	id := "object-id"
	grantID := "bb715d1b-a806-4e22-bd1f-6dd256f227ba"
	expires := time.Now().Add(time.Hour).Truncate(time.Second)
	req := httptest.NewRequest(http.MethodGet, "/blob/"+id+"/download", nil)
	query := req.URL.Query()
	query.Set("expires", strconv.FormatInt(expires.Unix(), 10))
	query.Set("grant_id", grantID)
	query.Set(SignedURLPrefix, SignGrant("secret", id, ActionDownload, expires, grantID))
	req.URL.RawQuery = query.Encode()

	if !ValidSignedURL(req, id, ActionDownload) {
		t.Fatal("valid grant URL rejected")
	}
	query.Set("grant_id", "other-grant")
	req.URL.RawQuery = query.Encode()
	if ValidSignedURL(req, id, ActionDownload) {
		t.Fatal("grant URL accepted with a different grant ID")
	}
}

func TestExpiredSignedGrantRequiresValidSignature(t *testing.T) {
	previousSecret := signedSecret
	signedSecret = "secret"
	t.Cleanup(func() {
		signedSecret = previousSecret
	})

	id := "object-id"
	grantID := "bb715d1b-a806-4e22-bd1f-6dd256f227ba"
	expires := time.Now().Add(-time.Minute).Truncate(time.Second)
	req := httptest.NewRequest(http.MethodGet, "/blob/"+id+"/download", nil)
	query := req.URL.Query()
	query.Set("expires", strconv.FormatInt(expires.Unix(), 10))
	query.Set("grant_id", grantID)
	query.Set(SignedURLPrefix, SignGrant("secret", id, ActionDownload, expires, grantID))
	req.URL.RawQuery = query.Encode()

	if !ExpiredSignedGrant(req, id, ActionDownload) {
		t.Fatal("valid expired grant was not identified")
	}
	query.Set(SignedURLPrefix, "invalid")
	req.URL.RawQuery = query.Encode()
	if ExpiredSignedGrant(req, id, ActionDownload) {
		t.Fatal("invalid signature was treated as an expired grant")
	}
}

func TestDefaultTTLPositive(t *testing.T) {
	if got := DefaultTTL(); got <= 0 {
		t.Fatalf("expected positive ttl, got %v", got)
	}
}

func TestParseURL(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/blob/x/download?id=obj&action=download&expires=123&signature=abc", nil)
	id, action, expires, signature := ParseURL(req)
	if id != "obj" || action != ActionDownload || expires != "123" || signature != "abc" {
		t.Fatalf("got %q %q %q %q", id, action, expires, signature)
	}
}
