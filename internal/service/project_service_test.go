package service

import (
	"path/filepath"
	"testing"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
)

func newTestStore(t *testing.T) *repository.Store {
	t.Helper()
	store, err := repository.NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestCreateNormalizesScreenshotsAndVersions(t *testing.T) {
	s := NewProjectService(newTestStore(t))
	created, err := s.Create("user-1", domain.Repository{
		Name: "demo", URL: "https://github.com/a/b",
		Screenshots: []domain.Screenshot{{URL: "https://x/y.png", Caption: "  首页  "}},
		Versions:    []domain.Version{{Version: "  v1.0.0  ", ChangeLog: "首发"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Screenshots) != 1 || created.Screenshots[0].ID == "" || created.Screenshots[0].Caption != "首页" {
		t.Fatalf("screenshot not normalized: %+v", created.Screenshots)
	}
	if len(created.Versions) != 1 || created.Versions[0].ID == "" || created.Versions[0].Version != "v1.0.0" {
		t.Fatalf("version not normalized: %+v", created.Versions)
	}
	if created.CoverURL != "" {
		t.Fatalf("expected empty cover, got %q", created.CoverURL)
	}
}

func TestPinTogglesAndMoveSwaps(t *testing.T) {
	s := NewProjectService(newTestStore(t))
	a, _ := s.Create("user-1", domain.Repository{Name: "A", URL: "https://github.com/a/a"})
	b, _ := s.Create("user-1", domain.Repository{Name: "B", URL: "https://github.com/a/b"})
	// order: A(0), B(1) -> pinned/stars all 0
	if got := names(s.List("user-1", ProjectFilter{})); got != "A B" {
		t.Fatalf("initial order = %v", got)
	}
	// Pin B -> B first.
	b2, err := s.Pin("user-1", b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !b2.IsPinned {
		t.Fatal("B should be pinned")
	}
	if got := names(s.List("user-1", ProjectFilter{})); got != "B A" {
		t.Fatalf("after pin order = %v", got)
	}
	// Move A up (currently last) -> moves toward front: A swaps with B? A is not pinned, B is pinned.
	// Pinned sorts first, so A (unpinned) cannot pass B. Move should be a no-op at boundary.
	moved, err := s.Move("user-1", a.ID, "up")
	if err != nil {
		t.Fatal(err)
	}
	if moved.ID != a.ID {
		t.Fatalf("move returned wrong project: %s", moved.ID)
	}
	if got := names(s.List("user-1", ProjectFilter{})); got != "B A" {
		t.Fatalf("boundary move should not reorder: %v", got)
	}
	// Move A down -> already last, no-op.
	_, _ = s.Move("user-1", a.ID, "down")
	// Unpin B then move A up -> order becomes A B.
	_, _ = s.Pin("user-1", b.ID)
	_, _ = s.Move("user-1", a.ID, "up")
	if got := names(s.List("user-1", ProjectFilter{})); got != "A B" {
		t.Fatalf("after unpin+move order = %v", got)
	}
}

func TestTagsDedup(t *testing.T) {
	s := NewProjectService(newTestStore(t))
	_, _ = s.Create("user-1", domain.Repository{Name: "A", URL: "https://github.com/a/a", Tags: []string{"工具", "工具", "后端"}})
	_, _ = s.Create("user-1", domain.Repository{Name: "B", URL: "https://github.com/a/b", Tags: []string{"工具"}})
	got := s.Tags("user-1")
	want := []string{"后端", "工具"}
	if len(got) != len(want) {
		t.Fatalf("tags = %v", got)
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("tags[%d] = %q want %q", i, got[i], w)
		}
	}
}

func names(projects []domain.Repository) string {
	out := ""
	for i, p := range projects {
		if i > 0 {
			out += " "
		}
		out += p.Name
	}
	return out
}
