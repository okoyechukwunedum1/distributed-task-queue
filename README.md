# Distributed Task Queue

A simple but complete distributed task queue built with Go, Redis, and PostgreSQL. I built this to understand how background job systems actually work under the hood — things like worker pools, retries, dead letter queues, and graceful shutdowns.

## What It Does

You send tasks (like "send an email" or "process an image") through a REST API. The API saves them to PostgreSQL, pushes them into a Redis queue, and a pool of Go workers picks them up and processes them in the background. If a task fails, it retries with a delay. If it keeps failing, it gets moved to a dead letter queue so it doesn't clog up the system.

There's also a web dashboard where you can create tasks and watch them move through the pipeline in real time.

## Tech Stack

- Go — API server and worker pool
- Redis — Message broker / queue
- PostgreSQL — Persistent task storage
- HTML/CSS/JS — Dashboard
- Docker — One-command setup
- Chi — HTTP router
- go-redis — Redis client

## Features

- REST API for creating and managing tasks
- Worker pool using Go goroutines
- Retry logic with exponential backoff
- Dead letter queue for permanently failed tasks
- Scheduled / delayed jobs
- Real-time web dashboard
- Graceful shutdown (workers finish current tasks before exiting)
- Unit tests included

## Quick Start (Docker)

If you have Docker installed, this is the easiest way:

docker-compose up --build -d


Then open [http://localhost:8080/dashboard](http://localhost:8080/dashboard)

To stop everything:

docker-compose down -v

## Running Locally

If you already have PostgreSQL and Redis running locally:

1. Create the database:

psql -U postgres -c "CREATE DATABASE taskqueue;"
psql -U postgres -d taskqueue -f migrations/001_init.sql

2. Copy the environment file and edit if your DB password is different:

cp .env.example .env

3. Install dependencies:

go mod tidy

4. Build:

go build -o bin/api ./cmd/api
go build -o bin/worker ./cmd/worker

5. Start the API (Terminal 1):

./bin/api

6. Start the worker (Terminal 2):
./bin/worker


7. Open [http://localhost:8080/dashboard](http://localhost:8080/dashboard)

## API Usage

Create a task:

curl -X POST http://localhost:8080/api/tasks \
  -H "Content-Type: application/json" \
  -d '{"type":"email","payload":{"to":"user@example.com"}}'

Create a delayed task (runs in 60 seconds):

curl -X POST http://localhost:8080/api/tasks \
  -H "Content-Type: application/json" \
  -d '{"type":"data_export","payload":{"user_id":"123"},"delay_seconds":60}'


List tasks:

curl http://localhost:8080/api/tasks

Get stats:

curl http://localhost:8080/api/stats

## Project Structure

.
├── cmd/
│   ├── api/          # HTTP server entrypoint
│   └── worker/       # Worker pool entrypoint
├── internal/         # Core logic (store, queue, workers, scheduler)
├── web/              # Dashboard files
├── migrations/       # SQL schema
├── tests/            # Unit tests
├── Dockerfile
├── docker-compose.yml
└── README.md

## What I Learned

- How to use Redis lists and sorted sets as a message broker
- How goroutines and channels work together in a worker pool
- Why you need a dead letter queue (so one bad job doesn't crash everything)
- How to gracefully shut down a Go service without dropping active tasks
- How to serve static files alongside a REST API

## Future Improvements

- Add WebSocket support to the dashboard for true real-time updates
- Add Prometheus metrics
- Support multiple queues with different priorities
- Add authentication to the API
- Retry dead letter tasks manually from the dashboard

## License

MIT
