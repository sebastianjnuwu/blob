package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"sync"
	"time"

	"blob/src/database"
	"blob/src/lib/logger"
	"blob/src/models"

	"github.com/google/uuid"
)

// hmacSecretKey is the settings key holding the HMAC secret for signed URLs.
const hmacSecretKey = "signed_url_secret"

// apiKeyCacheTTL limits how long active API keys stay cached in memory so
// authenticated requests avoid a Postgres round-trip on every call while
// revocations still take effect promptly.
const apiKeyCacheTTL = 30 * time.Second

// apiKeyCacheMaxSize caps in-memory API key caches to prevent unbounded growth.
const apiKeyCacheMaxSize = 1000

type cachedBearerKey struct {
	perms     map[Permission]bool
	tenantID  *uuid.UUID
	expiresAt time.Time
}

type cachedS3Key struct {
	secret    string
	perms     map[Permission]bool
	tenantID  *uuid.UUID
	expiresAt time.Time
}

// InvalidateKeyCaches clears in-memory bearer and S3 key caches so tenant
// blocks, deletions, and key revocations take effect immediately.
func InvalidateKeyCaches() {
	keyCacheMu.Lock()
	clear(bearerCache)
	clear(s3KeyCache)
	keyCacheMu.Unlock()
}

func isTenantActive(tenantID *uuid.UUID) bool {
	if tenantID == nil || *tenantID == uuid.Nil {
		return true
	}
	if database.DB == nil {
		return false
	}
	var status string
	if err := database.DB.Model(&models.Tenant{}).Select("status").Where("id = ?", *tenantID).Scan(&status).Error; err != nil {
		return false
	}
	return status == models.TenantStatusActive
}

var (
	keyCacheMu  sync.RWMutex
	bearerCache = make(map[string]cachedBearerKey)
	s3KeyCache  = make(map[string]cachedS3Key)
)

// signedSecret caches the HMAC secret after bootstrap.
var signedSecret string

// HashToken returns the hex sha256 of a bearer token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// randomToken generates a 64-char hex token.
func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Verify returns the API key when the bearer token matches an active row.
// Only hashes are stored; comparison is constant-time.
func Verify(bearerToken string) *APIKey {
	if bearerToken == "" || database.DB == nil || VerifyMaster(bearerToken) {
		return nil
	}
	want := HashToken(bearerToken)

	now := time.Now()
	keyCacheMu.RLock()
	entry, ok := bearerCache[want]
	keyCacheMu.RUnlock()
	if ok {
		if now.Before(entry.expiresAt) {
			return &APIKey{Token: bearerToken, TenantID: entry.tenantID, Perms: entry.perms}
		}
		keyCacheMu.Lock()
		if cur, exists := bearerCache[want]; exists && !now.Before(cur.expiresAt) {
			delete(bearerCache, want)
		}
		keyCacheMu.Unlock()
	}

	var row models.ApiKey
	if err := database.DB.Where("token_hash = ? AND active = ?", want, true).First(&row).Error; err != nil {
		return nil
	}
	if row.TokenHash == nil || subtle.ConstantTimeCompare([]byte(*row.TokenHash), []byte(want)) != 1 {
		return nil
	}
	if !isTenantActive(row.TenantID) {
		return nil
	}
	perms := parsePermissions(row.Scopes)

	keyCacheMu.Lock()
	if len(bearerCache) >= apiKeyCacheMaxSize {
		pruneNow := time.Now()
		for k, v := range bearerCache {
			if !pruneNow.Before(v.expiresAt) {
				delete(bearerCache, k)
			}
		}
		if len(bearerCache) >= apiKeyCacheMaxSize {
			bearerCache = make(map[string]cachedBearerKey)
		}
	}
	bearerCache[want] = cachedBearerKey{perms: perms, tenantID: row.TenantID, expiresAt: time.Now().Add(apiKeyCacheTTL)}
	keyCacheMu.Unlock()

	return &APIKey{Token: bearerToken, TenantID: row.TenantID, Perms: perms}
}

