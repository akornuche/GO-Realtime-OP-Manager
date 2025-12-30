package worker

import (
	"context"
	"github.com/enterprise/task-queue/internal/domain"
)

// Worker defines the interface for job execution handlers
type Worker interface {
	// CanHandle returns true if this worker can process the given job type
	CanHandle(jobType string) bool

	// Execute performs the actual work for the job
	// MUST be idempotent - executing the same job multiple times should be safe
	// MUST respect context cancellation
	Execute(ctx context.Context, job *domain.Job) error

	// Name returns a unique identifier for this worker type
	Name() string
}

// Registry manages worker registration and lookup
type Registry interface {
	// Register adds a worker to the registry
	Register(worker Worker) error

	// GetWorker returns a worker capable of handling the given job type
	// Returns nil if no suitable worker found
	GetWorker(jobType string) Worker

	// ListWorkers returns all registered workers
	ListWorkers() []Worker
}
