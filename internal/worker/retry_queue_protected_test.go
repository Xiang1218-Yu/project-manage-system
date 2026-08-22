package worker

import (
	"sync"
	"testing"
)

func TestRetryQueueKeepsProjectsDistinct(t *testing.T) {
	w := &SyncWorker{queue: map[string]*retryJob{}}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, projectID := range []string{"project-a", "project-b"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			<-start
			w.RetryLater("user-1", id)
		}(projectID)
	}
	close(start)
	wg.Wait()

	// RetryLater must key the queue by projectID, not only by userID.
	if len(w.queue) != 2 {
		t.Fatalf("retry queue collapsed projects: got=%d want=2", len(w.queue))
	}
	for _, projectID := range []string{"project-a", "project-b"} {
		job, ok := w.queue[projectID]
		if !ok || job.projectID != projectID || job.userID != "user-1" {
			t.Fatalf("retry job missing for projectID=%s: %+v", projectID, job)
		}
	}
}
