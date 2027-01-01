package modules

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/sebastianjnuwu/blob/packages/sdk-golang/src/core"
)

// MultipartModule handles /blob/initiate, chunk, status, and complete.
type MultipartModule struct {
	http *core.HTTPClient
}

func NewMultipartModule(h *core.HTTPClient) *MultipartModule {
	return &MultipartModule{http: h}
}

func (m *MultipartModule) InitiateMultipart(ctx context.Context, input core.InitiateMultipartInput) (map[string]any, error) {
	var out map[string]any
	err := m.http.DoJSON(ctx, http.MethodPost, "/blob/initiate", input, core.AuthBearer, &out)
	return out, err
}

func (m *MultipartModule) UploadChunk(ctx context.Context, id string, index int, chunk io.Reader) (map[string]any, error) {
	path := fmt.Sprintf("/blob/%s/chunk?index=%d", url.PathEscape(id), index)
	res, err := m.http.DoRaw(ctx, http.MethodPut, path, chunk, "application/octet-stream", core.AuthBearer)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	var out map[string]any
	if err := core.DecodeResponse(res, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *MultipartModule) MultipartStatus(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	err := m.http.DoJSON(ctx, http.MethodGet, "/blob/"+url.PathEscape(id)+"/status", nil, core.AuthBearer, &out)
	return out, err
}

func (m *MultipartModule) CompleteMultipart(ctx context.Context, id string, payload map[string]any) (*core.BlobObject, error) {
	var out core.BlobObject
	err := m.http.DoJSON(ctx, http.MethodPost, "/blob/"+url.PathEscape(id)+"/complete", payload, core.AuthBearer, &out)
	return &out, err
}
