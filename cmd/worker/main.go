package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"taskqueue/internal"
)

func main() {
	cfg, err := internal.LoadConfig()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Use DATABASE_URL if provided (Railway), otherwise build from parts.
	connStr := cfg.DatabaseURL
	if connStr == "" {
		connStr = fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
			cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName)
	}

	store, err := internal.NewStore(connStr)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer store.Close()

	// Redis connection.
	var queue *internal.Queue
	if cfg.RedisURL != "" {
		queue, err = internal.NewQueueFromURL(cfg.RedisURL)
		if err != nil {
			log.Fatalf("Failed to parse Redis URL: %v", err)
		}
	} else {
		queue = internal.NewQueue(cfg.RedisAddr, cfg.RedisPass, cfg.RedisDB)
	}
	if err := queue.Ping(context.Background()); err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer queue.Close()

	// Create worker pool.
	pool := internal.NewWorkerPool(queue, store, cfg)

	// Register example task processors.
	pool.RegisterProcessor("email", func(ctx context.Context, task *internal.Task) error {
		log.Printf("[Processor] Sending email to: %v", task.Payload["to"])
		time.Sleep(2 * time.Second)
		return nil
	})

	pool.RegisterProcessor("image_processing", func(ctx context.Context, task *internal.Task) error {
		log.Printf("[Processor] Processing image: %v", task.Payload["url"])
		time.Sleep(3 * time.Second)
		return nil
	})

	pool.RegisterProcessor("data_export", func(ctx context.Context, task *internal.Task) error {
		log.Printf("[Processor] Exporting data for user: %v", task.Payload["user_id"])
		time.Sleep(4 * time.Second)
		return nil
	})

	// Start workers and scheduler.
	ctx, cancel := context.WithCancel(context.Background())
	pool.Start(ctx)

	scheduler := internal.NewScheduler(queue, store)
	go scheduler.Start(ctx)

	// Railway/Render health check for worker (only if PORT is set).
	go func() {
		if port := os.Getenv("PORT"); port != "" {
			http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("ok"))
			})
			log.Printf("Health check server starting on :%s", port)
			if err := http.ListenAndServe(":"+port, nil); err != nil {
				log.Printf("Health server error: %v", err)
			}
		}
	}()

	// Wait for shutdown signal.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down worker...")

	// Graceful shutdown sequence.
	scheduler.Stop()
	pool.Stop()
	cancel()

	log.Println("Worker exited gracefully")
}
