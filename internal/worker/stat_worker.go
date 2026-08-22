package worker

import (
	"context"
	"log"
	"time"

	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
)

// StatWorker 是一个轻量统计心跳：每 6 小时遍历用户打印一行汇总。
//
// 统计数据在 StatsService.Build 中按需计算（够快、始终新鲜），
// 因此本 worker 不做持久化缓存——它是 system.md 文件结构中描述的占位与未来缓存钩子。
// 真正的缓存层（如 Redis）接入后，可在此处预计算并写入。
type StatWorker struct {
	store  *repository.Store
	stats  *service.StatsService
	tick   time.Duration
}

func NewStatWorker(store *repository.Store, stats *service.StatsService) *StatWorker {
	return &StatWorker{store: store, stats: stats, tick: 6 * time.Hour}
}

func (w *StatWorker) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(w.tick)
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
}

func (w *StatWorker) RunOnce() {
	for _, user := range w.store.Snapshot().Users {
		stats := w.stats.Build(user.ID)
		log.Printf("stat heartbeat: user=%s projects=%d stars=%d influence=%d",
			user.Username, stats.ProjectCount, stats.TotalStars, stats.InfluenceScore)
	}
}
