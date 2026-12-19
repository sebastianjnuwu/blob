package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"blob/src/config"
)

// SignedURLPrefix is the query parameter name for the HMAC signature.
const SignedURLPrefix = "signature"

// Action identifies what a signed URL is allowed to do.
type Action string

const (
	ActionDownload Action = "download"
	ActionView     Action = "view"
)

// Sign generates an HMAC-SHA256 signature for an object access request.
func Sign(secret string, id string, action Action, expires time.Time) string {
	payload := fmt.Sprintf("%s:%s:%d", id, action, expires.Unix())
	return signPayload(secret, payload)
}

func SignGrant(secret string, id string, action Action, expires time.Time, grantID string) string {
	payload := fmt.Sprintf("grant:v1:%s:%s:%d:%s", id, action, expires.Unix(), grantID)
	return signPayload(secret, payload)
}

func signPayload(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature checks a signature from the URL against the expected one for
// id/action. It is constant-time on the signature comparison.
func VerifySignature(secret string, id string, action Action, expiresStr, signature string, now time.Time) bool {
	return verifySignature(secret, id, action, expiresStr, signature, now, "")
}

func VerifyGrantSignature(secret, id string, action Action, expiresStr, signature, grantID string, now time.Time) bool {
	if grantID == "" {
		return false
	}
	return verifySignature(secret, id, action, expiresStr, signature, now, grantID)
}

func verifySignature(secret, id string, action Action, expiresStr, signature string, now time.Time, grantID string) bool {
	if secret == "" || signature == "" {
		return false
	}
	expires, err := strconv.ParseInt(expiresStr, 10, 64)
	if err != nil || now.Unix() > expires {
		return false
	}
	expiresAt := time.Unix(expires, 0)
	expected := Sign(secret, id, action, expiresAt)
	if grantID != "" {
		expected = SignGrant(secret, id, action, expiresAt, grantID)
	}
	return signatureMatches(expected, signature)
}

// secret returns the HMAC secret for signed URLs, bootstrapped in the database.
func secret() string {
	return signedSecret
}

// Secret returns the HMAC secret used for signed URLs.
func Secret() string { return secret() }

// DefaultTTL is the lifetime of generated signed URLs.
func DefaultTTL() time.Duration {
	if config.Env != nil {
		return config.Env.SignedURLTTL
	}
	return 15 * time.Minute
}

// ParseURL extracts the id, action, expires and signature from a download/view
// request query string.
func ParseURL(r *http.Request) (id string, action Action, expires, signature string) {
	q := r.URL.Query()
	return q.Get("id"),
		Action(q.Get("action")),
		q.Get("expires"),
		q.Get(SignedURLPrefix)
}

// ValidSignedURL verifies a full request against the configured secret.
func ValidSignedURL(r *http.Request, id string, action Action) bool {
	q := r.URL.Query()
	if grantID := q.Get("grant_id"); grantID != "" {
		return VerifyGrantSignature(secret(), id, action, q.Get("expires"), q.Get(SignedURLPrefix), grantID, time.Now())
	}
	return VerifySignature(secret(), id, action, q.Get("expires"), q.Get(SignedURLPrefix), time.Now())
}

func ExpiredSignedGrant(r *http.Request, id string, action Action) bool {
	q := r.URL.Query()
	grantID := q.Get("grant_id")
	if grantID == "" {
		return false
	}
	expires, err := strconv.ParseInt(q.Get("expires"), 10, 64)
	if err != nil || time.Now().Unix() <= expires {
		return false
	}
	expected := SignGrant(secret(), id, action, time.Unix(expires, 0), grantID)
	return signatureMatches(expected, q.Get(SignedURLPrefix))
}

func signatureMatches(expected, signature string) bool {
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(signature))))
}
