package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"

	"github.com/sebastianjnuwu/blob/packages/sdk-golang/src/core"
)

// ObjectsModule handles /blob and /blob/{id}/* routes.
type ObjectsModule struct {
	http *core.HTTPClient
}

func NewObjectsModule(h *core.HTTPClient) *ObjectsModule {
	return &ObjectsModule{http: h}
}

func (m *ObjectsModule) GetURL(id string) string {
	return fmt.Sprintf("%s/blob/%s", m.http.BaseURL, url.PathEscape(id))
}

func (m *ObjectsModule) GetDownloadURL(id string, params *core.DownloadURLParams) string {
	base := fmt.Sprintf("%s/blob/%s/download", m.http.BaseURL, url.PathEscape(id))
	if params == nil {
		return base
	}
	q := url.Values{}
	if params.GrantID != "" {
		q.Set("grant_id", params.GrantID)
	}
	if params.Expires != 0 {
		q.Set("expires", strconv.FormatInt(params.Expires, 10))
	}
	if params.Signature != "" {
		q.Set("signature", params.Signature)
	}
	if encoded := q.Encode(); encoded != "" {
		return base + "?" + encoded
	}
	return base
}

func (m *ObjectsModule) GetViewURL(id string) string {
	return fmt.Sprintf("%s/blob/%s/view", m.http.BaseURL, url.PathEscape(id))
}

func (m *ObjectsModule) List(ctx context.Context, opts *core.ListBlobsOptions) (*core.ListBlobsResponse, error) {
	q := url.Values{}
	if opts != nil {
		if opts.Prefix != "" {
			q.Set("prefix", opts.Prefix)
		}
		if opts.Bucket != "" {
			q.Set("bucket", opts.Bucket)
		}
		if opts.Page > 0 {
			q.Set("page", strconv.Itoa(opts.Page))
		}
		if opts.Limit > 0 {
			q.Set("limit", strconv.Itoa(opts.Limit))
		}
		if opts.PageSize > 0 {
			q.Set("page_size", strconv.Itoa(opts.PageSize))
		}
		for k, v := range opts.Meta {
			if k != "" && v != "" {
				q.Set("meta."+k, v)
			}
		}
	}
	path := "/blob"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out core.ListBlobsResponse
	err := m.http.DoJSON(ctx, http.MethodGet, path, nil, core.AuthBearer, &out)
	return &out, err
}

func (m *ObjectsModule) Upload(ctx context.Context, data io.Reader, opts core.UploadOptions) (*core.BlobObject, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	fileName := opts.FileName
	if fileName == "" {
		fileName = "upload.bin"
	}
	part, err := mw.CreateFormFile("file", fileName)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(part, data); err != nil {
		return nil, err
	}
	if opts.Bucket != "" {
		_ = mw.WriteField("bucket", opts.Bucket)
	}
	if opts.FileName != "" {
		_ = mw.WriteField("filename", opts.FileName)
	}
	if opts.Key != "" {
		_ = mw.WriteField("key", opts.Key)
	}
	if opts.Public != nil {
		_ = mw.WriteField("public", strconv.FormatBool(*opts.Public))
	}
	if opts.Metadata != nil {
		b, err := json.Marshal(opts.Metadata)
		if err != nil {
			return nil, err
		}
		_ = mw.WriteField("metadata", string(b))
	}
	if opts.ExpiresAt != "" {
		_ = mw.WriteField("expires_at", opts.ExpiresAt)
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	res, err := m.http.DoRaw(ctx, http.MethodPut, "/blob", &buf, mw.FormDataContentType(), core.AuthBearer)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	var out core.BlobObject
	if err := core.DecodeResponse(res, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (m *ObjectsModule) Get(ctx context.Context, id string) (*core.BlobObject, error) {
	var out core.BlobObject
	err := m.http.DoJSON(ctx, http.MethodGet, "/blob/"+url.PathEscape(id), nil, core.AuthBearer, &out)
	return &out, err
}

func (m *ObjectsModule) Download(ctx context.Context, id string) (*http.Response, error) {
	res, err := m.http.DoRaw(ctx, http.MethodGet, "/blob/"+url.PathEscape(id)+"/download", nil, "", core.AuthBearer)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		defer res.Body.Close()
		return nil, core.DecodeResponse(res, nil)
	}
	return res, nil
}

func (m *ObjectsModule) Update(ctx context.Context, id string, fields map[string]any) (*core.BlobObject, error) {
	var out core.BlobObject
	err := m.http.DoJSON(ctx, http.MethodPost, "/blob/"+url.PathEscape(id), fields, core.AuthBearer, &out)
	return &out, err
}

func (m *ObjectsModule) Sign(ctx context.Context, id string, opts core.SignOptions) (map[string]any, error) {
	var out map[string]any
	err := m.http.DoJSON(ctx, http.MethodPost, "/blob/"+url.PathEscape(id)+"/sign", opts, core.AuthBearer, &out)
	return out, err
}

func (m *ObjectsModule) Delete(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	err := m.http.DoJSON(ctx, http.MethodDelete, "/blob/"+url.PathEscape(id), nil, core.AuthBearer, &out)
	return out, err
}
