package protected_tests

import (
	"path/filepath"
	"testing"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
)

func TestProjectUpdatePreservesOmittedCollections(t *testing.T) {
	store, err := repository.NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	projects := service.NewProjectService(store)
	created, err := projects.Create("user-1", domain.Repository{
		Name: "original",
		URL:  "https://github.com/example/original",
		Tags: []string{"go", "web"},
		Screenshots: []domain.Screenshot{{
			URL: "https://example.com/shot.png", Caption: "首页",
		}},
		Versions: []domain.Version{{
			Version: "v1.0.0", ChangeLog: "首发",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	updated, err := projects.Update("user-1", created.ID, domain.Repository{
		Name: "renamed",
		URL:  created.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Tags) != 2 || len(updated.Screenshots) != 1 || len(updated.Versions) != 1 {
		t.Fatalf("project collections were cleared: tags=%v screenshots=%v versions=%v",
			updated.Tags, updated.Screenshots, updated.Versions)
	}
}
