package protected_tests

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
	"opensource-hub/pkg/auth"
)

func TestProjectDetailWithoutScreenshotsDoesNotPanic(t *testing.T) {
	store, err := repository.NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	authService := service.NewAuthService(store, tokens)
	projects := service.NewProjectService(store)
	stats := service.NewStatsService(store)
	_, detailTmpl, err := service.ParseTemplates(map[string]string{
		"public":  "{{.User.Username}}",
		"project": "{{.User.Username}} {{range .Projects}}{{.Name}}{{end}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	page := service.NewPageService(authService, projects, stats, nil, detailTmpl)
	user, _, err := authService.Register("detail-user", "detail@example.com", "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	project, err := projects.Create(user.ID, domain.Repository{
		Name: "empty-screenshots", URL: "https://github.com/detail/project",
	})
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	page.ProjectDetail(response, user.Username, project.ID)
	if response.Code != 200 {
		t.Fatalf("detail status = %d, body=%s", response.Code, response.Body.String())
	}
}
