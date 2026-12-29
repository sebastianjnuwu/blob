package repository

import (
	"context"
	"errors"
	"strings"

	"blob/src/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrTenantNotFound      = errors.New("tenant not found")
	ErrTenantQuotaExceeded = errors.New("tenant storage quota exceeded")
	ErrTenantBlocked       = errors.New("tenant account is blocked")
)

type TenantRepository struct {
	db *gorm.DB
}

func NewTenantRepository(db *gorm.DB) *TenantRepository {
	return &TenantRepository{db: db}
}

func (r *TenantRepository) Create(ctx context.Context, t *models.Tenant) error {
	return r.db.WithContext(ctx).Create(t).Error
}

func (r *TenantRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Tenant, error) {
	var t models.Tenant
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTenantNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *TenantRepository) List(ctx context.Context, status, query string, page, limit int) ([]models.Tenant, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	q := r.db.WithContext(ctx).Model(&models.Tenant{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if s := strings.TrimSpace(query); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("LOWER(name) LIKE ? OR LOWER(email) LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []models.Tenant
	if err := q.Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *TenantRepository) UpdateFields(ctx context.Context, id uuid.UUID, updates map[string]any) (*models.Tenant, error) {
	res := r.db.WithContext(ctx).Model(&models.Tenant{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrTenantNotFound
	}
	return r.GetByID(ctx, id)
}

// ReserveQuota atomically verifies the tenant is active and has enough remaining
// quota for delta bytes, incrementing used_bytes inside a row-locked transaction.
func (r *TenantRepository) ReserveQuota(ctx context.Context, tenantID uuid.UUID, delta int64) error {
	if delta <= 0 {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t models.Tenant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", tenantID).First(&t).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTenantNotFound
			}
			return err
		}
		if t.Status != models.TenantStatusActive {
			return ErrTenantBlocked
		}
		if t.QuotaBytes > 0 && t.UsedBytes+delta > t.QuotaBytes {
			return ErrTenantQuotaExceeded
		}
		return tx.Model(&models.Tenant{}).Where("id = ?", tenantID).
			Update("used_bytes", gorm.Expr("used_bytes + ?", delta)).Error
	})
}

// ReleaseQuota decrements a tenant's used_bytes (clamped at 0).
func (r *TenantRepository) ReleaseQuota(ctx context.Context, tenantID uuid.UUID, delta int64) error {
	if delta <= 0 {
		return nil
	}
	return r.db.WithContext(ctx).Model(&models.Tenant{}).Where("id = ?", tenantID).
		Update("used_bytes", gorm.Expr("GREATEST(0, used_bytes - ?)", delta)).Error
}

// RecalculateUsage atomically recomputes used_bytes (committed blobs + in-flight
// multipart reservations) and object_count inside a row-locked transaction so it
// never races with concurrent ReserveQuota/ReleaseQuota calls.
func (r *TenantRepository) RecalculateUsage(ctx context.Context, tenantID uuid.UUID, prefix string) (int64, int64, error) {
	var totalBytes, objectCount int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t models.Tenant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", tenantID).First(&t).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTenantNotFound
			}
			return err
		}

		var blobRow struct {
			Count int64
			Total int64
		}
		if err := tx.Model(&models.Blob{}).
			Select("COUNT(*) AS count, COALESCE(SUM(size), 0) AS total").
			Where("deleted_at IS NULL AND (tenant_id = ? OR bucket = ? OR bucket LIKE ?)", tenantID, prefix, prefix+"/%").
			Scan(&blobRow).Error; err != nil {
			return err
		}

		var reserved int64
		if err := tx.Model(&models.MultipartUpload{}).
			Select("COALESCE(SUM(reserved_bytes), 0)").
			Where("tenant_id = ? AND completed = ?", tenantID, false).
			Scan(&reserved).Error; err != nil {
			return err
		}

		totalBytes = blobRow.Total + reserved
		objectCount = blobRow.Count

		return tx.Model(&models.Tenant{}).Where("id = ?", tenantID).
			Update("used_bytes", totalBytes).Error
	})
	if err != nil {
		return 0, 0, err
	}
	return totalBytes, objectCount, nil
}

func (r *TenantRepository) ListKeys(ctx context.Context, tenantID uuid.UUID) ([]models.ApiKey, error) {
	var keys []models.ApiKey
	err := r.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Order("created_at DESC").Find(&keys).Error
	return keys, err
}

func (r *TenantRepository) CreateKey(ctx context.Context, k *models.ApiKey) error {
	return r.db.WithContext(ctx).Create(k).Error
}

func (r *TenantRepository) RevokeKey(ctx context.Context, tenantID, keyID uuid.UUID) error {
	res := r.db.WithContext(ctx).Model(&models.ApiKey{}).
		Where("id = ? AND tenant_id = ?", keyID, tenantID).
		Update("active", false)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *TenantRepository) DeleteKeysForTenant(ctx context.Context, tenantID uuid.UUID) error {
	return r.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Delete(&models.ApiKey{}).Error
}

func (r *TenantRepository) Delete(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Where("id = ?", id).Delete(&models.Tenant{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrTenantNotFound
	}
	return nil
}

func (r *TenantRepository) ListBlobsByPrefix(ctx context.Context, prefix string) ([]models.Blob, error) {
	var blobs []models.Blob
	err := r.db.WithContext(ctx).
		Where("bucket = ? OR bucket LIKE ?", prefix, prefix+"/%").
		Find(&blobs).Error
	return blobs, err
}
