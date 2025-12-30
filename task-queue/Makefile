.PHONY: help build run test test-integration test-unit clean docker-build docker-up docker-down migrate fmt lint

help: ## Display this help message
	@echo "Available targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

build: ## Build the task queue binary
	@echo "Building task-queue..."
	go build -o bin/task-queue ./cmd/task-queue

run: ## Run the task queue service locally
	@echo "Running task-queue..."
	go run ./cmd/task-queue

test: ## Run all tests
	@echo "Running all tests..."
	go test ./... -v -race -cover

test-unit: ## Run unit tests only (skip integration tests)
	@echo "Running unit tests..."
	go test ./... -short -v -race -cover

test-integration: ## Run integration tests only
	@echo "Running integration tests..."
	go test ./internal/store/postgres -v -race

clean: ## Clean build artifacts
	@echo "Cleaning..."
	rm -rf bin/
	go clean

docker-build: ## Build Docker image
	@echo "Building Docker image..."
	docker build -t task-queue:latest .

docker-up: ## Start all services with Docker Compose
	@echo "Starting services..."
	docker-compose up --build -d
	@echo "Services started. API: http://localhost:8080, Metrics: http://localhost:9090"

docker-down: ## Stop all Docker Compose services
	@echo "Stopping services..."
	docker-compose down

docker-logs: ## View Docker Compose logs
	docker-compose logs -f task-queue

migrate: ## Run database migrations
	@echo "Running migrations..."
	psql $(DATABASE_URL) -f internal/store/postgres/migrations/001_create_jobs_table.sql

fmt: ## Format Go code
	@echo "Formatting code..."
	go fmt ./...

lint: ## Run linter
	@echo "Running linter..."
	golangci-lint run ./...

deps: ## Download dependencies
	@echo "Downloading dependencies..."
	go mod download
	go mod tidy

health: ## Check service health
	@echo "Checking service health..."
	@curl -s http://localhost:8080/health | jq .

metrics: ## View Prometheus metrics
	@echo "Fetching metrics..."
	@curl -s http://localhost:9090/metrics | grep task_queue

create-job: ## Create a test job (requires JOB_TYPE and PAYLOAD env vars)
	@echo "Creating test job..."
	@curl -X POST http://localhost:8080/jobs \
		-H "Content-Type: application/json" \
		-d '{"job_type":"$(JOB_TYPE)","payload":$(PAYLOAD),"idempotency_key":"test-$(shell date +%s)"}'

get-job: ## Get job status (requires JOB_ID env var)
	@echo "Getting job status..."
	@curl -s http://localhost:8080/jobs/$(JOB_ID) | jq .
