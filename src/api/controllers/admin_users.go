package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"blob/src/functions"
	"blob/src/repository"
	"blob/src/services"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// AdminUsersController handles /admin/users (GET list, POST create).
func AdminUsersController(w http.ResponseWriter, r *http.Request) {
	if services.Tenants == nil {
		functions.WriteJSONError(w, "Tenant service unavailable", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		items, total, err := services.Tenants.List(r.Context(), q.Get("status"), q.Get("q"), page, limit)
		if err != nil {
			functions.WriteJSONError(w, "Failed to list tenants", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"users": items,
			"total": total,
		})
	case http.MethodPost:
		var body struct {
			Name       string `json:"name"`
			Email      string `json:"email"`
			QuotaBytes int64  `json:"quota_bytes"`
			CreateKeys bool   `json:"create_keys"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
			functions.WriteJSONError(w, "Invalid JSON body", http.StatusBadRequest)
			return
		}
		t, keys, err := services.Tenants.Create(r.Context(), body.Name, body.Email, body.QuotaBytes, body.CreateKeys)
		if err != nil {
			functions.WriteJSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
		resp := map[string]any{"user": t}
		if len(keys) > 0 {
			resp["keys"] = keys
		}
		writeJSON(w, http.StatusCreated, resp)
	default:
		functions.WriteJSONMethodNotAllowed(w)
	}
}

// AdminUserDetailController handles /admin/users/{id}[/quota|/usage|/keys[/{keyId}]].
func AdminUserDetailController(w http.ResponseWriter, r *http.Request) {
	if services.Tenants == nil {
		functions.WriteJSONError(w, "Tenant service unavailable", http.StatusServiceUnavailable)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	// Expected: ["admin", "users", "{id}", ...]
	if len(parts) < 3 {
		functions.WriteJSONError(w, "Invalid path", http.StatusBadRequest)
		return
	}
	id, err := uuid.Parse(parts[2])
	if err != nil {
		functions.WriteJSONError(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	if len(parts) == 3 {
		switch r.Method {
		case http.MethodGet:
			t, keys, err := services.Tenants.GetByID(r.Context(), id)
			if errors.Is(err, repository.ErrTenantNotFound) {
				functions.WriteJSONError(w, "User not found", http.StatusNotFound)
				return
			}
			if err != nil {
				functions.WriteJSONError(w, "Failed to get user", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"user": t, "keys": keys})
		case http.MethodPatch:
			var body struct {
				Name   *string `json:"name"`
				Email  *string `json:"email"`
				Status *string `json:"status"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
				functions.WriteJSONError(w, "Invalid JSON body", http.StatusBadRequest)
				return
			}
			t, err := services.Tenants.Update(r.Context(), id, body.Name, body.Email, body.Status)
			if errors.Is(err, repository.ErrTenantNotFound) {
				functions.WriteJSONError(w, "User not found", http.StatusNotFound)
				return
			}
			if err != nil {
				functions.WriteJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"user": t})
		case http.MethodDelete:
			err := services.Tenants.Delete(r.Context(), id)
			if errors.Is(err, repository.ErrTenantNotFound) {
				functions.WriteJSONError(w, "User not found", http.StatusNotFound)
				return
			}
			if err != nil {
				functions.WriteJSONError(w, "Failed to delete user", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusAccepted, map[string]any{"deleting": true, "status": "deleting"})
		default:
			functions.WriteJSONMethodNotAllowed(w)
		}
		return
	}

	switch parts[3] {
	case "quota":
		if r.Method != http.MethodPatch {
			functions.WriteJSONMethodNotAllowed(w)
			return
		}
		var body struct {
			QuotaBytes int64 `json:"quota_bytes"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
			functions.WriteJSONError(w, "Invalid JSON body", http.StatusBadRequest)
			return
		}
		t, err := services.Tenants.UpdateQuota(r.Context(), id, body.QuotaBytes)
		if errors.Is(err, repository.ErrTenantNotFound) {
			functions.WriteJSONError(w, "User not found", http.StatusNotFound)
			return
		}
		if err != nil {
			functions.WriteJSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"user": t})

	case "usage":
		if r.Method != http.MethodGet {
			functions.WriteJSONMethodNotAllowed(w)
			return
		}
		usage, err := services.Tenants.Usage(r.Context(), id)
		if errors.Is(err, repository.ErrTenantNotFound) {
			functions.WriteJSONError(w, "User not found", http.StatusNotFound)
			return
		}
		if err != nil {
			functions.WriteJSONError(w, "Failed to calculate usage", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, usage)

	case "migrate-legacy":
		if r.Method != http.MethodPost {
			functions.WriteJSONMethodNotAllowed(w)
			return
		}
		var body struct {
			DryRun bool `json:"dry_run"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body)
		res, err := services.Tenants.MigrateLegacy(r.Context(), id, body.DryRun)
		if errors.Is(err, repository.ErrTenantNotFound) {
			functions.WriteJSONError(w, "User not found", http.StatusNotFound)
			return
		}
		if err != nil {
			functions.WriteJSONError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, res)

	case "keys":
		if len(parts) == 4 && r.Method == http.MethodPost {
			var body struct {
				Type   string `json:"type"`
				Label  string `json:"label"`
				Scopes string `json:"scopes"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
				functions.WriteJSONError(w, "Invalid JSON body", http.StatusBadRequest)
				return
			}
			issued, err := services.Tenants.IssueKey(r.Context(), id, body.Type, body.Label, body.Scopes)
			if errors.Is(err, repository.ErrTenantNotFound) {
				functions.WriteJSONError(w, "User not found", http.StatusNotFound)
				return
			}
			if err != nil {
				functions.WriteJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"key": issued})
			return
		}
		if len(parts) == 5 && r.Method == http.MethodDelete {
			keyID, err := uuid.Parse(parts[4])
			if err != nil {
				functions.WriteJSONError(w, "Invalid key ID", http.StatusBadRequest)
				return
			}
			err = services.Tenants.RevokeKey(r.Context(), id, keyID)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				functions.WriteJSONError(w, "Key not found", http.StatusNotFound)
				return
			}
			if err != nil {
				functions.WriteJSONError(w, "Failed to revoke key", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
			return
		}
		functions.WriteJSONMethodNotAllowed(w)

	default:
		functions.WriteJSONError(w, "Not found", http.StatusNotFound)
	}
}
