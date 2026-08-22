package protected_tests

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
	"opensource-hub/pkg/auth"
)

func TestConcurrentRegisterAndProjectIDsRemainUnique(t *testing.T) {
	// The production chain is newID -> Register/Create -> Store.Update.
	store, err := repository.NewStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	authService := service.NewAuthService(store, auth.NewTokenManager("test-secret", time.Hour))
	projectService := service.NewProjectService(store)

	const userCount = 32
	const projectCount = 64
	start := make(chan struct{})
	errs := make(chan error, userCount+projectCount)
	var wg sync.WaitGroup

	for i := 0; i < userCount; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, _, err := authService.Register(
				fmt.Sprintf("user-%d", i),
				fmt.Sprintf("user-%d@example.com", i),
				"hunter2",
			)
			if err != nil {
				errs <- fmt.Errorf("register %d: %w", i, err)
			}
		}(i)
	}
	for i := 0; i < projectCount; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := projectService.Create("owner", domain.Repository{
				Name: fmt.Sprintf("project-%d", i),
				URL:  fmt.Sprintf("https://github.com/example/project-%d", i),
			})
			if err != nil {
				errs <- fmt.Errorf("create project %d: %w", i, err)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	data := store.Snapshot()
	if len(data.Users) != userCount {
		t.Fatalf("user count changed: got=%d want=%d", len(data.Users), userCount)
	}
	if len(data.Repositories) != projectCount {
		t.Fatalf("project count changed: got=%d want=%d", len(data.Repositories), projectCount)
	}
	userIDs := map[string]struct{}{}
	for _, user := range data.Users {
		if _, exists := userIDs[user.ID]; exists {
			t.Fatalf("duplicate user id: %s", user.ID)
		}
		userIDs[user.ID] = struct{}{}
	}
	projectIDs := map[string]struct{}{}
	for _, project := range data.Repositories {
		if _, exists := projectIDs[project.ID]; exists {
			t.Fatalf("duplicate project id: %s", project.ID)
		}
		projectIDs[project.ID] = struct{}{}
	}
}
