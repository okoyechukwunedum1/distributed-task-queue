package internal

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis key names.
const (
	QueueKeyMain      = "taskqueue:main"
	QueueKeyScheduled = "taskqueue:scheduled"
)

// Queue wraps Redis operations for our task broker.
type Queue struct {
	client *redis.Client
}

// NewQueue creates a Redis client from individual parts.
func NewQueue(addr, password string, db int) *Queue {
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
	return &Queue{client: rdb}
}

// NewQueueFromURL creates a Redis client from a Redis URL (Railway format).
func NewQueueFromURL(url string) (*Queue, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	rdb := redis.NewClient(opts)
	return &Queue{client: rdb}, nil
}

// Ping verifies Redis connectivity.
func (q *Queue) Ping(ctx context.Context) error {
	return q.client.Ping(ctx).Err()
}

// Close disconnects from Redis.
func (q *Queue) Close() error {
	return q.client.Close()
}

// Enqueue pushes a task to the front of the main queue (LPush).
func (q *Queue) Enqueue(ctx context.Context, task *Task) error {
	data, err := json.Marshal(task)
	if err != nil {
		return err
	}
	return q.client.LPush(ctx, QueueKeyMain, data).Err()
}

// EnqueueScheduled adds a task to a sorted set with a timestamp score.
func (q *Queue) EnqueueScheduled(ctx context.Context, task *Task, runAt time.Time) error {
	data, err := json.Marshal(task)
	if err != nil {
		return err
	}
	return q.client.ZAdd(ctx, QueueKeyScheduled, redis.Z{
		Score:  float64(runAt.Unix()),
		Member: data,
	}).Err()
}

// Dequeue blocks until a task is available on the main queue (BRPop).
func (q *Queue) Dequeue(ctx context.Context, timeout time.Duration) (*Task, error) {
	result, err := q.client.BRPop(ctx, timeout, QueueKeyMain).Result()
	if err == redis.Nil {
		return nil, nil // no item available
	}
	if err != nil {
		return nil, err
	}
	if len(result) < 2 {
		return nil, fmt.Errorf("unexpected redis result length")
	}

	var task Task
	if err := json.Unmarshal([]byte(result[1]), &task); err != nil {
		return nil, err
	}
	return &task, nil
}

// FetchDueScheduled pulls tasks whose time has come from the scheduled set.
func (q *Queue) FetchDueScheduled(ctx context.Context, now time.Time) ([]Task, error) {
	results, err := q.client.ZRangeByScore(ctx, QueueKeyScheduled, &redis.ZRangeBy{
		Min:    "0",
		Max:    fmt.Sprintf("%d", now.Unix()),
		Offset: 0,
		Count:  100,
	}).Result()
	if err != nil {
		return nil, err
	}

	var tasks []Task
	for _, r := range results {
		var task Task
		if err := json.Unmarshal([]byte(r), &task); err != nil {
			continue
		}
		tasks = append(tasks, task)
	}

	// Remove fetched items from the scheduled set.
	if len(results) > 0 {
		members := make([]any, len(results))
		for i, r := range results {
			members[i] = r
		}
		q.client.ZRem(ctx, QueueKeyScheduled, members...)
	}

	return tasks, nil
}

// GetQueueLength returns the number of tasks waiting in the main queue.
func (q *Queue) GetQueueLength(ctx context.Context) (int64, error) {
	return q.client.LLen(ctx, QueueKeyMain).Result()
}

// GetScheduledLength returns the number of future scheduled tasks.
func (q *Queue) GetScheduledLength(ctx context.Context) (int64, error) {
	return q.client.ZCard(ctx, QueueKeyScheduled).Result()
}
