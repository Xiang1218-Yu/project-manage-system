package service

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/pkg/auth"
)

func mustTokens(t *testing.T) *auth.TokenManager {
	t.Helper()
	return auth.NewTokenManager("test-secret", time.Hour)
}

// newTestStore 构造一个临时 JSON 文件 Store，避免污染真实数据文件。
func newTestStore(t *testing.T) *repository.Store {
	t.Helper()
	dir := t.TempDir()
	store, err := repository.NewStore(dir + "/store.json")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

// TestNewIDConcurrentUnique 验证 newID 在高并发下不出重复 ID。
// 旧实现（非原子 sequence++ + 纳秒时间戳）在此用例下会产生大量重复。
func TestNewIDConcurrentUnique(t *testing.T) {
	const goroutines = 50
	const perG = 500
	var mu sync.Mutex
	seen := make(map[string]struct{}, goroutines*perG)
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perG; i++ {
				id := newID("repo")
				mu.Lock()
				if _, dup := seen[id]; dup {
					t.Errorf("duplicate id from goroutine %d: %s", g, id)
				}
				seen[id] = struct{}{}
				mu.Unlock()
			}
		}(g)
	}
	wg.Wait()
	if len(seen) != goroutines*perG {
		t.Errorf("unique ids = %d, want %d (duplicates dropped)", len(seen), goroutines*perG)
	}
}

// TestCreateConcurrentUnique 验证并发创建项目时每个返回对象 ID 唯一、且全部可被查询命中。
func TestCreateConcurrentUnique(t *testing.T) {
	store := newTestStore(t)
	svc := NewProjectService(store)
	const n = 100

	type result struct {
		id    string
		index int
	}
	results := make([]result, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		i := i
		go func() {
			defer wg.Done()
			p, err := svc.Create("user_1", domain.Repository{
				Name: fmt.Sprintf("repo-%d", i),
				URL:  fmt.Sprintf("https://github.com/u/repo-%d", i),
			})
			if err != nil {
				t.Errorf("create %d: %v", i, err)
				return
			}
			results[i] = result{id: p.ID, index: i}
		}()
	}
	wg.Wait()

	seen := make(map[string]int, n)
	for _, r := range results {
		if r.id == "" {
			t.Fatalf("create %d returned empty id", r.index)
		}
		if prev, dup := seen[r.id]; dup {
			t.Fatalf("duplicate project id %s (creations %d and %d)", r.id, prev, r.index)
		}
		seen[r.id] = r.index
	}

	// 落库后逐一查询，确认每个 ID 恰好命中自身、不串对象。
	got := make(map[string]domain.Repository, n)
	for _, p := range store.Snapshot().Repositories {
		got[p.ID] = p
	}
	if len(got) != n {
		t.Errorf("persisted count = %d, want %d (records may have overlapped)", len(got), n)
	}
	for _, r := range results {
		p, ok := got[r.id]
		if !ok {
			t.Errorf("id %s missing from persisted store", r.id)
			continue
		}
		if p.UserID != "user_1" {
			t.Errorf("id %s has wrong user_id %q", r.id, p.UserID)
		}
		// 名称应与创建时的序号对应，证明未被其它并发创建覆盖/串号。
		wantName := fmt.Sprintf("repo-%d", r.index)
		if p.Name != wantName {
			t.Errorf("id %s name = %q, want %q (object identity crossed)", r.id, p.Name, wantName)
		}
	}
}

// TestRegisterConcurrentUnique 验证并发注册产生唯一 userID 且无相互覆盖。
func TestRegisterConcurrentUnique(t *testing.T) {
	store := newTestStore(t)
	auth := NewAuthService(store, mustTokens(t))
	const n = 80

	ids := make([]string, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		i := i
		go func() {
			defer wg.Done()
			u, _, err := auth.Register(
				fmt.Sprintf("user%03d", i),
				fmt.Sprintf("u%03d@example.com", i),
				"password123",
			)
			if err != nil {
				t.Errorf("register %d: %v", i, err)
				return
			}
			ids[i] = u.ID
		}()
	}
	wg.Wait()

	seen := make(map[string]int, n)
	for i, id := range ids {
		if id == "" {
			t.Fatalf("register %d returned empty id", i)
		}
		if prev, dup := seen[id]; dup {
			t.Fatalf("duplicate user id %s (registrations %d and %d)", id, prev, i)
		}
		seen[id] = i
	}

	// 每个 token 绑定的 user.ID 应能被 User(id) 正确反查、且不串号。
	for i, id := range ids {
		u, err := auth.User(id)
		if err != nil {
			t.Errorf("User(%s): %v", id, err)
			continue
		}
		if u.ID != id {
			t.Errorf("User(%s) returned id %q (identity crossed)", id, u.ID)
		}
		want := fmt.Sprintf("user%03d", i)
		if u.Username != want {
			t.Errorf("id %s username = %q, want %q", id, u.Username, want)
		}
	}
}
