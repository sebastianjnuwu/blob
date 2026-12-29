package auth

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"

	"blob/src/config"
	"blob/src/lib/logger"

	"github.com/google/uuid"
)

type ctxKey string

const tenantCtxKey ctxKey = "blob_tenant_id"

// VerifyMaster checks whether token matches the configured BLOB_MASTER_TOKEN
// using constant-time comparison. Returns false when BLOB_MASTER_TOKEN is unset.
func VerifyMaster(token string) bool {
	if token == "" || config.Env == nil || config.Env.MasterToken == "" {
		return false
	}
	expected := config.Env.MasterToken
	if len(token) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1
}

// WithTenantID attaches an optional tenant UUID to the request context.
func WithTenantID(ctx context.Context, tenantID *uuid.UUID) context.Context {
	if tenantID == nil || *tenantID == uuid.Nil {
		return ctx
	}
	cp := *tenantID
	return context.WithValue(ctx, tenantCtxKey, &cp)
}

// TenantIDFromContext returns the authenticated tenant UUID, or nil for
// unscoped legacy keys.
func TenantIDFromContext(ctx context.Context) *uuid.UUID {
	if ctx == nil {
		return nil
	}
	v, ok := ctx.Value(tenantCtxKey).(*uuid.UUID)
	if !ok || v == nil || *v == uuid.Nil {
		return nil
	}
	cp := *v
	return &cp
}

// TenantIDFromRequest returns the tenant ID attached by AuthMiddleware /
// RequirePermission, or resolves it from the request credentials if needed.
func TenantIDFromRequest(r *http.Request) *uuid.UUID {
	if r == nil {
		return nil
	}
	if tid := TenantIDFromContext(r.Context()); tid != nil {
		return tid
	}
	if tok := bearerFromRequest(r); tok != "" {
		if k := Verify(tok); k != nil {
			return k.TenantID
		}
	}
	if k := VerifyS3(r); k != nil {
		return k.TenantID
	}
	return nil
}

// TenantPrefix returns the physical storage prefix for a tenant ("users/<uuid>").
func TenantPrefix(tenantID uuid.UUID) string {
	return "users/" + tenantID.String()
}

// ScopeBucket maps a logical bucket/folder into the tenant's isolated namespace
// ("users/<tenant_id>/<bucket>"). Unscoped legacy keys (tenantID == nil) return
// the bucket unchanged.
func ScopeBucket(tenantID *uuid.UUID, bucket string) string {
	clean := strings.Trim(strings.TrimSpace(bucket), "/")
	if tenantID == nil || *tenantID == uuid.Nil {
		return clean
	}
	prefix := TenantPrefix(*tenantID)
	if clean == "" {
		return prefix
	}
	if clean == prefix || strings.HasPrefix(clean, prefix+"/") {
		return clean
	}
	return prefix + "/" + clean
}

// StripTenantPrefix removes "users/<tenant_id>/" from a stored bucket path so
// tenants always see their own logical folder names.
func StripTenantPrefix(tenantID *uuid.UUID, bucket string) string {
	if tenantID == nil || *tenantID == uuid.Nil {
		return bucket
	}
	prefix := TenantPrefix(*tenantID)
	if bucket == prefix {
		return ""
	}
	return strings.TrimPrefix(bucket, prefix+"/")
}

// ExtractTenantIDFromBucket extracts the tenant UUID from a stored bucket path
// of the form "users/<uuid>" or "users/<uuid>/...". Returns nil otherwise.
func ExtractTenantIDFromBucket(storedBucket string) *uuid.UUID {
	if !strings.HasPrefix(storedBucket, "users/") {
		return nil
	}
	rest := strings.TrimPrefix(storedBucket, "users/")
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	id, err := uuid.Parse(rest)
	if err != nil || id == uuid.Nil {
		return nil
	}
	return &id
}

// TenantOwnsBucket reports whether the given stored bucket belongs to tenantID.
// Unscoped legacy keys (tenantID == nil) can only access legacy unscoped buckets
// and are denied access to any tenant namespace ("users/...").
func TenantOwnsBucket(tenantID *uuid.UUID, storedBucket string) bool {
	if tenantID == nil || *tenantID == uuid.Nil {
		return storedBucket != "users" && !strings.HasPrefix(storedBucket, "users/")
	}
	prefix := TenantPrefix(*tenantID)
	return storedBucket == prefix || strings.HasPrefix(storedBucket, prefix+"/")
}

// TenantOwnsBlob enforces both DB-level tenant_id ownership and bucket prefix
// isolation for a blob record.
func TenantOwnsBlob(tenantID *uuid.UUID, blobTenantID *uuid.UUID, storedBucket string) bool {
	if tenantID == nil || *tenantID == uuid.Nil {
		if blobTenantID != nil && *blobTenantID != uuid.Nil {
			return false
		}
		return TenantOwnsBucket(nil, storedBucket)
	}
	if blobTenantID != nil && *blobTenantID != uuid.Nil && *blobTenantID != *tenantID {
		return false
	}
	return TenantOwnsBucket(tenantID, storedBucket)
}

// AuditAdmin writes a structured audit log entry for administrative mutations.
func AuditAdmin(action, target, details string) {
	logger.Server.Info("[AUDIT] action=%s target=%s details=%s", action, target, details)
}
