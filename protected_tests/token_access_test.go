package protected_tests

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"opensource-hub/internal/middleware"
	"opensource-hub/pkg/auth"
)

func TestResetTokenCannotReachProtectedProfile(t *testing.T) {
	// RequireAuth must use ParseAccess, not the unrestricted Parse path.
	// Business entry: GET /api/v1/profile.
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	reset, err := tokens.IssueWithPurpose("user-1", "reset", time.Hour)
	if err != nil {
		t.Fatalf("issue reset token: %v", err)
	}
	if _, err := tokens.ParseAccess(reset); err == nil {
		t.Fatal("reset token accepted by ParseAccess")
	}

	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/profile", nil)
	req.Header.Set("Authorization", "Bearer "+reset)
	rec := httptest.NewRecorder()

	middleware.RequireAuth(tokens, next).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reset token reached protected profile: status=%d", rec.Code)
	}
	if called {
		t.Fatal("protected profile handler was called with a reset token")
	}
}
