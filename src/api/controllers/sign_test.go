package controllers

import (
	"io"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDecodeSignRequest(t *testing.T) {
	validGrantID := "bb715d1b-a806-4e22-bd1f-6dd256f227ba"
	maxDurationHours := int64((1<<63 - 1) / int64(time.Hour))
	tests := []struct {
		name      string
		body      string
		bodyNil   bool
		wantErr   bool
		wantHours int64
		wantMax   int64
		wantGrant string
	}{
		{
			name:    "should_require_expiry_when_body_is_missing",
			bodyNil: true,
			wantErr: true,
		},
		{
			name:    "should_require_expiry_when_body_is_empty_json_object",
			body:    `{}`,
			wantErr: true,
		},
		{
			name:      "should_accept_custom_expiry",
			body:      `{"expires_hours":48}`,
			wantHours: 48,
		},
		{
			name:      "should_accept_capped_download_grant",
			body:      `{"expires_hours":48,"max_downloads":3,"grant_id":"` + validGrantID + `"}`,
			wantHours: 48,
			wantMax:   3,
			wantGrant: validGrantID,
		},
		{
			name:    "should_reject_zero_expiry",
			body:    `{"expires_hours":0}`,
			wantErr: true,
		},
		{
			name:    "should_reject_expiry_overflow",
			body:    `{"expires_hours":` + strconv.FormatInt(maxDurationHours+1, 10) + `}`,
			wantErr: true,
		},
		{
			name:    "should_require_expiry_when_download_cap_is_set",
			body:    `{"max_downloads":3,"grant_id":"` + validGrantID + `"}`,
			wantErr: true,
		},
		{
			name:    "should_reject_zero_download_cap",
			body:    `{"expires_hours":48,"max_downloads":0,"grant_id":"` + validGrantID + `"}`,
			wantErr: true,
		},
		{
			name:    "should_require_grant_id_for_download_cap",
			body:    `{"expires_hours":48,"max_downloads":3}`,
			wantErr: true,
		},
		{
			name:    "should_reject_malformed_grant_id",
			body:    `{"expires_hours":48,"max_downloads":3,"grant_id":"not-a-uuid"}`,
			wantErr: true,
		},
		{
			name:    "should_reject_unknown_fields",
			body:    `{"expires_hours":48,"max_downloads":3,"grant_id":"` + validGrantID + `","unexpected":true}`,
			wantErr: true,
		},
		{
			name:    "should_reject_trailing_json",
			body:    `{"expires_hours":48} {}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body io.Reader = strings.NewReader(tt.body)
			if tt.bodyNil {
				body = nil
			}
			req := httptest.NewRequest("POST", "/blob/id/sign", body)
			got, err := decodeSignRequest(httptest.NewRecorder(), req)
			if (err != nil) != tt.wantErr {
				t.Fatalf("decodeSignRequest() error = %v, wantErr %t", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got.ExpiresHours == nil && tt.wantHours != 0 {
				t.Fatal("ExpiresHours is nil")
			}
			if got.ExpiresHours != nil && *got.ExpiresHours != tt.wantHours {
				t.Fatalf("ExpiresHours = %d, want %d", *got.ExpiresHours, tt.wantHours)
			}
			if got.MaxDownloads == nil && tt.wantMax != 0 {
				t.Fatal("MaxDownloads is nil")
			}
			if got.MaxDownloads != nil && *got.MaxDownloads != tt.wantMax {
				t.Fatalf("MaxDownloads = %d, want %d", *got.MaxDownloads, tt.wantMax)
			}
			if got.GrantID != tt.wantGrant {
				t.Fatalf("GrantID = %q, want %q", got.GrantID, tt.wantGrant)
			}
		})
	}
}
