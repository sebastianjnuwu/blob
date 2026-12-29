package controllers

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"blob/src/auth"
	"blob/src/functions"
	"blob/src/lib/logger"
	"blob/src/repository"
	"blob/src/services"
)

const maxMetadataFilters = 10

var metaKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,64}$`)

// ListBlobsController handles GET /blob
func ListBlobsController(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	var metaFilters map[string]string
	for param, values := range q {
		if !strings.HasPrefix(param, "meta.") {
			continue
		}
		key := strings.TrimPrefix(param, "meta.")
		if !metaKeyPattern.MatchString(key) {
			functions.WriteJSONError(w, "Invalid metadata filter key", http.StatusBadRequest)
			return
		}
		if len(values) == 0 || values[0] == "" {
			continue
		}
		if metaFilters == nil {
			metaFilters = make(map[string]string)
		}
		if len(metaFilters) >= maxMetadataFilters {
			functions.WriteJSONError(w, "Too many metadata filters", http.StatusBadRequest)
			return
		}
		metaFilters[key] = values[0]
	}

	tenantID := auth.TenantIDFromRequest(r)
	rawBucket := q.Get("bucket")
	var scopedBucket, tenantPrefix string
	if tenantID != nil {
		tenantPrefix = auth.TenantPrefix(*tenantID)
	}
	if rawBucket != "" {
		scopedBucket = auth.ScopeBucket(tenantID, rawBucket)
	}

	result, err := services.Blobs.List(r.Context(), repository.ListFilter{
		Bucket:       scopedBucket,
		TenantID:     tenantID,
		TenantPrefix: tenantPrefix,
		LegacyOnly:   tenantID == nil,
		Search:       q.Get("search"),
		Metadata:     metaFilters,
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		functions.WriteJSONError(w, "Failed to list blobs", http.StatusInternalServerError)
		return
	}
	if tenantID != nil {
		for i := range result.Blobs {
			result.Blobs[i].Bucket = auth.StripTenantPrefix(tenantID, result.Blobs[i].Bucket)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		logger.Error("failed to encode list json: %v", err)
	}
}
