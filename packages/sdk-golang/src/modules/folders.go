package modules

import (
	"context"
	"net/http"
	"net/url"

	"github.com/sebastianjnuwu/blob/packages/sdk-golang/src/core"
)

// FoldersModule handles /blob/folders/* routes.
type FoldersModule struct {
	http *core.HTTPClient
}

func NewFoldersModule(h *core.HTTPClient) *FoldersModule {
	return &FoldersModule{http: h}
}

func (m *FoldersModule) RenameFolder(ctx context.Context, from, to string) (map[string]any, error) {
	var out map[string]any
	err := m.http.DoJSON(
		ctx,
		http.MethodPost,
		"/blob/folders/rename",
		map[string]string{"from": from, "to": to},
		core.AuthBearer,
		&out,
	)
	return out, err
}

func (m *FoldersModule) DeleteFolder(ctx context.Context, prefix string) (map[string]any, error) {
	q := url.Values{}
	q.Set("prefix", prefix)
	var out map[string]any
	err := m.http.DoJSON(ctx, http.MethodDelete, "/blob/folders?"+q.Encode(), nil, core.AuthBearer, &out)
	return out, err
}
