package auth

import (
	"strings"
	"testing"

	"blob/src/config"

	"github.com/google/uuid"
)

func TestLegacyKeyIsolatedFromTenantBlobs(t *testing.T) {
	tenantA := uuid.New()
	tenantB := uuid.New()

	// Legacy unscoped key (nil) can access legacy buckets, NEVER users/...
	if !TenantOwnsBucket(nil, "uploads/images") {
		t.Fatal("legacy key should access legacy bucket")
	}
	if TenantOwnsBucket(nil, "users/"+tenantA.String()+"/images") {
		t.Fatal("legacy key must NOT access tenant bucket")
	}
	if TenantOwnsBucket(nil, "users") {
		t.Fatal("legacy key must NOT access users root")
	}
	if TenantOwnsBlob(nil, &tenantA, "uploads/images") {
		t.Fatal("legacy key must NOT access blob with non-nil tenant_id")
	}
	if !TenantOwnsBlob(nil, nil, "uploads/images") {
		t.Fatal("legacy key should access legacy blob with nil tenant_id")
	}

	// Tenant A cannot access Tenant B's blob even if bucket/tenant_id mismatched
	if TenantOwnsBlob(&tenantA, &tenantB, "users/"+tenantA.String()+"/images") {
		t.Fatal("tenant A must NOT access blob whose tenant_id is tenant B")
	}
	if TenantOwnsBlob(&tenantA, &tenantA, "users/"+tenantB.String()+"/images") {
		t.Fatal("tenant A must NOT access bucket under tenant B prefix")
	}
	if !TenantOwnsBlob(&tenantA, &tenantA, "users/"+tenantA.String()+"/images") {
		t.Fatal("tenant A should access its own blob")
	}
}

func TestExtractTenantIDFromBucket(t *testing.T) {
	id := uuid.New()
	got := ExtractTenantIDFromBucket("users/" + id.String() + "/media/avatars")
	if got == nil || *got != id {
		t.Fatalf("expected %s, got %v", id, got)
	}
	if ExtractTenantIDFromBucket("legacy/media") != nil {
		t.Fatal("expected nil for legacy bucket")
	}
	if ExtractTenantIDFromBucket("users/not-a-uuid/media") != nil {
		t.Fatal("expected nil for invalid uuid")
	}
}

func TestEncryptDecryptSecretAESGCM(t *testing.T) {
	prev := config.Env
	t.Cleanup(func() { config.Env = prev })

	config.Env = &config.Config{EncryptionKey: "super-secret-encryption-key-for-test"}

	plain := "0123456789abcdef0123456789abcdef0123456789abcdef"
	enc1, err := EncryptSecret(plain)
	if err != nil {
		t.Fatalf("EncryptSecret failed: %v", err)
	}
	if !strings.HasPrefix(enc1, secretEncPrefix) {
		t.Fatalf("expected %q prefix, got %q", secretEncPrefix, enc1)
	}
	if strings.Contains(enc1, plain) {
		t.Fatal("ciphertext must not contain plaintext")
	}

	enc2, err := EncryptSecret(plain)
	if err != nil {
		t.Fatalf("second EncryptSecret failed: %v", err)
	}
	if enc1 == enc2 {
		t.Fatal("AES-GCM nonces must be unique per encryption")
	}

	dec, err := DecryptSecret(enc1)
	if err != nil {
		t.Fatalf("DecryptSecret failed: %v", err)
	}
	if dec != plain {
		t.Fatalf("expected %q, got %q", plain, dec)
	}

	// Tampered ciphertext must fail authentication
	tampered := enc1[:len(enc1)-2] + "AA"
	if _, err := DecryptSecret(tampered); err == nil {
		t.Fatal("expected tampered ciphertext to fail decryption")
	}

	// Wrong key must fail decryption
	config.Env = &config.Config{EncryptionKey: "wrong-key"}
	if _, err := DecryptSecret(enc1); err == nil {
		t.Fatal("expected wrong key to fail decryption")
	}

	// Legacy plaintext remains readable for backward compatibility
	legacyDec, err := DecryptSecret("legacy-plaintext-secret")
	if err != nil || legacyDec != "legacy-plaintext-secret" {
		t.Fatalf("expected legacy plaintext passthrough, got %q, %v", legacyDec, err)
	}
}
