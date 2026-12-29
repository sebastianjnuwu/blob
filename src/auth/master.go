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

// TenantOwnsBucket reports whether the given stored bucket belongs to tenantID.
// For unscoped legacy keys (tenantID == nil), it returns true.
func TenantOwnsBucket(tenantID *uuid.UUID, storedBucket string) bool {
	if tenantID == nil || *tenantID == uuid.Nil {
		return true
	}
	prefix := TenantPrefix(*tenantID)
	return storedBucket == prefix || strings.HasPrefix(storedBucket, prefix+"/")
}

// AuditAdmin writes a structured audit log entry for administrative mutations.
func AuditAdmin(action, target, details string) {
	logger.Server.Info("[AUDIT] action=%s target=%s details=%s", action, target, details)
}
