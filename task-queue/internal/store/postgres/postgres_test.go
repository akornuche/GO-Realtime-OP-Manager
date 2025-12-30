package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/enterprise/task-queue/internal/domain"
	"go.uber.org/zap"
)

// Note: These are integration tests that require a running PostgreSQL instance
// They should be run with the -integration flag

func setupTestStore(t *testing.T) *PostgresStore {
	// Skip if not running integration tests
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	connString := "postgres://taskqueue:taskqueue_password@localhost:5432/taskqueue_test?sslmode=disable"
	logger := zap.NewNop()

	store, err := NewPostgresStore(connString, logger)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	// Clean up jobs table
	_, err = store.db.Exec("DELETE FROM jobs")
	if err != nil {
		t.Fatalf("failed to clean jobs table: %v", err)
	}

	return store
}

func TestPostgresStore_Create(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	ctx := context.Background()

	t.Run("creates job successfully", func(t *testing.T) {
		job := &domain.Job{
			JobType: "test_job",
			Payload: map[string]any{"key": "value"},
			Status:  domain.JobStatusPending,
		}

		err := store.Create(ctx, job)
		if err != nil {
			t.Fatalf("failed to create job: %v", err)
		}

		if job.ID == "" {
			t.Error("expected job ID to be generated")
		}

		// Verify job was created
		retrieved, err := store.GetByID(ctx, job.ID)
		if err != nil {
			t.Fatalf("failed to retrieve job: %v", err)
		}

		if retrieved.JobType != job.JobType {
			t.Errorf("expected job type %s, got %s", job.JobType, retrieved.JobType)
		}
	})

	t.Run("respects idempotency key", func(t *testing.T) {
		job1 := &domain.Job{
			JobType:        "test_job",
			Payload:        map[string]any{"key": "value"},
			IdempotencyKey: "unique-key-123",
		}

		err := store.Create(ctx, job1)
		if err != nil {
			t.Fatalf("failed to create first job: %v", err)
		}

		job2 := &domain.Job{
			JobType:        "test_job",
			Payload:        map[string]any{"different": "payload"},
			IdempotencyKey: "unique-key-123",
		}

		err = store.Create(ctx, job2)
		if err != nil {
			t.Fatalf("failed to create second job: %v", err)
		}

		// Should return the existing job
		if job2.ID != job1.ID {
			t.Errorf("expected idempotent create to return same job ID")
		}
	})
}

func TestPostgresStore_FetchNext(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	ctx := context.Background()

	t.Run("fetches pending job", func(t *testing.T) {
		// Create a pending job
		job := &domain.Job{
			JobType: "test_job",
			Payload: map[string]any{"key": "value"},
			Status:  domain.JobStatusPending,
		}
		err := store.Create(ctx, job)
		if err != nil {
			t.Fatalf("failed to create job: %v", err)
		}

		// Fetch next job
		fetched, err := store.FetchNext(ctx, "worker-1")
		if err != nil {
			t.Fatalf("failed to fetch next job: %v", err)
		}

		if fetched == nil {
			t.Fatal("expected job to be fetched")
		}

		if fetched.Status != domain.JobStatusClaimed {
			t.Errorf("expected status claimed, got %s", fetched.Status)
		}

		if fetched.ClaimedAt == nil {
			t.Error("expected claimed_at to be set")
		}
	})

	t.Run("returns nil when no jobs available", func(t *testing.T) {
		fetched, err := store.FetchNext(ctx, "worker-2")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if fetched != nil {
			t.Error("expected nil, got job")
		}
	})
}

func TestPostgresStore_RecordFailure(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	ctx := context.Background()

	t.Run("records failure and schedules retry", func(t *testing.T) {
		job := &domain.Job{
			JobType:     "test_job",
			Payload:     map[string]any{"key": "value"},
			Status:      domain.JobStatusRunning,
			MaxAttempts: 3,
		}
		err := store.Create(ctx, job)
		if err != nil {
			t.Fatalf("failed to create job: %v", err)
		}

		// Record failure
		err = store.RecordFailure(ctx, job.ID, errors.New("test error"))
		if err != nil {
			t.Fatalf("failed to record failure: %v", err)
		}

		// Verify job status
		updated, err := store.GetByID(ctx, job.ID)
		if err != nil {
			t.Fatalf("failed to get job: %v", err)
		}

		if updated.Status != domain.JobStatusRetrying {
			t.Errorf("expected status retrying, got %s", updated.Status)
		}

		if updated.Attempts != 1 {
			t.Errorf("expected attempts 1, got %d", updated.Attempts)
		}

		if updated.LastError == "" {
			t.Error("expected last_error to be set")
		}
	})

	t.Run("marks as failed after max attempts", func(t *testing.T) {
		job := &domain.Job{
			JobType:     "test_job",
			Payload:     map[string]any{"key": "value"},
			Status:      domain.JobStatusRunning,
			Attempts:    2,
			MaxAttempts: 3,
		}
		err := store.Create(ctx, job)
		if err != nil {
			t.Fatalf("failed to create job: %v", err)
		}

		// Record failure (this is the 3rd attempt)
		err = store.RecordFailure(ctx, job.ID, errors.New("test error"))
		if err != nil {
			t.Fatalf("failed to record failure: %v", err)
		}

		// Verify job status
		updated, err := store.GetByID(ctx, job.ID)
		if err != nil {
			t.Fatalf("failed to get job: %v", err)
		}

		if updated.Status != domain.JobStatusFailed {
			t.Errorf("expected status failed, got %s", updated.Status)
		}
	})
}

func TestPostgresStore_MarkCompleted(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	ctx := context.Background()

	job := &domain.Job{
		JobType: "test_job",
		Payload: map[string]any{"key": "value"},
		Status:  domain.JobStatusRunning,
	}
	err := store.Create(ctx, job)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	err = store.MarkCompleted(ctx, job.ID, nil)
	if err != nil {
		t.Fatalf("failed to mark completed: %v", err)
	}

	updated, err := store.GetByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("failed to get job: %v", err)
	}

	if updated.Status != domain.JobStatusCompleted {
		t.Errorf("expected status completed, got %s", updated.Status)
	}

	if updated.CompletedAt == nil {
		t.Error("expected completed_at to be set")
	}
}
