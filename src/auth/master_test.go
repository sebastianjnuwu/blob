package auth

import (
	"context"
	"testing"

	"blob/src/config"

	"github.com/google/uuid"
)

func TestVerifyMaster(t *testing.T) {
	orig := config.Env
	defer func() { config.Env = orig }()

	config.Env = &config.Config{MasterToken: ""}
	if VerifyMaster("blob_master_secret") {
		t.Fatal("expected VerifyMaster to reject when BLOB_MASTER_TOKEN is unset")
	}

	config.Env = &config.Config{MasterToken: "blob_master_supersecret123"}
	if !VerifyMaster("blob_master_supersecret123") {
		t.Fatal("expected VerifyMaster to accept exact master token")
	}
	if VerifyMaster("blob_master_wrongsecret123") {
		t.Fatal("expected VerifyMaster to reject wrong master token")
	}
	if VerifyMaster("") {
		t.Fatal("expected VerifyMaster to reject empty token")
	}
	if Verify("blob_master_supersecret123") != nil {
		t.Fatal("expected data Verify() to reject master token")
	}
}

func TestTenantScopingAndIDORPrevention(t *testing.T) {
	tenantA := uuid.New()
	tenantB := uuid.New()

	// Legacy unscoped key (tenantID == nil) remains unchanged
	if got := ScopeBucket(nil, "images/banners"); got != "images/banners" {
		t.Fatalf("legacy ScopeBucket = %q, want images/banners", got)
	}
	if !TenantOwnsBucket(nil, "anything/here") {
		t.Fatal("legacy key should retain access to unscoped buckets")
	}

	// Tenant A scoping
	scopedA := ScopeBucket(&tenantA, "images/banners")
	wantA := "users/" + tenantA.String() + "/images/banners"
	if scopedA != wantA {
		t.Fatalf("ScopeBucket(A) = %q, want %q", scopedA, wantA)
	}
	// Idempotent double-scoping
	if got := ScopeBucket(&tenantA, scopedA); got != wantA {
		t.Fatalf("double ScopeBucket(A) = %q, want %q", got, wantA)
	}
	// StripTenantPrefix restores logical path
	if got := StripTenantPrefix(&tenantA, scopedA); got != "images/banners" {
		t.Fatalf("StripTenantPrefix(A) = %q, want images/banners", got)
	}

	// Cross-tenant IDOR prevention
	if !TenantOwnsBucket(&tenantA, scopedA) {
		t.Fatal("Tenant A must own its own scoped bucket")
	}
	if TenantOwnsBucket(&tenantB, scopedA) {
		t.Fatal("Tenant B must NOT own Tenant A's bucket (IDOR)")
	}
	if TenantOwnsBucket(&tenantA, "legacy/bucket") {
		t.Fatal("Tenant A must NOT own legacy unscoped buckets")
	}
}

func TestTenantContextRoundTrip(t *testing.T) {
	tid := uuid.New()
	ctx := WithTenantID(context.Background(), &tid)
	got := TenantIDFromContext(ctx)
	if got == nil || *got != tid {
		t.Fatalf("TenantIDFromContext = %v, want %s", got, tid)
	}
	if TenantIDFromContext(context.Background()) != nil {
		t.Fatal("expected nil tenant ID on empty context")
	}
}
