package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// AuthMode selects which credential header is attached to a request.
type AuthMode int

const (
	AuthBearer AuthMode = iota
	AuthMaster
	AuthNone
)

// HTTPClient handles low-level HTTP communication with the Blob API.
type HTTPClient struct {
	BaseURL        string
	APIKey         string
	MasterToken    string
	Client         *http.Client
	DefaultHeaders map[string]string
}

// NewHTTPClient creates a configured HTTPClient.
func NewHTTPClient(opts Options) *HTTPClient {
	c := opts.HTTPClient
	if c == nil {
		c = http.DefaultClient
	}
	return &HTTPClient{
		BaseURL:        strings.TrimRight(opts.BaseURL, "/"),
		APIKey:         opts.APIKey,
		MasterToken:    opts.MasterToken,
		Client:         c,
		DefaultHeaders: opts.Headers,
	}
}

// DoRaw executes an HTTP request and returns the raw *http.Response.
func (h *HTTPClient) DoRaw(
	ctx context.Context,
	method string,
	path string,
	body io.Reader,
	contentType string,
	auth AuthMode,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, h.BaseURL+path, body)
	if err != nil {
		return nil, err
	}

	for k, v := range h.DefaultHeaders {
		req.Header.Set(k, v)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	switch auth {
	case AuthBearer:
		if h.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+h.APIKey)
		}
	case AuthMaster:
		if h.MasterToken != "" {
			req.Header.Set("Authorization", "Bearer "+h.MasterToken)
		}
	}

	return h.Client.Do(req)
}

// DoJSON sends a JSON request and decodes the JSON response into out.
func (h *HTTPClient) DoJSON(
	ctx context.Context,
	method string,
	path string,
	payload any,
	auth AuthMode,
	out any,
) error {
	var body io.Reader
	contentType := ""
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
		contentType = "application/json"
	}

	res, err := h.DoRaw(ctx, method, path, body, contentType, auth)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	return DecodeResponse(res, out)
}

// DecodeResponse validates status code and decodes JSON into out.
func DecodeResponse(res *http.Response, out any) error {
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		apiErr := &APIError{
			Status:  res.StatusCode,
			Message: fmt.Sprintf("Blob API request failed with status %d", res.StatusCode),
		}
		var errPayload map[string]any
		if json.Unmarshal(raw, &errPayload) == nil {
			apiErr.Details = errPayload
			if msg, ok := errPayload["error"].(string); ok && msg != "" {
				apiErr.Message = msg
			} else if msg, ok := errPayload["message"].(string); ok && msg != "" {
				apiErr.Message = msg
			}
			if code, ok := errPayload["code"].(string); ok {
				apiErr.Code = code
			}
		} else if len(raw) > 0 {
			apiErr.Details = string(raw)
		}
		return apiErr
	}

	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}
