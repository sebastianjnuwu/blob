package blobsdk

import (
	"context"
	"net/http"

	"github.com/sebastianjnuwu/blob/packages/sdk-golang/src/core"
	"github.com/sebastianjnuwu/blob/packages/sdk-golang/src/modules"
)

// Re-exported core types for ergonomic usage at the package root.
type (
	APIError               = core.APIError
	Options                = core.Options
	BlobObject             = core.BlobObject
	UploadOptions          = core.UploadOptions
	ListBlobsOptions       = core.ListBlobsOptions
	ListBlobsResponse      = core.ListBlobsResponse
	SignOptions            = core.SignOptions
	DownloadURLParams      = core.DownloadURLParams
	InitiateMultipartInput = core.InitiateMultipartInput
	TenantUser             = core.TenantUser
	CreateTenantInput      = core.CreateTenantInput
	ListTenantsOptions     = core.ListTenantsOptions
	UpdateTenantInput      = core.UpdateTenantInput
	TenantUsage            = core.TenantUsage
	IssueKeyInput          = core.IssueKeyInput
)

// Client is the main entry point for interacting with the Blob API.
type Client struct {
	http *core.HTTPClient
	*modules.ObjectsModule
	*modules.MultipartModule
	*modules.FoldersModule
	Admin *modules.AdminModule
}

// NewClient creates a new Blob SDK client.
func NewClient(opts Options) *Client {
	h := core.NewHTTPClient(opts)
	return &Client{
		http:            h,
		ObjectsModule:   modules.NewObjectsModule(h),
		MultipartModule: modules.NewMultipartModule(h),
		FoldersModule:   modules.NewFoldersModule(h),
		Admin:           modules.NewAdminModule(h),
	}
}

// Health calls GET /health.
func (c *Client) Health(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.http.DoJSON(ctx, http.MethodGet, "/health", nil, core.AuthNone, &out)
	return out, err
}

// Version calls GET /version.
func (c *Client) Version(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.http.DoJSON(ctx, http.MethodGet, "/version", nil, core.AuthNone, &out)
	return out, err
}

// Metrics calls GET /metrics (requires tenant Bearer API key).
func (c *Client) Metrics(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.http.DoJSON(ctx, http.MethodGet, "/metrics", nil, core.AuthBearer, &out)
	return out, err
}
