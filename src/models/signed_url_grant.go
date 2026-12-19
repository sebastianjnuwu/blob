package models

import (
	"time"

	"github.com/google/uuid"
)

type SignedURLGrant struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey"`
	BlobID        uuid.UUID `gorm:"type:uuid;not null;index"`
	ExpiresHours  int64     `gorm:"type:bigint;not null"`
	ExpiresAt     time.Time `gorm:"type:timestamptz;not null;index"`
	MaxDownloads  int64     `gorm:"type:bigint;not null"`
	DownloadsUsed int64     `gorm:"type:bigint;not null;default:0"`
	CreatedAt     time.Time `gorm:"type:timestamptz;not null;autoCreateTime"`
}
