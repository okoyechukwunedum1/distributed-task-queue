package internal

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

// WorkerPool manages a fixed number of goroutines that process tasks.
type WorkerPool struct {
	queue      *Queue
	store      *Store
	cfg        *Config
	wg         sync.WaitGroup
	quit       chan struct{}
	processors map[string]TaskProcessor
	mu         sync.RWMutex
}

// TaskProcessor is a function that handles a specific task type.
type TaskProcessor func(ctx context.Context, task *Task) error

// NewWorkerPool initializes the pool (but does not start it yet).
func NewWorkerPool(queue *Queue, store *Store, cfg *Config) *WorkerPool {
	return &WorkerPool{
		queue:      queue,
		store:      store,
		cfg:        cfg,
		quit:       make(chan struct{}),
		processors: make(map[string]TaskProcessor),
	}
}

// RegisterProcessor maps a task type to its handler function.
func (wp *WorkerPool) RegisterProcessor(taskType string, fn TaskProcessor) {
	wp.mu.Lock()
	defer wp.mu.Unlock()
	wp.processors[taskType] = fn
}

// Start launches the configured number of worker goroutines.
func (wp *WorkerPool) Start(ctx context.Context) {
	log.Printf("Starting worker pool with %d workers", wp.cfg.WorkerCount)
	for i := 0; i < wp.cfg.WorkerCount; i++ {
		wp.wg.Add(1)
		go wp.worker(ctx, i)
	}
}

// Stop signals all workers to finish and waits for them.
func (wp *WorkerPool) Stop() {
	log.Println("Stopping worker pool...")
	close(wp.quit)
	wp.wg.Wait()
	log.Println("Worker pool stopped")
}

// worker loops forever pulling tasks from Redis.
func (wp *WorkerPool) worker(ctx context.Context, id int) {
	defer wp.wg.Done()

	for {
		select {
		case <-wp.quit:
			return
		case <-ctx.Done():
			return
		default:
		}

		task, err := wp.queue.Dequeue(ctx, 5*time.Second)
		if err != nil {
			log.Printf("Worker %d dequeue error: %v", id, err)
			continue
		}
		if task == nil {
			continue // timeout, loop again
		}

		log.Printf("Worker %d processing task %s (%s)", id, task.ID, task.Type)
		wp.processTask(ctx, task)
	}
}

// processTask runs the correct processor and handles success or failure.
func (wp *WorkerPool) processTask(ctx context.Context, task *Task) {
	// Mark as processing in DB.
	task.Status = StatusProcessing
	task.UpdatedAt = time.Now().UTC()
	if err := wp.store.UpdateTask(ctx, task); err != nil {
		log.Printf("Failed to update task to processing: %v", err)
	}

	// Look up the processor.
	wp.mu.RLock()
	processor, ok := wp.processors[task.Type]
	wp.mu.RUnlock()

	if !ok {
		task.Status = StatusFailed
		task.Error = fmt.Sprintf("no processor registered for type: %s", task.Type)
		wp.handleFailure(ctx, task)
		return
	}

	// Execute the task.
	if err := processor(ctx, task); err != nil {
		task.Status = StatusFailed
		task.Error = err.Error()
		wp.handleFailure(ctx, task)
		return
	}

	// Success.
	task.Status = StatusCompleted
	task.Error = ""
	task.UpdatedAt = time.Now().UTC()
	if err := wp.store.UpdateTask(ctx, task); err != nil {
		log.Printf("Failed to update completed task: %v", err)
	} else {
		log.Printf("Task %s completed successfully", task.ID)
	}
}

// handleFailure decides whether to retry or move to dead letter queue.
func (wp *WorkerPool) handleFailure(ctx context.Context, task *Task) {
	task.RetryCount++
	task.UpdatedAt = time.Now().UTC()

	// Retry with exponential backoff if we haven't exceeded MaxRetries.
	if task.RetryCount <= task.MaxRetries {
		delay := time.Duration(1<<task.RetryCount) * time.Second
		if delay > 60*time.Second {
			delay = 60 * time.Second
		}
		runAt := time.Now().UTC().Add(delay)
		task.ScheduledAt = &runAt
		task.Status = StatusScheduled

		if err := wp.store.UpdateTask(ctx, task); err != nil {
			log.Printf("Failed to update retry task: %v", err)
			return
		}
		if err := wp.queue.EnqueueScheduled(ctx, task, *task.ScheduledAt); err != nil {
			log.Printf("Failed to enqueue scheduled retry: %v", err)
		} else {
			log.Printf("Task %s scheduled for retry %d/%d in %v", task.ID, task.RetryCount, task.MaxRetries, delay)
		}
		return
	}

	// No more retries -> Dead Letter Queue.
	task.Status = StatusDeadLetter
	if err := wp.store.UpdateTask(ctx, task); err != nil {
		log.Printf("Failed to move task to dead letter: %v", err)
	} else {
		log.Printf("Task %s moved to dead letter queue after %d retries", task.ID, task.RetryCount)
	}
}
