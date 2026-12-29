package controllers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"blob/src/api/middleware"
	"blob/src/config"
)

func TestIsSafeFolderPrefix(t *testing.T) {
	valid := []string{"images", "stores/shop-1/banners", "a_b/c-d/2026"}
	for _, p := range valid {
		if !isSafeFolderPrefix(p) {
			t.Errorf("expected %q to be valid folder prefix", p)
		}
	}
	invalid := []string{"", "/", "../secret", "a/../b", `a\b`, "a b"}
	for _, p := range invalid {
		if isSafeFolderPrefix(p) {
			t.Errorf("expected %q to be rejected as folder prefix", p)
		}
	}
}

func TestMasterTokenMiddlewareIsolation(t *testing.T) {
	orig := config.Env
	defer func() { config.Env = orig }()
	config.Env = &config.Config{MasterToken: "blob_master_testtoken"}

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// 1. RequireMasterToken accepts valid master token
	req := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	req.Header.Set("Authorization", "Bearer blob_master_testtoken")
	rr := httptest.NewRecorder()
	middleware.RequireMasterToken(okHandler).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("RequireMasterToken valid = %d, want 200", rr.Code)
	}

	// 2. RequireMasterToken rejects invalid token
	req2 := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	req2.Header.Set("Authorization", "Bearer wrong")
	rr2 := httptest.NewRecorder()
	middleware.RequireMasterToken(okHandler).ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusUnauthorized {
		t.Fatalf("RequireMasterToken invalid = %d, want 401", rr2.Code)
	}

	// 3. AuthMiddleware explicitly rejects Master Token on data routes with 403
	req3 := httptest.NewRequest(http.MethodPut, "/blob", nil)
	req3.Header.Set("Authorization", "Bearer blob_master_testtoken")
	rr3 := httptest.NewRecorder()
	middleware.AuthMiddleware(okHandler).ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusForbidden {
		t.Fatalf("AuthMiddleware with master token = %d, want 403", rr3.Code)
	}
}
