package main

import (
	"context"
	"fmt"
	"log"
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

	// Postgres connection.
	connStr := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName)

	store, err := internal.NewStore(connStr)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer store.Close()

	// Redis connection.
	queue := internal.NewQueue(cfg.RedisAddr, cfg.RedisPass, cfg.RedisDB)
	if err := queue.Ping(context.Background()); err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer queue.Close()

	// Create worker pool.
	pool := internal.NewWorkerPool(queue, store, cfg)

	// Register example task processors.
	pool.RegisterProcessor("email", func(ctx context.Context, task *internal.Task) error {
		log.Printf("[Processor] Sending email to: %v", task.Payload["to"])
		time.Sleep(2 * time.Second) // simulate work
		return nil
	})

	pool.RegisterProcessor("image_processing", func(ctx context.Context, task *internal.Task) error {
		log.Printf("[Processor] Processing image: %v", task.Payload["url"])
		time.Sleep(3 * time.Second) // simulate work
		// Simulate random failure for demonstration:
		// if rand.Intn(4) == 0 { return fmt.Errorf("image corrupt") }
		return nil
	})

	pool.RegisterProcessor("data_export", func(ctx context.Context, task *internal.Task) error {
		log.Printf("[Processor] Exporting data for user: %v", task.Payload["user_id"])
		time.Sleep(4 * time.Second) // simulate work
		return nil
	})

	// Start workers and scheduler.
	ctx, cancel := context.WithCancel(context.Background())
	pool.Start(ctx)

	scheduler := internal.NewScheduler(queue, store)
	go scheduler.Start(ctx)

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
