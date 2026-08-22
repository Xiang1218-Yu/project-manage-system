package protected_tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/handler"
	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
	"opensource-hub/pkg/auth"
)

func TestPublicPageStatsStayWithinRequestedUser(t *testing.T) {
	store, err := repository.NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	authService := service.NewAuthService(store, tokens)
	projects := service.NewProjectService(store)
	stats := service.NewStatsService(store)

	alice, _, err := authService.Register("alice", "alice@example.com", "hunter2")
	if err != nil {
		t.Fatalf("register alice: %v", err)
	}
	bob, _, err := authService.Register("bob", "bob@example.com", "hunter2")
	if err != nil {
		t.Fatalf("register bob: %v", err)
	}
	if _, err := projects.Create(alice.ID, domain.Repository{
		Name: "alice-project", URL: "https://github.com/alice/project",
		Stars: 2, Forks: 3,
	}); err != nil {
		t.Fatalf("create alice project: %v", err)
	}
	if _, err := projects.Create(bob.ID, domain.Repository{
		Name: "bob-project", URL: "https://github.com/bob/project",
		Stars: 100, Forks: 200,
	}); err != nil {
		t.Fatalf("create bob project: %v", err)
	}

	page := service.NewPageService(authService, projects, stats, nil, nil)
	h := handler.New(authService, projects, stats, nil)
	h.SetPageService(page)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/page/alice", nil)
	rec := httptest.NewRecorder()
	h.API(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public page status: %d body=%s", rec.Code, rec.Body.String())
	}

	var payload struct {
		Projects []json.RawMessage `json:"projects"`
		Stats    struct {
			ProjectCount   int `json:"project_count"`
			TotalStars     int `json:"total_stars"`
			TotalForks     int `json:"total_forks"`
			InfluenceScore int `json:"influence_score"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode public page: %v", err)
	}
	// publicPage -> PageJSON -> Data -> StatsService.Build must preserve user scope.
	if len(payload.Projects) != 1 ||
		payload.Stats.ProjectCount != 1 ||
		payload.Stats.TotalStars != 2 ||
		payload.Stats.TotalForks != 3 ||
		payload.Stats.InfluenceScore != 22 {
		t.Fatalf("public page stats leaked: projects=%d stats=%+v", len(payload.Projects), payload.Stats)
	}
}
