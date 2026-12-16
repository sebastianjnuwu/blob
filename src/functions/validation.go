package functions

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// StringInSlice checks if a string is in a slice
func StringInSlice(val string, list []string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

// WriteJSONError writes a JSON error response with the given message and status code.
func WriteJSONError(w http.ResponseWriter, message string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// WriteJSONMethodNotAllowed writes a JSON response for method not allowed.
func WriteJSONMethodNotAllowed(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusMethodNotAllowed)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "Method Not Allowed"})
}

// SplitAndTrim splits a string by sep and trims spaces from each element.
func SplitAndTrim(s, sep string) []string {
	parts := strings.Split(s, sep)
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// IsAllowedMimeType checks if the MIME type is allowed.
func IsAllowedMimeType(mime string, allowed []string) bool {
	for _, m := range allowed {
		if m == "*" {
			return true
		}
		if m == mime {
			return true
		}
	}
	return false
}

// GetTotalStorageSize returns the total size of files in the storage path.
func GetTotalStorageSize(path string) (int64, error) {
	var total int64
	err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// SplitComma splits a comma-separated string into a slice of trimmed strings.
func SplitComma(s string) []string {
	if s == "" {
		return nil
	}
	return SplitAndTrim(s, ",")
}
