package controllers

import (
	"encoding/json"
	"net/http"
	"strings"

	"blob/src/auth"
	"blob/src/functions"
	"blob/src/services"
)

func isSafeFolderPrefix(raw string) bool {
	p := strings.Trim(strings.TrimSpace(raw), "/")
	if p == "" || strings.Contains(p, "..") || strings.Contains(p, "\\") {
		return false
	}
	return validBucketRegex.MatchString(p)
}

// RenameFolderController handles POST /blob/folders/rename.
func RenameFolderController(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var body struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		functions.WriteJSONError(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}
	if !isSafeFolderPrefix(body.From) || !isSafeFolderPrefix(body.To) {
		functions.WriteJSONError(w, "Invalid folder prefix", http.StatusBadRequest)
		return
	}
	tenantID := auth.TenantIDFromRequest(r)
	scopedFrom := auth.ScopeBucket(tenantID, body.From)
	scopedTo := auth.ScopeBucket(tenantID, body.To)

	moved, err := services.Blobs.RenameFolder(r.Context(), scopedFrom, scopedTo)
	if err != nil {
		functions.WriteJSONError(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"moved": moved,
		"from":  strings.Trim(body.From, "/"),
		"to":    strings.Trim(body.To, "/"),
	})
}

// DeleteFolderController handles DELETE /blob/folders?prefix=...
func DeleteFolderController(w http.ResponseWriter, r *http.Request) {
	prefix := r.URL.Query().Get("prefix")
	if !isSafeFolderPrefix(prefix) {
		functions.WriteJSONError(w, "Invalid folder prefix", http.StatusBadRequest)
		return
	}
	tenantID := auth.TenantIDFromRequest(r)
	scopedPrefix := auth.ScopeBucket(tenantID, prefix)

	deleted, freedBytes, err := services.Blobs.DeleteFolder(r.Context(), scopedPrefix)
	if err != nil {
		functions.WriteJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if tenantID != nil && freedBytes > 0 {
		services.Tenants.ReleaseQuota(r.Context(), tenantID, freedBytes)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":     deleted,
		"freed_bytes": freedBytes,
		"prefix":      strings.Trim(prefix, "/"),
	})
}