// S3Credentials returns the plaintext secret and permissions for an access
// key ID, for future SigV4 verification. The secret must stay server-side.
func S3Credentials(accessKeyID string) (string, map[Permission]bool, bool) {
	if accessKeyID == "" || database.DB == nil {
		return "", nil, false
	}

	now := time.Now()
	keyCacheMu.RLock()
	entry, ok := s3KeyCache[accessKeyID]
	keyCacheMu.RUnlock()
	if ok {
		if now.Before(entry.expiresAt) {
			return entry.secret, entry.perms, true
		}
		keyCacheMu.Lock()
		if cur, exists := s3KeyCache[accessKeyID]; exists && !now.Before(cur.expiresAt) {
			delete(s3KeyCache, accessKeyID)
		}
		keyCacheMu.Unlock()
	}

	var row models.ApiKey
	if err := database.DB.Where("access_key_id = ? AND active = ?", accessKeyID, true).First(&row).Error; err != nil {
		return "", nil, false
	}
	if row.Secret == "" || !isTenantActive(row.TenantID) {
		return "", nil, false
	}
	secret, err := DecryptSecret(row.Secret)
	if err != nil || secret == "" {
		return "", nil, false
	}
	perms := parsePermissions(row.Scopes)

	keyCacheMu.Lock()
	if len(s3KeyCache) >= apiKeyCacheMaxSize {
		pruneNow := time.Now()
		for k, v := range s3KeyCache {
			if !pruneNow.Before(v.expiresAt) {
				delete(s3KeyCache, k)
			}
		}
		if len(s3KeyCache) >= apiKeyCacheMaxSize {
			s3KeyCache = make(map[string]cachedS3Key)
		}
	}
	s3KeyCache[accessKeyID] = cachedS3Key{secret: secret, perms: perms, tenantID: row.TenantID, expiresAt: time.Now().Add(apiKeyCacheTTL)}
	keyCacheMu.Unlock()

	return secret, perms, true
}

// S3TenantID returns the tenant ID associated with an active S3 access key,
// or nil for legacy unscoped S3 credentials.
func S3TenantID(accessKeyID string) *uuid.UUID {
	if accessKeyID == "" {
		return nil
	}
	keyCacheMu.RLock()
	entry, ok := s3KeyCache[accessKeyID]
	keyCacheMu.RUnlock()
	if ok && time.Now().Before(entry.expiresAt) {
		return entry.tenantID
	}
	if _, _, valid := S3Credentials(accessKeyID); !valid {
		return nil
	}
	keyCacheMu.RLock()
	entry = s3KeyCache[accessKeyID]
	keyCacheMu.RUnlock()
	return entry.tenantID
}

// API keys are never auto-generated: create them with `blob admin create`.
// EnsureBootstrap creates the HMAC secret for signed URLs when missing.
// API keys are never auto-generated: create them with `blob admin create`.
func EnsureBootstrap() {
	if database.DB == nil {
		logger.Database.Error("bootstrap skipped: database unavailable")
		return
	}

	var s models.Setting
	if err := database.DB.Where("key = ?", hmacSecretKey).First(&s).Error; err != nil {
		secret, rerr := randomToken()
		if rerr != nil {
			logger.Database.Error("bootstrap HMAC secret: %v", rerr)
			return
		}
		s = models.Setting{Key: hmacSecretKey, Value: secret}
		if err := database.DB.Where(models.Setting{Key: hmacSecretKey}).Attrs(models.Setting{Value: secret}).FirstOrCreate(&s).Error; err != nil {
			if err2 := database.DB.Where("key = ?", hmacSecretKey).First(&s).Error; err2 != nil {
				logger.Database.Error("bootstrap HMAC secret: %v", err)
				return
			}
		}
	}
	signedSecret = s.Value
}
