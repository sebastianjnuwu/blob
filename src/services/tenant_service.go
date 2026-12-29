package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"blob/src/auth"
	"blob/src/database"
	"blob/src/lib/logger"
	"blob/src/models"
	"blob/src/repository"

	"github.com/google/uuid"
)

const defaultTenantQuotaBytes = 10 * 1024 * 1024 * 1024 // 10 GiB

type TenantService struct {
	repo *repository.TenantRepository
}

var Tenants *TenantService

func InitTenantService() *TenantService {
	Tenants = &TenantService{
		repo: repository.NewTenantRepository(database.DB),
	}
	return Tenants
}

type IssuedKey struct {
	ID          uuid.UUID `json:"id"`
	Type        string    `json:"type"`
	Label       string    `json:"label"`
	Scopes      string    `json:"scopes"`
	Token       string    `json:"token,omitempty"`
	AccessKeyID string    `json:"access_key_id,omitempty"`
	SecretKey   string    `json:"secret_key,omitempty"`
}

type TenantUsage struct {
	TenantID           uuid.UUID `json:"tenant_id"`
	UsedBytes          int64     `json:"used_bytes"`
	QuotaBytes         int64     `json:"quota_bytes"`
	ObjectCount        int64     `json:"object_count"`
	UtilizationPercent float64   `json:"utilization_percent"`
}

func randHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *TenantService) Create(ctx context.Context, name, email string, quotaBytes int64, issueKeys bool) (*models.Tenant, []IssuedKey, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	if name == "" || email == "" || !strings.Contains(email, "@") {
		return nil, nil, errors.New("valid name and email are required")
	}
	if quotaBytes <= 0 {
		quotaBytes = defaultTenantQuotaBytes
	}
	t := &models.Tenant{
		Name:       name,
		Email:      email,
		QuotaBytes: quotaBytes,
		Status:     models.TenantStatusActive,
	}
	if err := s.repo.Create(ctx, t); err != nil {
		return nil, nil, err
	}
	auth.AuditAdmin("tenant.create", t.ID.String(), fmt.Sprintf("email=%s quota=%d", t.Email, t.QuotaBytes))

	var keys []IssuedKey
	if issueKeys {
		if bk, err := s.IssueKey(ctx, t.ID, "bearer", name+"-bearer", "read,write,delete"); err == nil {
			keys = append(keys, *bk)
		}
		if sk, err := s.IssueKey(ctx, t.ID, "s3", name+"-s3", "read,write,delete"); err == nil {
			keys = append(keys, *sk)
		}
	}
	return t, keys, nil
}

func (s *TenantService) GetByID(ctx context.Context, id uuid.UUID) (*models.Tenant, []models.ApiKey, error) {
	t, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	keys, err := s.repo.ListKeys(ctx, id)
	if err != nil {
		return t, nil, err
	}
	return t, keys, nil
}

func (s *TenantService) List(ctx context.Context, status, query string, page, limit int) ([]models.Tenant, int64, error) {
	return s.repo.List(ctx, status, query, page, limit)
}

func (s *TenantService) Update(ctx context.Context, id uuid.UUID, name, email, status *string) (*models.Tenant, error) {
	updates := make(map[string]any)
	if name != nil {
		v := strings.TrimSpace(*name)
		if v == "" {
			return nil, errors.New("name cannot be empty")
		}
		updates["name"] = v
	}
	if email != nil {
		v := strings.ToLower(strings.TrimSpace(*email))
		if v == "" || !strings.Contains(v, "@") {
			return nil, errors.New("invalid email")
		}
		updates["email"] = v
	}
	if status != nil {
		v := strings.ToLower(strings.TrimSpace(*status))
		if v != models.TenantStatusActive && v != models.TenantStatusBlocked {
			return nil, errors.New("status must be active or blocked")
		}
		updates["status"] = v
	}
	if len(updates) == 0 {
		return s.repo.GetByID(ctx, id)
	}
	t, err := s.repo.UpdateFields(ctx, id, updates)
	if err != nil {
		return nil, err
	}
	if status != nil {
		auth.InvalidateKeyCaches()
	}
	auth.AuditAdmin("tenant.update", id.String(), fmt.Sprintf("fields=%v", updates))
	return t, nil
}

func (s *TenantService) UpdateQuota(ctx context.Context, id uuid.UUID, quotaBytes int64) (*models.Tenant, error) {
	if quotaBytes <= 0 {
		return nil, errors.New("quota_bytes must be positive")
	}
	t, err := s.repo.UpdateFields(ctx, id, map[string]any{"quota_bytes": quotaBytes})
	if err != nil {
		return nil, err
	}
	auth.AuditAdmin("tenant.quota", id.String(), fmt.Sprintf("quota_bytes=%d", quotaBytes))
	return t, nil
}

