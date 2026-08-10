package internal

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

// Store handles all database operations using PostgreSQL.
type Store struct {
	db *sql.DB
}

// NewStore opens a connection to PostgreSQL.
func NewStore(connStr string) (*Store, error) {
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return &Store{db: db}, nil
}

// Close shuts down the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// CreateTask inserts a new task into Postgres.
func (s *Store) CreateTask(ctx context.Context, task *Task) error {
	if task.ID == "" {
		task.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	task.CreatedAt = now
	task.UpdatedAt = now
	if task.Status == "" {
		task.Status = StatusPending
	}

	payload, err := json.Marshal(task.Payload)
	if err != nil {
		return err
	}

	var scheduledAt sql.NullTime
	if task.ScheduledAt != nil {
		scheduledAt = sql.NullTime{Time: *task.ScheduledAt, Valid: true}
	}

	query := `
		INSERT INTO tasks (id, type, payload, status, retry_count, max_retries, scheduled_at, created_at, updated_at, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	_, err = s.db.ExecContext(ctx, query,
		task.ID, task.Type, payload, task.Status, task.RetryCount, task.MaxRetries,
		scheduledAt, task.CreatedAt, task.UpdatedAt, task.Error,
	)
	return err
}

// GetTask fetches a single task by ID.
func (s *Store) GetTask(ctx context.Context, id string) (*Task, error) {
	query := `SELECT id, type, payload, status, retry_count, max_retries, scheduled_at, created_at, updated_at, error FROM tasks WHERE id = $1`
	row := s.db.QueryRowContext(ctx, query, id)

	var task Task
	var payload []byte
	var scheduledAt sql.NullTime

	err := row.Scan(&task.ID, &task.Type, &payload, &task.Status, &task.RetryCount, &task.MaxRetries, &scheduledAt, &task.CreatedAt, &task.UpdatedAt, &task.Error)
	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal(payload, &task.Payload); err != nil {
		return nil, err
	}
	if scheduledAt.Valid {
		task.ScheduledAt = &scheduledAt.Time
	}
	return &task, nil
}

// UpdateTask modifies an existing task.
func (s *Store) UpdateTask(ctx context.Context, task *Task) error {
	task.UpdatedAt = time.Now().UTC()
	payload, err := json.Marshal(task.Payload)
	if err != nil {
		return err
	}

	var scheduledAt sql.NullTime
	if task.ScheduledAt != nil {
		scheduledAt = sql.NullTime{Time: *task.ScheduledAt, Valid: true}
	}

	query := `
		UPDATE tasks SET type=$2, payload=$3, status=$4, retry_count=$5, max_retries=$6, scheduled_at=$7, updated_at=$8, error=$9
		WHERE id=$1
	`
	_, err = s.db.ExecContext(ctx, query,
		task.ID, task.Type, payload, task.Status, task.RetryCount, task.MaxRetries,
		scheduledAt, task.UpdatedAt, task.Error,
	)
	return err
}

// ListTasks returns tasks ordered by creation time.
func (s *Store) ListTasks(ctx context.Context, limit, offset int) ([]Task, error) {
	query := `SELECT id, type, payload, status, retry_count, max_retries, scheduled_at, created_at, updated_at, error FROM tasks ORDER BY created_at DESC LIMIT $1 OFFSET $2`
	rows, err := s.db.QueryContext(ctx, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var task Task
		var payload []byte
		var scheduledAt sql.NullTime

		if err := rows.Scan(&task.ID, &task.Type, &payload, &task.Status, &task.RetryCount, &task.MaxRetries, &scheduledAt, &task.CreatedAt, &task.UpdatedAt, &task.Error); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(payload, &task.Payload); err != nil {
			return nil, err
		}
		if scheduledAt.Valid {
			task.ScheduledAt = &scheduledAt.Time
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

// GetStats returns counts grouped by status.
func (s *Store) GetStats(ctx context.Context) (map[string]int, error) {
	query := `SELECT status, COUNT(*) FROM tasks GROUP BY status`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats := make(map[string]int)
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		stats[status] = count
	}
	return stats, rows.Err()
}

// GetPendingTasksDue finds scheduled tasks that are ready to run.
func (s *Store) GetPendingTasksDue(ctx context.Context, before time.Time) ([]Task, error) {
	query := `
		SELECT id, type, payload, status, retry_count, max_retries, scheduled_at, created_at, updated_at, error
		FROM tasks
		WHERE status = $1 AND scheduled_at <= $2
		ORDER BY scheduled_at ASC
	`
	rows, err := s.db.QueryContext(ctx, query, StatusScheduled, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var task Task
		var payload []byte
		var scheduledAt sql.NullTime

		if err := rows.Scan(&task.ID, &task.Type, &payload, &task.Status, &task.RetryCount, &task.MaxRetries, &scheduledAt, &task.CreatedAt, &task.UpdatedAt, &task.Error); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(payload, &task.Payload); err != nil {
			return nil, err
		}
		if scheduledAt.Valid {
			task.ScheduledAt = &scheduledAt.Time
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}
