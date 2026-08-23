package protected_tests

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
	"opensource-hub/pkg/auth"
)

func TestPublicPageAndBadgeUseShortCacheWindow(t *testing.T) {
	store, err := repository.NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	authService := service.NewAuthService(store, tokens)
	projects := service.NewProjectService(store)
	stats := service.NewStatsService(store)
	publicTmpl, _, err := service.ParseTemplates(map[string]string{
		"public": "{{.User.Username}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	page := service.NewPageService(authService, projects, stats, publicTmpl, nil)
	user, _, err := authService.Register("cache-user", "cache@example.com", "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := projects.Create(user.ID, domain.Repository{
		Name: "cache-project", URL: "https://github.com/cache/project",
	}); err != nil {
		t.Fatal(err)
	}

	pageResponse := httptest.NewRecorder()
	page.RenderHTML(pageResponse, user.Username)
	if got := pageResponse.Header().Get("Cache-Control"); got != "public, max-age=60" {
		t.Errorf("public page cache too long: %q", got)
	}

	badgeResponse := httptest.NewRecorder()
	page.Badge(badgeResponse, user.Username)
	if got := badgeResponse.Header().Get("Cache-Control"); got != "public, max-age=3600" {
		t.Errorf("badge cache too long: %q", got)
	}
	if !strings.Contains(pageResponse.Body.String(), user.Username) {
		t.Fatal("public page did not render")
	}
}
