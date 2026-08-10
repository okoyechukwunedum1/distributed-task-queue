.PHONY: build run-api run-worker test docker-up docker-down

build:
	go build -o bin/api ./cmd/api
	go build -o bin/worker ./cmd/worker

run-api:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

test:
	go test -v ./...

docker-up:
	docker-compose up --build -d

docker-down:
	docker-compose down -v