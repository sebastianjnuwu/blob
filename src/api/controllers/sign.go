package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"blob/src/auth"
	"blob/src/config"
	"blob/src/functions"
	"blob/src/lib/logger"
	"blob/src/repository"
	"blob/src/services"

	"github.com/google/uuid"
)

const (
	maxSignRequestBody = 4 << 10
	maxSignExpiryHours = int64((1<<63 - 1) / int64(time.Hour))
)

type signRequest struct {
	ExpiresHours *int64 `json:"expires_hours"`
	MaxDownloads *int64 `json:"max_downloads"`
	GrantID      string `json:"grant_id,omitempty"`
}

func decodeSignRequest(w http.ResponseWriter, r *http.Request) (signRequest, error) {
	var req signRequest
	if r.Body == nil {
		return signRequest{}, errors.New("expires_hours is required")
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSignRequestBody))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&req)
	if err != nil && !errors.Is(err, io.EOF) {
		return signRequest{}, err
	}

	if err == nil {
		var trailing interface{}
		if err := decoder.Decode(&trailing); err != io.EOF {
			if err == nil {
				return signRequest{}, errors.New("request must contain one JSON value")
			}
			return signRequest{}, err
		}
	}

	if req.ExpiresHours == nil {
		return signRequest{}, errors.New("expires_hours is required")
	}

	if *req.ExpiresHours <= 0 || *req.ExpiresHours > maxSignExpiryHours {
		return signRequest{}, errors.New("expires_hours is out of range")
	}
	if req.MaxDownloads != nil {
		if *req.MaxDownloads <= 0 || req.ExpiresHours == nil || req.GrantID == "" {
			return signRequest{}, errors.New("max_downloads requires expires_hours and grant_id")
		}
		if _, err := uuid.Parse(req.GrantID); err != nil {
			return signRequest{}, errors.New("grant_id must be a UUID")
		}
	}
	if req.GrantID != "" && req.MaxDownloads == nil {
		return signRequest{}, errors.New("grant_id requires max_downloads")
	}
	return req, nil
}

// requestBase builds the public base URL of the server. BLOB_PUBLIC_URL takes
// precedence; forwarded headers are honored only when the proxy is trusted.
func requestBase(r *http.Request) string {
	if config.Env != nil && config.Env.PublicURL != "" {
		return strings.TrimRight(config.Env.PublicURL, "/")
	}

	proto := "http"
	host := r.Host
	if config.Env != nil && config.Env.TrustProxy {
		if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
			proto = strings.TrimSpace(strings.Split(p, ",")[0])
		}
		if h := r.Header.Get("X-Forwarded-Host"); h != "" {
			host = strings.TrimSpace(strings.Split(h, ",")[0])
		}
	}
	if proto == "" {
		proto = "http"
	}
	return proto + "://" + host
}

// SignBlobController handles POST /blob/{id}/sign (private).
// It returns expiring download/view URLs or a download-limited grant.
func SignBlobController(w http.ResponseWriter, r *http.Request) {
	id, ok := parseBlobID(r)
	if !ok {
		functions.WriteJSONError(w, "Invalid blob id", http.StatusBadRequest)
		return
	}

	options, err := decodeSignRequest(w, r)
	if err != nil {
		functions.WriteJSONError(w, "Invalid sign request", http.StatusBadRequest)
		return
	}

	blob, err := services.Blobs.Get(r.Context(), id)
	if err != nil {
		functions.WriteJSONError(w, "Blob not found", http.StatusNotFound)
		return
	}

	now := time.Now().UTC().Truncate(time.Second)
	expires := now.Add(time.Duration(*options.ExpiresHours) * time.Hour)
	var grantID *uuid.UUID
	if options.MaxDownloads != nil {
		if blob.Public != nil && *blob.Public {
			functions.WriteJSONError(w, "Download-limited URLs require a private blob", http.StatusBadRequest)
			return
		}

		idempotencyID, _ := uuid.Parse(options.GrantID)
		grant, err := services.Blobs.CreateOrGetSignedURLGrant(
			r.Context(),
			idempotencyID,
			id,
			*options.ExpiresHours,
			*options.MaxDownloads,
		)
		if errors.Is(err, repository.ErrSignedURLGrantConflict) {
			functions.WriteJSONError(w, "Grant ID already exists with different settings", http.StatusConflict)
			return
		}
		if errors.Is(err, repository.ErrSignedURLGrantBlobPublic) {
			functions.WriteJSONError(w, "Download-limited URLs require a private blob", http.StatusBadRequest)
			return
		}
		if err != nil {
			logger.Error("failed to create signed URL grant: %v", err)
			functions.WriteJSONError(w, "Failed to create signed URL grant", http.StatusInternalServerError)
			return
		}
		expires = grant.ExpiresAt
		grantID = &grant.ID
	}
	if !expires.After(now) {
		functions.WriteJSONError(w, "Signed URL expiry is no longer valid", http.StatusGone)
		return
	}

	base := requestBase(r)
	expiresUnix := expires.Unix()

	downloadSig := auth.Sign(auth.Secret(), id.String(), auth.ActionDownload, expires)
	downloadQuery := url.Values{}
	downloadQuery.Set("expires", strconv.FormatInt(expiresUnix, 10))
	if grantID != nil {
		downloadSig = auth.SignGrant(auth.Secret(), id.String(), auth.ActionDownload, expires, grantID.String())
		downloadQuery.Set("grant_id", grantID.String())
	}
	downloadQuery.Set("signature", downloadSig)

	response := map[string]interface{}{
		"id":         id.String(),
		"expires_at": expires.Format(time.RFC3339),
		"ttl":        expiresUnix - now.Unix(),
		"download":   base + "/blob/" + id.String() + "/download?" + downloadQuery.Encode(),
	}
	if grantID != nil {
		response["ttl"] = int64(time.Until(expires).Seconds())
		response["grant_id"] = grantID.String()
		response["max_downloads"] = *options.MaxDownloads
	} else {
		viewSig := auth.Sign(auth.Secret(), id.String(), auth.ActionView, expires)
		viewQuery := url.Values{}
		viewQuery.Set("expires", strconv.FormatInt(expiresUnix, 10))
		viewQuery.Set("signature", viewSig)
		response["view"] = base + "/blob/" + id.String() + "/view?" + viewQuery.Encode()
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		logger.Error("failed to encode sign json: %v", err)
	}
}
