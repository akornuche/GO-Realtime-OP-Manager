package store

import (
	"context"
	"github.com/enterprise/task-queue/internal/domain"
)

// JobStore defines the interface for job persistence
// Implementations MUST ensure atomicity of operations
type JobStore interface {
	// Create persists a new job. Returns error if idempotency key already exists.
	// MUST be idempotent - duplicate idempotency keys should return the existing job.
	Create(ctx context.Context, job *domain.Job) error

	// FetchNext atomically claims the next available job for execution.
	// MUST use SELECT...FOR UPDATE or equivalent to prevent duplicate claims.
	// Returns nil, nil if no jobs available.
	FetchNext(ctx context.Context, workerID string) (*domain.Job, error)

	// UpdateStatus updates job status. MUST be atomic.
	UpdateStatus(ctx context.Context, jobID string, status domain.JobStatus) error

	// RecordFailure records a job failure and increments attempt counter.
	// MUST calculate next retry time using exponential backoff.
	RecordFailure(ctx context.Context, jobID string, err error) error

	// MarkCompleted marks a job as successfully completed
	MarkCompleted(ctx context.Context, jobID string, output any) error

	// GetByID retrieves a job by ID
	GetByID(ctx context.Context, jobID string) (*domain.Job, error)

	// List retrieves jobs with optional filtering and pagination
	List(ctx context.Context, filter *domain.JobFilter) ([]*domain.Job, error)

	// GetByIdempotencyKey retrieves a job by idempotency key
	GetByIdempotencyKey(ctx context.Context, key string) (*domain.Job, error)

	// ReleaseClaimed releases jobs that were claimed but not completed
	// Used during worker crashes or graceful shutdown
	ReleaseClaimed(ctx context.Context, workerID string) error

	// Close closes the store and releases resources
	Close() error

	// Health checks if the store is healthy and accessible
	Health(ctx context.Context) error
}
