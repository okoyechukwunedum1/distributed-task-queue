package internal

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
)

// Handler holds HTTP handlers for the REST API and dashboard.
type Handler struct {
	store *Store
	queue *Queue
	cfg   *Config
}

// NewHandler creates a handler with dependencies.
func NewHandler(store *Store, queue *Queue, cfg *Config) *Handler {
	return &Handler{store: store, queue: queue, cfg: cfg}
}

// Routes builds and returns the application router.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	// REST API endpoints.
	r.Post("/api/tasks", h.CreateTask)
	r.Get("/api/tasks", h.ListTasks)
	r.Get("/api/tasks/{id}", h.GetTask)
	r.Delete("/api/tasks/{id}", h.CancelTask)
	r.Get("/api/stats", h.GetStats)

	// Static files (CSS, JS) - served from ./web folder.
	fs := http.FileServer(http.Dir("./web"))
	r.Handle("/static/*", http.StripPrefix("/static/", fs))

	// Dashboard route.
	r.Get("/dashboard", h.ServeDashboard)
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dashboard", http.StatusFound)
	})

	return r
}

// CreateTask accepts a JSON task and enqueues it.
func (h *Handler) CreateTask(w http.ResponseWriter, r *http.Request) {
	var req EnqueueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}
	if req.Type == "" {
		http.Error(w, `{"error":"task type is required"}`, http.StatusBadRequest)
		return
	}

	task := &Task{
		Type:       req.Type,
		Payload:    req.Payload,
		Status:     StatusPending,
		MaxRetries: h.cfg.MaxRetries,
	}

	// Handle delayed/scheduled tasks.
	if req.DelaySeconds != nil && *req.DelaySeconds > 0 {
		t := time.Now().UTC().Add(time.Duration(*req.DelaySeconds) * time.Second)
		task.ScheduledAt = &t
		task.Status = StatusScheduled
	}

	ctx := r.Context()
	if err := h.store.CreateTask(ctx, task); err != nil {
		log.Printf("CreateTask DB error: %v", err)
		http.Error(w, `{"error":"failed to create task"}`, http.StatusInternalServerError)
		return
	}

	// Send to Redis.
	if task.Status == StatusScheduled {
		if err := h.queue.EnqueueScheduled(ctx, task, *task.ScheduledAt); err != nil {
			log.Printf("CreateTask schedule error: %v", err)
			http.Error(w, `{"error":"failed to schedule task"}`, http.StatusInternalServerError)
			return
		}
	} else {
		if err := h.queue.Enqueue(ctx, task); err != nil {
			log.Printf("CreateTask enqueue error: %v", err)
			http.Error(w, `{"error":"failed to enqueue task"}`, http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(task)
}

// ListTasks returns paginated tasks.
func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}

	tasks, err := h.store.ListTasks(r.Context(), limit, offset)
	if err != nil {
		log.Printf("ListTasks error: %v", err)
		http.Error(w, `{"error":"failed to list tasks"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tasks)
}

// GetTask returns a single task by ID.
func (h *Handler) GetTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	task, err := h.store.GetTask(r.Context(), id)
	if err != nil {
		http.Error(w, `{"error":"task not found"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(task)
}

// CancelTask marks a pending/scheduled task as failed (cancelled).
func (h *Handler) CancelTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	task, err := h.store.GetTask(r.Context(), id)
	if err != nil {
		http.Error(w, `{"error":"task not found"}`, http.StatusNotFound)
		return
	}
	if task.Status != StatusPending && task.Status != StatusScheduled {
		http.Error(w, `{"error":"cannot cancel task in current status"}`, http.StatusBadRequest)
		return
	}

	task.Status = StatusFailed
	task.Error = "cancelled by user"
	task.UpdatedAt = time.Now().UTC()

	if err := h.store.UpdateTask(r.Context(), task); err != nil {
		http.Error(w, `{"error":"failed to cancel task"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetStats returns dashboard statistics.
func (h *Handler) GetStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.store.GetStats(r.Context())
	if err != nil {
		http.Error(w, `{"error":"failed to get stats"}`, http.StatusInternalServerError)
		return
	}

	mainLen, _ := h.queue.GetQueueLength(r.Context())
	schedLen, _ := h.queue.GetScheduledLength(r.Context())

	response := map[string]any{
		"db_stats":         stats,
		"queue_length":     mainLen,
		"scheduled_length": schedLen,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// ServeDashboard delivers the HTML dashboard.
func (h *Handler) ServeDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeFile(w, r, "./web/index.html")
}
