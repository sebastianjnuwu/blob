package modules

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/sebastianjnuwu/blob/packages/sdk-golang/src/core"
)

// AdminModule provides privileged multi-tenant management (/admin/users/*).
type AdminModule struct {
	http *core.HTTPClient
}

func NewAdminModule(h *core.HTTPClient) *AdminModule {
	return &AdminModule{http: h}
}

func (a *AdminModule) CreateUser(ctx context.Context, input core.CreateTenantInput) (map[string]any, error) {
	var out map[string]any
	err := a.http.DoJSON(ctx, http.MethodPost, "/admin/users", input, core.AuthMaster, &out)
	return out, err
}

func (a *AdminModule) ListUsers(ctx context.Context, opts *core.ListTenantsOptions) (map[string]any, error) {
	q := url.Values{}
	if opts != nil {
		if opts.Status != "" {
			q.Set("status", opts.Status)
		}
		if opts.Q != "" {
			q.Set("q", opts.Q)
		}
		if opts.Page > 0 {
			q.Set("page", strconv.Itoa(opts.Page))
		}
		if opts.Limit > 0 {
			q.Set("limit", strconv.Itoa(opts.Limit))
		}
	}
	path := "/admin/users"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out map[string]any
	err := a.http.DoJSON(ctx, http.MethodGet, path, nil, core.AuthMaster, &out)
	return out, err
}

func (a *AdminModule) GetUser(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	err := a.http.DoJSON(ctx, http.MethodGet, "/admin/users/"+url.PathEscape(id), nil, core.AuthMaster, &out)
	return out, err
}

func (a *AdminModule) UpdateUser(ctx context.Context, id string, input core.UpdateTenantInput) (*core.TenantUser, error) {
	var out core.TenantUser
	err := a.http.DoJSON(ctx, http.MethodPatch, "/admin/users/"+url.PathEscape(id), input, core.AuthMaster, &out)
	return &out, err
}

func (a *AdminModule) UpdateQuota(ctx context.Context, id string, quotaBytes int64) (*core.TenantUser, error) {
	var out core.TenantUser
	err := a.http.DoJSON(
		ctx,
		http.MethodPatch,
		"/admin/users/"+url.PathEscape(id)+"/quota",
		map[string]int64{"quota_bytes": quotaBytes},
		core.AuthMaster,
		&out,
	)
	return &out, err
}

func (a *AdminModule) GetUsage(ctx context.Context, id string) (*core.TenantUsage, error) {
	var out core.TenantUsage
	err := a.http.DoJSON(ctx, http.MethodGet, "/admin/users/"+url.PathEscape(id)+"/usage", nil, core.AuthMaster, &out)
	return &out, err
}

func (a *AdminModule) IssueKey(ctx context.Context, id string, input core.IssueKeyInput) (map[string]any, error) {
	var out map[string]any
	err := a.http.DoJSON(ctx, http.MethodPost, "/admin/users/"+url.PathEscape(id)+"/keys", input, core.AuthMaster, &out)
	return out, err
}

func (a *AdminModule) RevokeKey(ctx context.Context, id, keyID string) (map[string]any, error) {
	var out map[string]any
	err := a.http.DoJSON(
		ctx,
		http.MethodDelete,
		"/admin/users/"+url.PathEscape(id)+"/keys/"+url.PathEscape(keyID),
		nil,
		core.AuthMaster,
		&out,
	)
	return out, err
}

func (a *AdminModule) DeleteUser(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	err := a.http.DoJSON(ctx, http.MethodDelete, "/admin/users/"+url.PathEscape(id), nil, core.AuthMaster, &out)
	return out, err
}
