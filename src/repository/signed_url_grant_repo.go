package repository

import (
	"context"
	"errors"
	"time"

	"blob/src/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrSignedURLGrantConflict = errors.New("signed URL grant settings conflict")
var ErrSignedURLGrantBlobPublic = errors.New("download-limited grants require a private blob")
var ErrActiveSignedURLGrants = errors.New("blob has active signed URL grants")

func (r *BlobRepository) CreateOrGetSignedURLGrant(ctx context.Context, grant *models.SignedURLGrant) (*models.SignedURLGrant, error) {
	var resultGrant *models.SignedURLGrant
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var blob models.Blob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&blob, "id = ?", grant.BlobID).Error; err != nil {
			return err
		}
		if blob.Public != nil && *blob.Public {
			return ErrSignedURLGrantBlobPublic
		}

		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(grant)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			resultGrant = grant
			return nil
		}

		var existing models.SignedURLGrant
		if err := tx.Take(&existing, "id = ?", grant.ID).Error; err != nil {
			return err
		}
		if existing.BlobID != grant.BlobID ||
			existing.ExpiresHours != grant.ExpiresHours ||
			existing.MaxDownloads != grant.MaxDownloads {
			return ErrSignedURLGrantConflict
		}
		resultGrant = &existing
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resultGrant, nil
}

func (r *BlobRepository) ConsumeSignedURLGrant(ctx context.Context, grantID, blobID uuid.UUID, expiresAt, now time.Time) (bool, error) {
	result := r.db.WithContext(ctx).
		Model(&models.SignedURLGrant{}).
		Where(
			"id = ? AND blob_id = ? AND expires_at = ? AND expires_at > ? AND downloads_used < max_downloads",
			grantID,
			blobID,
			expiresAt,
			now,
		).
		UpdateColumn("downloads_used", gorm.Expr("downloads_used + 1"))
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}
