package protected_tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/handler"
	"opensource-hub/internal/middleware"
	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
	"opensource-hub/pkg/auth"
)

func TestProfilePatchPreservesAccountIdentity(t *testing.T) {
	store, err := repository.NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	authService := service.NewAuthService(store, tokens)
	projects := service.NewProjectService(store)
	stats := service.NewStatsService(store)
	user, access, err := authService.Register("profile-user", "profile@example.com", "hunter2")
	if err != nil {
		t.Fatal(err)
	}

	h := handler.New(authService, projects, stats, nil)
	body, err := json.Marshal(domain.User{Bio: "updated bio", AvatarURL: "https://example.com/avatar.png"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/profile", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+access)
	rec := httptest.NewRecorder()
	middleware.RequireAuth(tokens, http.HandlerFunc(h.API)).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("profile update status = %d body=%s", rec.Code, rec.Body.String())
	}

	var updated domain.User
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Username != user.Username || updated.Email != user.Email {
		t.Fatalf("account identity was cleared: username=%q email=%q", updated.Username, updated.Email)
	}
}
