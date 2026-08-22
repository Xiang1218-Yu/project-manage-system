package worker

import (
	"context"
	"testing"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
	"opensource-hub/pkg/gitee"
	"opensource-hub/pkg/github"
)

// newSyncerForTest 构造一个不打网络的 SyncService：所有 Sync 必然失败，
// 因为项目 URL 指向非 github/gitee 域名，resolveProvider 立即返回错误。
func newSyncerForTest(t *testing.T) (*service.SyncService, *repository.Store) {
	t.Helper()
	store, err := repository.NewStore(t.TempDir() + "/store.json")
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	syncer := service.NewSyncService(store, github.NewClient(""), gitee.NewClient(""))
	return syncer, store
}

// seedProject 写入一个 URL 指向不支持平台的项目，使 Sync 必然失败。
func seedProject(t *testing.T, store *repository.Store, userID, projectID string) {
	t.Helper()
	if err := store.Update(func(d *domain.Data) error {
		d.Repositories = append(d.Repositories, domain.Repository{
			ID: projectID, UserID: userID, Name: projectID,
			// 非支持的代码托管平台：resolveProvider 返回错误，Sync 必失败且不打网络。
			URL: "https://bitbucket.org/u/" + projectID,
		})
		return nil
	}); err != nil {
		t.Fatalf("seed project: %v", err)
	}
}

// TestRetryLaterDoesNotShadowConcurrentFailures 回归：同一用户多项目
// 并发失败时，后入队项目的重试不得被先入队项目遮蔽。
// 修复前 queue 以 userID 为 key，只有第一个 job 入队成功，第二个被丢弃。
func TestRetryLaterDoesNotShadowConcurrentFailures(t *testing.T) {
	syncer, store := newSyncerForTest(t)
	w := NewSyncWorker(store, syncer)

	seedProject(t, store, "user-A", "proj-1")
	seedProject(t, store, "user-A", "proj-2")

	// 两个项目同属 user-A 且几乎同时失败入队。
	w.RetryLater("user-A", "proj-1")
	w.RetryLater("user-A", "proj-2")

	w.mu.Lock()
	got := len(w.queue)
	_, p1 := w.queue["proj-1"]
	_, p2 := w.queue["proj-2"]
	w.mu.Unlock()

	if got != 2 {
		t.Fatalf("两个失败项目应各占一个队列槽位，got queue=%d（修复前为 1，即遮蔽）", got)
	}
	if !p1 || !p2 {
		t.Fatalf("proj-1/proj-2 都应在队列中，got proj-1=%v proj-2=%v", p1, p2)
	}
}

// TestRetryLaterDoesNotShadowAcrossUsers 回归：跨用户失败互不遮蔽。
func TestRetryLaterDoesNotShadowAcrossUsers(t *testing.T) {
	syncer, store := newSyncerForTest(t)
	w := NewSyncWorker(store, syncer)

	seedProject(t, store, "user-A", "proj-A1")
	seedProject(t, store, "user-B", "proj-B1")

	w.RetryLater("user-A", "proj-A1")
	w.RetryLater("user-B", "proj-B1")

	w.mu.Lock()
	_, a := w.queue["proj-A1"]
	_, b := w.queue["proj-B1"]
	w.mu.Unlock()

	if !a || !b {
		t.Fatalf("跨用户失败应互不遮蔽，got A1=%v B1=%v", a, b)
	}
}

// TestDrainRetriesKeepsBackoffForKeyProject 锁定 drain 的 key 一致性：
// 以 projectID（而非 userID）回收 job。若仍按 userID 取，删除/退避会命中错误的槽位。
func TestDrainRetriesKeepsBackoffForKeyProject(t *testing.T) {
	syncer, store := newSyncerForTest(t)
	w := NewSyncWorker(store, syncer)

	seedProject(t, store, "user-A", "proj-1")
	seedProject(t, store, "user-A", "proj-2")

	w.RetryLater("user-A", "proj-1")
	w.RetryLater("user-A", "proj-2")

	// 立即到期，drain 会执行（失败的）Sync，随后应原地退避而非删除。
	w.mu.Lock()
	for _, job := range w.queue {
		job.nextRun = time.Now().Add(-time.Second)
	}
	w.mu.Unlock()

	w.drainRetries(context.Background())

	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.queue) != 2 {
		t.Fatalf("两个项目仍失败应保留在队列退避，got queue=%d", len(w.queue))
	}
	j1 := w.queue["proj-1"]
	j2 := w.queue["proj-2"]
	if j1 == nil || j2 == nil {
		t.Fatalf("proj-1/proj-2 退避后仍应在队列中，got %v / %v", j1, j2)
	}
	if j1.attempts != 1 || j2.attempts != 1 {
		t.Fatalf("各项目 attempts 应各增 1，got proj-1=%d proj-2=%d", j1.attempts, j2.attempts)
	}
}

// TestDrainRetriesExhaustedWritesTerminalLog 回归：重试耗尽时必须写终态日志，
// 否则前端只能看到中途 failed 而看不到收敛结果（状态不一致）。
func TestDrainRetriesExhaustedWritesTerminalLog(t *testing.T) {
	syncer, store := newSyncerForTest(t)
	w := NewSyncWorker(store, syncer)

	seedProject(t, store, "user-A", "proj-1")
	w.RetryLater("user-A", "proj-1")

	// 连续 3 轮 drain，每轮都失败 -> attempts 达到 3 后耗尽出队。
	for round := 0; round < 3; round++ {
		w.mu.Lock()
		for _, job := range w.queue {
			job.nextRun = time.Now().Add(-time.Second)
		}
		w.mu.Unlock()
		w.drainRetries(context.Background())
	}

	w.mu.Lock()
	_, stillQueued := w.queue["proj-1"]
	w.mu.Unlock()
	if stillQueued {
		t.Fatalf("重试 3 次后应出队，仍存在")
	}

	logs := syncer.Logs("user-A", "proj-1", 50)
	var hasExhausted bool
	for _, l := range logs {
		if l.Status == "exhausted" {
			hasExhausted = true
		}
	}
	if !hasExhausted {
		t.Fatalf("重试耗尽应写入 exhausted 终态日志，got logs=%+v", logs)
	}
}