func (s *TenantService) Usage(ctx context.Context, id uuid.UUID) (*TenantUsage, error) {
	t, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	prefix := auth.TenantPrefix(id)
	used, count, err := s.repo.RecalculateUsage(ctx, id, prefix)
	if err != nil {
		return nil, err
	}
	pct := 0.0
	if t.QuotaBytes > 0 {
		pct = (float64(used) / float64(t.QuotaBytes)) * 100.0
	}
	return &TenantUsage{
		TenantID:           id,
		UsedBytes:          used,
		QuotaBytes:         t.QuotaBytes,
		ObjectCount:        count,
		UtilizationPercent: pct,
	}, nil
}

func (s *TenantService) IssueKey(ctx context.Context, tenantID uuid.UUID, keyType, label, scopes string) (*IssuedKey, error) {
	if _, err := s.repo.GetByID(ctx, tenantID); err != nil {
		return nil, err
	}
	keyType = strings.ToLower(strings.TrimSpace(keyType))
	if keyType == "" {
		keyType = "bearer"
	}
	if scopes == "" {
		scopes = "read,write,delete"
	}
	if label == "" {
		label = "tenant-" + keyType
	}
	tid := tenantID

	switch keyType {
	case "bearer":
		raw, err := randHex(32)
		if err != nil {
			return nil, err
		}
		plain := "blob_" + raw
		hash := auth.HashToken(plain)
		k := &models.ApiKey{
			TenantID:  &tid,
			Label:     label,
			TokenHash: &hash,
			Scopes:    scopes,
			Active:    true,
		}
		if err := s.repo.CreateKey(ctx, k); err != nil {
			return nil, err
		}
		auth.AuditAdmin("tenant.key.create", tenantID.String(), fmt.Sprintf("type=bearer key_id=%s", k.ID))
		return &IssuedKey{ID: k.ID, Type: "bearer", Label: k.Label, Scopes: k.Scopes, Token: plain}, nil

	case "s3":
		akHex, err := randHex(10)
		if err != nil {
			return nil, err
		}
		skHex, err := randHex(24)
		if err != nil {
			return nil, err
		}
		accessKey := "BLOB" + strings.ToUpper(akHex)
		storedSecret, err := auth.EncryptSecret(skHex)
		if err != nil {
			return nil, err
		}
		k := &models.ApiKey{
			TenantID:    &tid,
			Label:       label,
			AccessKeyID: &accessKey,
			Secret:      storedSecret,
			Scopes:      scopes,
			Active:      true,
		}
		if err := s.repo.CreateKey(ctx, k); err != nil {
			return nil, err
		}
		auth.AuditAdmin("tenant.key.create", tenantID.String(), fmt.Sprintf("type=s3 key_id=%s", k.ID))
		return &IssuedKey{ID: k.ID, Type: "s3", Label: k.Label, Scopes: k.Scopes, AccessKeyID: accessKey, SecretKey: skHex}, nil

	default:
		return nil, errors.New("type must be bearer or s3")
	}
}

func (s *TenantService) RevokeKey(ctx context.Context, tenantID, keyID uuid.UUID) error {
	if err := s.repo.RevokeKey(ctx, tenantID, keyID); err != nil {
		return err
	}
	auth.InvalidateKeyCaches()
	auth.AuditAdmin("tenant.key.revoke", tenantID.String(), fmt.Sprintf("key_id=%s", keyID))
	return nil
}

// Delete marks the tenant as deleting, immediately revokes all API keys and
// invalidates auth caches, and schedules asynchronous background cleanup of
// all tenant blobs and the tenant record.
func (s *TenantService) Delete(ctx context.Context, id uuid.UUID) error {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		return err
	}
	if _, err := s.repo.UpdateFields(ctx, id, map[string]any{"status": models.TenantStatusDeleting}); err != nil {
		return err
	}
	if err := s.repo.DeleteKeysForTenant(ctx, id); err != nil {
		return err
	}
	auth.InvalidateKeyCaches()
	auth.AuditAdmin("tenant.delete.scheduled", id.String(), "status=deleting keys_revoked=true")

	go s.cleanupTenantAsync(id)
	return nil
}

