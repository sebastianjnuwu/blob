package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Blob struct {
	ID            uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	TenantID      *uuid.UUID     `gorm:"type:uuid;index" json:"tenant_id,omitempty"`
	Bucket        string         `gorm:"type:text;not null;index:idx_blobs_bucket_filename_created,priority:1;index:idx_blobs_bucket_created,priority:1" json:"bucket"`
	Filename      string         `gorm:"type:text;not null;index:idx_blobs_bucket_filename_created,priority:2" json:"filename"`
	Mime          string         `gorm:"type:text;not null" json:"mime"`
	Size          int64          `gorm:"type:bigint;not null" json:"size"`
	Hash          string         `gorm:"type:text;not null;index:idx_blobs_hash_created,priority:1" json:"hash"`
	Path          string         `gorm:"type:text;not null;index:idx_blobs_path" json:"path"`
	Public        *bool          `gorm:"type:boolean" json:"public,omitempty"`
	DownloadCount int            `gorm:"type:int" json:"download_count"`
	ViewCount     int            `gorm:"type:int" json:"view_count"`
	Metadata      datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`
	CreatedAt     time.Time      `gorm:"type:timestamptz;not null;autoCreateTime;index:idx_blobs_bucket_filename_created,priority:3,sort:desc;index:idx_blobs_bucket_created,priority:2,sort:desc;index:idx_blobs_hash_created,priority:2,sort:desc;index:idx_blobs_deleted_created,priority:2,sort:desc" json:"created_at"`
	UpdatedAt     time.Time      `gorm:"type:timestamptz;not null;autoUpdateTime" json:"updated_at"`
	ExpiresAt     *time.Time     `gorm:"type:timestamptz;index:idx_blobs_expires_at" json:"expires_at,omitempty"`
	DeletedAt     *time.Time     `gorm:"type:timestamptz;index:idx_blobs_deleted_created,priority:1" json:"deleted_at,omitempty"`
}

func (b *Blob) BeforeCreate(tx *gorm.DB) (err error) {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	return
}
