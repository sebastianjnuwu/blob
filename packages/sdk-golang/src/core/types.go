package core

import "net/http"

// Options configures a Blob SDK Client.
type Options struct {
	BaseURL     string
	APIKey      string
	MasterToken string
	HTTPClient  *http.Client
	Headers     map[string]string
}

// BlobObject represents a stored blob record.
type BlobObject struct {
	ID            string         `json:"id"`
	TenantID      string         `json:"tenant_id,omitempty"`
	Bucket        string         `json:"bucket,omitempty"`
	Filename      string         `json:"filename,omitempty"`
	Mime          string         `json:"mime,omitempty"`
	Size          int64          `json:"size,omitempty"`
	Hash          string         `json:"hash,omitempty"`
	Path          string         `json:"path,omitempty"`
	Public        *bool          `json:"public,omitempty"`
	DownloadCount int            `json:"download_count,omitempty"`
	ViewCount     int            `json:"view_count,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	ExpiresAt     *string        `json:"expires_at,omitempty"`
	CreatedAt     string         `json:"created_at,omitempty"`
	UpdatedAt     string         `json:"updated_at,omitempty"`
}

// UploadOptions configures an object upload.
type UploadOptions struct {
	Bucket    string
	FileName  string
	Key       string
	Public    *bool
	Metadata  map[string]any
	ExpiresAt string
}

// ListBlobsOptions filters GET /blob.
type ListBlobsOptions struct {
	Prefix   string
	Bucket   string
	Page     int
	Limit    int
	PageSize int
	Meta     map[string]string
}

// ListBlobsResponse is returned by List.
type ListBlobsResponse struct {
	Blobs   []BlobObject `json:"blobs,omitempty"`
	Items   []BlobObject `json:"items,omitempty"`
	Page    int          `json:"page,omitempty"`
	PerPage int          `json:"per_page,omitempty"`
	Count   int          `json:"count,omitempty"`
	Pages   int          `json:"pages,omitempty"`
	Total   int          `json:"total,omitempty"`
}

// SignOptions configures POST /blob/{id}/sign.
type SignOptions struct {
	ExpiresHours int    `json:"expires_hours"`
	MaxDownloads int    `json:"max_downloads,omitempty"`
	GrantID      string `json:"grant_id,omitempty"`
}

// DownloadURLParams are optional query params for GetDownloadURL.
type DownloadURLParams struct {
	GrantID   string
	Expires   int64
	Signature string
}

// InitiateMultipartInput configures POST /blob/initiate.
type InitiateMultipartInput struct {
	Bucket      string         `json:"bucket,omitempty"`
	Filename    string         `json:"filename"`
	ContentType string         `json:"content_type,omitempty"`
	Size        int64          `json:"size,omitempty"`
	Public      *bool          `json:"public,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// TenantUser represents a multi-tenant account.
type TenantUser struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Status     string `json:"status"`
	QuotaBytes int64  `json:"quota_bytes"`
	UsedBytes  int64  `json:"used_bytes,omitempty"`
	CreatedAt  string `json:"created_at,omitempty"`
	UpdatedAt  string `json:"updated_at,omitempty"`
}

// CreateTenantInput configures POST /admin/users.
type CreateTenantInput struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	QuotaBytes int64  `json:"quota_bytes"`
	CreateKeys bool   `json:"create_keys,omitempty"`
}

// ListTenantsOptions filters GET /admin/users.
type ListTenantsOptions struct {
	Status string
	Q      string
	Page   int
	Limit  int
}

// UpdateTenantInput configures PATCH /admin/users/{id}.
type UpdateTenantInput struct {
	Name   string `json:"name,omitempty"`
	Email  string `json:"email,omitempty"`
	Status string `json:"status,omitempty"`
}

// TenantUsage is returned by GET /admin/users/{id}/usage.
type TenantUsage struct {
	UsedBytes          int64   `json:"used_bytes"`
	QuotaBytes         int64   `json:"quota_bytes"`
	ObjectCount        int64   `json:"object_count"`
	UtilizationPercent float64 `json:"utilization_percent"`
}

// IssueKeyInput configures POST /admin/users/{id}/keys.
type IssueKeyInput struct {
	Type   string `json:"type"`
	Label  string `json:"label,omitempty"`
	Scopes string `json:"scopes,omitempty"`
}
