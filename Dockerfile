# ---------- Build stage ----------
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Install git for fetching dependencies.
RUN apk add --no-cache git

# Copy module files and download dependencies.
COPY go.mod go.sum ./
RUN go mod download

# Cache buster - change this number to force a rebuild
ARG CACHEBUST=2

# Copy the entire project.
COPY . .

# Build both binaries statically.
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o bin/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o bin/worker ./cmd/worker

# ---------- Final stage ----------
FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /root/

# Copy compiled binaries from builder.
COPY --from=builder /app/bin/api .
COPY --from=builder /app/bin/worker .

# Copy web dashboard and migrations.
COPY --from=builder /app/web ./web
COPY --from=builder /app/migrations ./migrations

# API port.
EXPOSE 8080

# Default command (overridden in docker-compose for workers).
CMD ["./api"]