func (s *TenantService) cleanupTenantAsync(id uuid.UUID) {
	bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	prefix := auth.TenantPrefix(id)
	blobs, err := s.repo.ListBlobsByPrefix(bgCtx, prefix)
	if err != nil {
		logger.Server.Error("[AUDIT] tenant.delete.failed tenant=%s err=%v", id.String(), err)
		return
	}

	deletedCount := 0
	failedCount := 0
	if Blobs != nil {
		for _, b := range blobs {
			if err := Blobs.Delete(bgCtx, b.ID); err != nil {
				failedCount++
				logger.Server.Error("[AUDIT] tenant.delete.blob_error tenant=%s blob=%s err=%v", id.String(), b.ID.String(), err)
				continue
			}
			deletedCount++
		}
	}

	if failedCount > 0 {
		logger.Server.Error("[AUDIT] tenant.delete.incomplete tenant=%s deleted=%d failed=%d (tenant kept in deleting state)", id.String(), deletedCount, failedCount)
		return
	}

	if err := s.repo.Delete(bgCtx, id); err != nil && !errors.Is(err, repository.ErrTenantNotFound) {
		logger.Server.Error("[AUDIT] tenant.delete.record_error tenant=%s err=%v", id.String(), err)
		return
	}
	auth.InvalidateKeyCaches()
	auth.AuditAdmin("tenant.delete.completed", id.String(), fmt.Sprintf("deleted_blobs=%d", deletedCount))
}

func (s *TenantService) ReserveQuota(ctx context.Context, tenantID *uuid.UUID, delta int64) error {
	if s == nil || tenantID == nil || *tenantID == uuid.Nil || delta <= 0 {
		return nil
	}
	return s.repo.ReserveQuota(ctx, *tenantID, delta)
}

func (s *TenantService) ReleaseQuota(ctx context.Context, tenantID *uuid.UUID, delta int64) {
	if s == nil || tenantID == nil || *tenantID == uuid.Nil || delta <= 0 {
		return
	}
	_ = s.repo.ReleaseQuota(ctx, *tenantID, delta)
}

type MigrateLegacyResult struct {
	TenantID  uuid.UUID `json:"tenant_id"`
	DryRun    bool      `json:"dry_run"`
	Found     int       `json:"found"`
	Migrated  int       `json:"migrated"`
	UsedBytes int64     `json:"used_bytes"`
}

// MigrateLegacy moves all unscoped legacy blobs (bucket NOT LIKE 'users/%')
// into users/<tenant_id>/<bucket> while preserving every /blob/{id} URL.
func (s *TenantService) MigrateLegacy(ctx context.Context, tenantID uuid.UUID, dryRun bool) (*MigrateLegacyResult, error) {
	if _, err := s.repo.GetByID(ctx, tenantID); err != nil {
		return nil, err
	}
	var blobs []models.Blob
	if err := database.DB.WithContext(ctx).
		Where("bucket NOT LIKE ?", "users/%").
		Find(&blobs).Error; err != nil {
		return nil, err
	}
	res := &MigrateLegacyResult{
		TenantID: tenantID,
		DryRun:   dryRun,
		Found:    len(blobs),
	}
	if dryRun || len(blobs) == 0 {
		return res, nil
	}
	if Blobs == nil {
		return nil, errors.New("blob service unavailable")
	}
	for _, b := range blobs {
		oldBucket := b.Bucket
		newBucket := auth.ScopeBucket(&tenantID, oldBucket)
		srcBucket, srcKey := BucketKey(b.Path)
		if srcBucket == "" {
			srcBucket = oldBucket
		}
		if srcKey == "" {
			srcKey = b.Filename
		}
		if err := Blobs.storage.Move(ctx, srcBucket, srcKey, newBucket, srcKey); err != nil {
			return res, err
		}
		newPath := newBucket + "/" + srcKey
		if err := database.DB.WithContext(ctx).Model(&models.Blob{}).
			Where("id = ?", b.ID).
			Updates(map[string]any{"tenant_id": tenantID, "bucket": newBucket, "path": newPath}).Error; err != nil {
			return res, err
		}
		Blobs.cache.Invalidate(b.ID, oldBucket, b.Filename)
		Blobs.cache.InvalidateKey(newBucket, b.Filename)
		res.Migrated++
	}
	if u, err := s.Usage(ctx, tenantID); err == nil {
		res.UsedBytes = u.UsedBytes
	}
	auth.AuditAdmin("tenant.migrate_legacy", tenantID.String(), fmt.Sprintf("migrated=%d used_bytes=%d", res.Migrated, res.UsedBytes))
	return res, nil
}
