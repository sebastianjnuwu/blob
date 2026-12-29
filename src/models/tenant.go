package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	TenantStatusActive   = "active"
	TenantStatusBlocked  = "blocked"
	TenantStatusDeleting = "deleting"
)

// Tenant represents an isolated multi-tenant storage account administered via
// the Master Token (/admin/users/*).
type Tenant struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Name       string    `gorm:"type:text;not null" json:"name"`
	Email      string    `gorm:"type:text;not null;uniqueIndex" json:"email"`
	QuotaBytes int64     `gorm:"type:bigint;not null;default:10737418240" json:"quota_bytes"`
	UsedBytes  int64     `gorm:"type:bigint;not null;default:0" json:"used_bytes"`
	Status     string    `gorm:"type:text;not null;default:'active';index" json:"status"`
	CreatedAt  time.Time `gorm:"type:timestamptz;not null;autoCreateTime" json:"created_at"`
	UpdatedAt  time.Time `gorm:"type:timestamptz;not null;autoUpdateTime" json:"updated_at"`
}

func (t *Tenant) BeforeCreate(tx *gorm.DB) error {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	if t.Status == "" {
		t.Status = TenantStatusActive
	}
	return nil
}
