package worker

import (
	"context"
	"log"
	"sync"
	"time"

	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
)

type retryJob struct {
	userID    string
	projectID string
	nextRun   time.Time
	attempts  int
}

// SyncWorker 负责定时全量同步与失败重试的异步队列。
type SyncWorker struct {
	store  *repository.Store
	syncer *service.SyncService
	mu     sync.Mutex
	queue  map[string]*retryJob // 按 projectID 去重，避免重复入队
}

func NewSyncWorker(store *repository.Store, syncer *service.SyncService) *SyncWorker {
	return &SyncWorker{store: store, syncer: syncer, queue: map[string]*retryJob{}}
}

// Start 启动两个循环：24h 全量同步与失败重试 drain。
func (w *SyncWorker) Start(ctx context.Context) {
	w.syncer.SetRetry(w.RetryLater)

	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.RunOnce()
			}
		}
	}()

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.drainRetries(ctx)
			}
		}
	}()
}

// RunOnce 全量同步所有项目，带重试。
func (w *SyncWorker) RunOnce() {
	for _, project := range w.store.Snapshot().Repositories {
		if _, err := w.syncer.SyncWithRetry(project.UserID, project.ID, 3); err != nil {
			log.Printf("scheduled sync failed for %s: %v", project.Name, err)
		}
	}
}

// RetryLater 将失败项目加入重试队列（按 projectID 去重）。
func (w *SyncWorker) RetryLater(userID, projectID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.queue[projectID]; exists {
		return
	}
	w.queue[projectID] = &retryJob{
		userID:    userID,
		projectID: projectID,
		nextRun:   time.Now().Add(5 * time.Second),
		attempts:  0,
	}
}

// drainRetries 处理到期的重试任务，指数退避最多 3 次。
func (w *SyncWorker) drainRetries(ctx context.Context) {
	now := time.Now()
	var due []*retryJob
	w.mu.Lock()
	for _, job := range w.queue {
		if !job.nextRun.After(now) {
			due = append(due, job)
		}
	}
	w.mu.Unlock()

	for _, job := range due {
		select {
		case <-ctx.Done():
			return
		default:
		}
		_, err := w.syncer.Sync(job.userID, job.projectID)
		w.mu.Lock()
		current, exists := w.queue[job.projectID]
		if !exists {
			w.mu.Unlock()
			continue
		}
		if err == nil {
			delete(w.queue, job.projectID)
			w.mu.Unlock()
			continue
		}
		current.attempts++
		if current.attempts >= 3 {
			delete(w.queue, job.projectID)
			log.Printf("retry exhausted for project %s: %v", job.projectID, err)
			w.mu.Unlock()
			continue
		}
		// 指数退避：5s, 15s, 45s
		current.nextRun = time.Now().Add(time.Duration(5<<(current.attempts)) * time.Second)
		w.mu.Unlock()
	}
}
