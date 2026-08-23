package service

import (
	"bytes"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/pkg/auth"
)

func setupPageService(t *testing.T) (*PageService, *repository.Store, string) {
	t.Helper()
	store, err := repository.NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenManager("test", 1000000)
	authSvc := NewAuthService(store, tokens)
	projectSvc := NewProjectService(store)
	statsSvc := NewStatsService(store)
	publicTmpl, _, err := ParseTemplates(map[string]string{
		"public": `<title>{{.Theme.PageTitle}}</title><script id="page-data" type="application/json">{{.JSON}}</script>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	pageSvc := NewPageService(authSvc, projectSvc, statsSvc, publicTmpl, nil)
	// Seed a user + project.
	u, _, err := authSvc.Register("alice", "alice@test.com", "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	_, err = projectSvc.Create(u.ID, domain.Repository{
		Name: "widget", Description: "a widget", URL: "https://github.com/alice/widget",
		Language: "Go", Stars: 42, Forks: 7, Status: "稳定", Tags: []string{"工具"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return pageSvc, store, "alice"
}

func TestPageData(t *testing.T) {
	pageSvc, _, username := setupPageService(t)
	data, err := pageSvc.Data(username)
	if err != nil {
		t.Fatal(err)
	}
	if data.User.Username != "alice" {
		t.Fatalf("username = %q", data.User.Username)
	}
	if len(data.Projects) != 1 || data.Projects[0].Name != "widget" {
		t.Fatalf("projects = %+v", data.Projects)
	}
	if data.Stats.TotalStars != 42 {
		t.Fatalf("total stars = %d", data.Stats.TotalStars)
	}
	if data.Projects[0].DetailURL == "" || !strings.Contains(data.Projects[0].DetailURL, "/p/") {
		t.Fatalf("detail url missing: %q", data.Projects[0].DetailURL)
	}
}

func TestBadgeSVG(t *testing.T) {
	pageSvc, _, username := setupPageService(t)
	rec := httptest.NewRecorder()
	pageSvc.Badge(rec, username)
	body := rec.Body.String()
	if rec.Result().Header.Get("Content-Type") != "image/svg+xml; charset=utf-8" {
		t.Fatalf("content type = %q", rec.Result().Header.Get("Content-Type"))
	}
	if !strings.Contains(body, "<svg") {
		t.Fatal("badge is not svg")
	}
	if !strings.Contains(body, "42") {
		t.Fatal("badge should contain star count 42")
	}
}

func TestRenderHTMLContainsIsland(t *testing.T) {
	pageSvc, _, username := setupPageService(t)
	rec := httptest.NewRecorder()
	pageSvc.RenderHTML(rec, username)
	body := rec.Body.String()
	if !bytes.Contains(rec.Body.Bytes(), []byte(`id="page-data"`)) {
		t.Fatal("rendered page missing JSON island")
	}
	if !strings.Contains(body, "<title>") {
		t.Fatal("rendered page missing title")
	}
	// Island must not contain raw </script that would close it early.
	islandStart := strings.Index(body, `type="application/json">`)
	if islandStart < 0 {
		t.Fatal("island not found")
	}
	tail := body[islandStart:]
	closeIdx := strings.Index(tail, "</script>")
	if closeIdx < 0 {
		t.Fatal("island never closes")
	}
	islandContent := tail[len(`type="application/json">`):closeIdx]
	if strings.Contains(islandContent, "</script") {
		t.Fatal("island contains raw </script — escaping failed")
	}
}
