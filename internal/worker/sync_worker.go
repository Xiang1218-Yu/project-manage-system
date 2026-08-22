package worker

import (
	"context"
	"fmt"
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
	queue  map[string]*retryJob // 按 projectID 去重，避免同一项目重复入队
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
//
// 关键点：当同一项目已有 job 在队时，不要丢弃本次入队请求，
// 否则同一用户多项目并发失败时，先入队的项目会遮蔽后入队项目的重试。
// 已有 job 时保留其 attempts 不变，仅把 nextRun 对齐为最新退避起点，
// 避免被反复失败回调无限顺延导致重试饥饿。
func (w *SyncWorker) RetryLater(userID, projectID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if job, exists := w.queue[projectID]; exists {
		// 已在队：刷新 userID（理论不变），保持 attempts，重置退避窗口。
		job.userID = userID
		job.nextRun = time.Now().Add(5 * time.Second)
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
//
// 注意并发：drain 在解锁后执行 Sync，期间该 job 仍留在 queue 中
// （以 projectID 为 key）。若执行期间同一项目又被失败回调刷入，
// RetryLater 会重置 nextRun；因此执行完毕重新加锁后必须以 projectID
// 重新取最新 job，而不是沿用解锁前的旧指针，否则会用过期状态覆盖。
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
			// 执行期间 job 已被删除（例如并发 drain 或手动清理）。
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
			w.mu.Unlock()
			log.Printf("retry exhausted for project %s: %v", job.projectID, err)
			// 记录终态日志，避免前端只看到中途 failed 而不知重试已放弃。
			_ = w.syncer.AppendLog(job.userID, job.projectID, "exhausted", fmt.Sprintf("重试耗尽：%v", err))
			continue
		}
		// 指数退避：5s, 15s, 45s
		current.nextRun = time.Now().Add(time.Duration(5<<(current.attempts)) * time.Second)
		w.mu.Unlock()
	}
}
