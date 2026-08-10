package internal

import (
	"context"
	"log"
	"time"
)

// Scheduler periodically checks for tasks that are due to run.
type Scheduler struct {
	queue *Queue
	store *Store
	quit  chan struct{}
}

// NewScheduler creates a new scheduler instance.
func NewScheduler(queue *Queue, store *Store) *Scheduler {
	return &Scheduler{
		queue: queue,
		store: store,
		quit:  make(chan struct{}),
	}
}

// Start runs the scheduler loop until Stop is called.
func (s *Scheduler) Start(ctx context.Context) {
	log.Println("Starting scheduler")
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.quit:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.poll(ctx)
		}
	}
}

// Stop signals the scheduler to exit.
func (s *Scheduler) Stop() {
	log.Println("Stopping scheduler")
	close(s.quit)
}

// poll moves due scheduled tasks into the active queue.
func (s *Scheduler) poll(ctx context.Context) {
	now := time.Now().UTC()

	// 1. Check Redis scheduled sorted set.
	tasks, err := s.queue.FetchDueScheduled(ctx, now)
	if err != nil {
		log.Printf("Scheduler Redis error: %v", err)
		return
	}
	for _, task := range tasks {
		task.Status = StatusPending
		task.ScheduledAt = nil
		if err := s.store.UpdateTask(ctx, &task); err != nil {
			log.Printf("Scheduler update error: %v", err)
			continue
		}
		if err := s.queue.Enqueue(ctx, &task); err != nil {
			log.Printf("Scheduler enqueue error: %v", err)
		} else {
			log.Printf("Scheduler promoted Redis task %s", task.ID)
		}
	}

	// 2. Check Postgres for any scheduled tasks (fallback / API-created delayed tasks).
	pgTasks, err := s.store.GetPendingTasksDue(ctx, now)
	if err != nil {
		log.Printf("Scheduler Postgres error: %v", err)
		return
	}
	for _, task := range pgTasks {
		task.Status = StatusPending
		task.ScheduledAt = nil
		if err := s.store.UpdateTask(ctx, &task); err != nil {
			log.Printf("Scheduler pg update error: %v", err)
			continue
		}
		if err := s.queue.Enqueue(ctx, &task); err != nil {
			log.Printf("Scheduler pg enqueue error: %v", err)
		} else {
			log.Printf("Scheduler promoted Postgres task %s", task.ID)
		}
	}
}
