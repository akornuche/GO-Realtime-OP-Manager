package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/enterprise/task-queue/internal/domain"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"go.uber.org/zap"
)

var (
	ErrJobNotFound      = errors.New("job not found")
	ErrDuplicateJob     = errors.New("job with idempotency key already exists")
	ErrNoJobsAvailable  = errors.New("no jobs available")
	ErrInvalidJobStatus = errors.New("invalid job status transition")
)

// PostgresStore implements JobStore using PostgreSQL
type PostgresStore struct {
	db     *sql.DB
	logger *zap.Logger
}

// NewPostgresStore creates a new PostgreSQL-backed job store
func NewPostgresStore(connString string, logger *zap.Logger) (*PostgresStore, error) {
	db, err := sql.Open("postgres", connString)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Configure connection pool for high throughput
	db.SetMaxOpenConns(50)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(time.Hour)
	db.SetConnMaxIdleTime(10 * time.Minute)

	// Verify connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	logger.Info("postgres store initialized", zap.String("status", "connected"))

	return &PostgresStore{
		db:     db,
		logger: logger,
	}, nil
}

// Create persists a new job with idempotency support
func (s *PostgresStore) Create(ctx context.Context, job *domain.Job) error {
	// Check for existing job with same idempotency key
	if job.IdempotencyKey != "" {
		existing, err := s.GetByIdempotencyKey(ctx, job.IdempotencyKey)
		if err == nil {
			s.logger.Info("job already exists for idempotency key",
				zap.String("job_id", existing.ID),
				zap.String("idempotency_key", job.IdempotencyKey))
			*job = *existing // Return existing job
			return nil
		}
		if err != nil && !errors.Is(err, ErrJobNotFound) {
			return fmt.Errorf("failed to check idempotency key: %w", err)
		}
	}

	// Generate ID if not provided
	if job.ID == "" {
		job.ID = uuid.New().String()
	}

	// Set defaults
	now := time.Now()
	job.CreatedAt = now
	job.UpdatedAt = now
	if job.Status == "" {
		job.Status = domain.JobStatusPending
	}
	if job.MaxAttempts == 0 {
		job.MaxAttempts = 3
	}
	if job.ScheduledFor.IsZero() {
		job.ScheduledFor = now
	}

	// Marshal JSON fields
	payloadJSON, err := json.Marshal(job.Payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	var metadataJSON []byte
	if len(job.Metadata) > 0 {
		metadataJSON, err = json.Marshal(job.Metadata)
		if err != nil {
			return fmt.Errorf("failed to marshal metadata: %w", err)
		}
	}

	query := `
		INSERT INTO jobs (
			id, job_type, payload, idempotency_key, status, priority,
			attempts, max_attempts, trace_id, created_at, updated_at,
			scheduled_for, metadata
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id
	`

	var returnedID string
	err = s.db.QueryRowContext(ctx, query,
		job.ID, job.JobType, payloadJSON, nullString(job.IdempotencyKey),
		job.Status, job.Priority, job.Attempts, job.MaxAttempts,
		nullString(job.TraceID), job.CreatedAt, job.UpdatedAt,
		job.ScheduledFor, metadataJSON,
	).Scan(&returnedID)

	if err != nil {
		if err == sql.ErrNoRows && job.IdempotencyKey != "" {
			// Conflict occurred, fetch existing job
			existing, fetchErr := s.GetByIdempotencyKey(ctx, job.IdempotencyKey)
			if fetchErr != nil {
				return fmt.Errorf("failed to fetch existing job: %w", fetchErr)
			}
			*job = *existing
			return nil
		}
		return fmt.Errorf("failed to insert job: %w", err)
	}

	s.logger.Info("job created",
		zap.String("job_id", job.ID),
		zap.String("job_type", job.JobType),
		zap.String("status", string(job.Status)))

	return nil
}

// FetchNext atomically claims the next available job
func (s *PostgresStore) FetchNext(ctx context.Context, workerID string) (*domain.Job, error) {
	// Use SELECT FOR UPDATE SKIP LOCKED for atomic claiming
	// This prevents multiple workers from claiming the same job
	query := `
		UPDATE jobs
		SET status = $1,
		    claimed_at = $2,
		    claimed_by = $3,
		    updated_at = $2
		WHERE id = (
			SELECT id
			FROM jobs
			WHERE status IN ('pending', 'retrying')
			  AND scheduled_for <= $2
			ORDER BY priority DESC, scheduled_for ASC, created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING id, job_type, payload, idempotency_key, status, priority,
		          attempts, max_attempts, last_error, trace_id, created_at,
		          updated_at, scheduled_for, claimed_at, completed_at, metadata
	`

	now := time.Now()
	var job domain.Job
	var payloadJSON, metadataJSON []byte
	var idempotencyKey, lastError, traceID sql.NullString
	var claimedAt, completedAt sql.NullTime

	err := s.db.QueryRowContext(ctx, query,
		domain.JobStatusClaimed, now, workerID,
	).Scan(
		&job.ID, &job.JobType, &payloadJSON, &idempotencyKey,
		&job.Status, &job.Priority, &job.Attempts, &job.MaxAttempts,
		&lastError, &traceID, &job.CreatedAt, &job.UpdatedAt,
		&job.ScheduledFor, &claimedAt, &completedAt, &metadataJSON,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil // No jobs available
		}
		return nil, fmt.Errorf("failed to fetch next job: %w", err)
	}

	// Unmarshal JSON fields
	if err := json.Unmarshal(payloadJSON, &job.Payload); err != nil {
		return nil, fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	if len(metadataJSON) > 0 {
		if err := json.Unmarshal(metadataJSON, &job.Metadata); err != nil {
			return nil, fmt.Errorf("failed to unmarshal metadata: %w", err)
		}
	}

	// Handle nullable fields
	job.IdempotencyKey = idempotencyKey.String
	job.LastError = lastError.String
	job.TraceID = traceID.String
	if claimedAt.Valid {
		job.ClaimedAt = &claimedAt.Time
	}
	if completedAt.Valid {
		job.CompletedAt = &completedAt.Time
	}

	s.logger.Info("job claimed",
		zap.String("job_id", job.ID),
		zap.String("job_type", job.JobType),
		zap.String("worker_id", workerID))

	return &job, nil
}

// UpdateStatus updates job status atomically
func (s *PostgresStore) UpdateStatus(ctx context.Context, jobID string, status domain.JobStatus) error {
	query := `
		UPDATE jobs
		SET status = $1, updated_at = $2
		WHERE id = $3
	`

	result, err := s.db.ExecContext(ctx, query, status, time.Now(), jobID)
	if err != nil {
		return fmt.Errorf("failed to update job status: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows == 0 {
		return ErrJobNotFound
	}

	s.logger.Debug("job status updated",
		zap.String("job_id", jobID),
		zap.String("status", string(status)))

	return nil
}

// RecordFailure records job failure with exponential backoff
func (s *PostgresStore) RecordFailure(ctx context.Context, jobID string, jobErr error) error {
	// Fetch current job to calculate retry
	job, err := s.GetByID(ctx, jobID)
	if err != nil {
		return fmt.Errorf("failed to get job: %w", err)
	}

	job.Attempts++
	job.LastError = jobErr.Error()

	var newStatus domain.JobStatus
	var scheduledFor time.Time

	if job.ShouldRetry() {
		newStatus = domain.JobStatusRetrying
		scheduledFor = time.Now().Add(job.NextRetryDelay())
	} else {
		newStatus = domain.JobStatusFailed
		scheduledFor = job.ScheduledFor // Keep original
	}

	query := `
		UPDATE jobs
		SET status = $1,
		    attempts = $2,
		    last_error = $3,
		    scheduled_for = $4,
		    updated_at = $5,
		    claimed_at = NULL,
		    claimed_by = NULL
		WHERE id = $6
	`

	now := time.Now()
	result, err := s.db.ExecContext(ctx, query,
		newStatus, job.Attempts, job.LastError, scheduledFor, now, jobID)

	if err != nil {
		return fmt.Errorf("failed to record failure: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows == 0 {
		return ErrJobNotFound
	}

	s.logger.Warn("job failed",
		zap.String("job_id", jobID),
		zap.Int("attempts", job.Attempts),
		zap.String("new_status", string(newStatus)),
		zap.Time("scheduled_for", scheduledFor),
		zap.Error(jobErr))

	return nil
}

// MarkCompleted marks a job as successfully completed
func (s *PostgresStore) MarkCompleted(ctx context.Context, jobID string, output any) error {
	now := time.Now()
	query := `
		UPDATE jobs
		SET status = $1,
		    completed_at = $2,
		    updated_at = $2,
		    last_error = NULL
		WHERE id = $3
	`

	result, err := s.db.ExecContext(ctx, query, domain.JobStatusCompleted, now, jobID)
	if err != nil {
		return fmt.Errorf("failed to mark job completed: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows == 0 {
		return ErrJobNotFound
	}

	s.logger.Info("job completed",
		zap.String("job_id", jobID))

	return nil
}

// GetByID retrieves a job by ID
func (s *PostgresStore) GetByID(ctx context.Context, jobID string) (*domain.Job, error) {
	query := `
		SELECT id, job_type, payload, idempotency_key, status, priority,
		       attempts, max_attempts, last_error, trace_id, created_at,
		       updated_at, scheduled_for, claimed_at, completed_at, metadata
		FROM jobs
		WHERE id = $1
	`

	var job domain.Job
	var payloadJSON, metadataJSON []byte
	var idempotencyKey, lastError, traceID sql.NullString
	var claimedAt, completedAt sql.NullTime

	err := s.db.QueryRowContext(ctx, query, jobID).Scan(
		&job.ID, &job.JobType, &payloadJSON, &idempotencyKey,
		&job.Status, &job.Priority, &job.Attempts, &job.MaxAttempts,
		&lastError, &traceID, &job.CreatedAt, &job.UpdatedAt,
		&job.ScheduledFor, &claimedAt, &completedAt, &metadataJSON,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrJobNotFound
		}
		return nil, fmt.Errorf("failed to get job: %w", err)
	}

	// Unmarshal JSON fields
	if err := json.Unmarshal(payloadJSON, &job.Payload); err != nil {
		return nil, fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	if len(metadataJSON) > 0 {
		if err := json.Unmarshal(metadataJSON, &job.Metadata); err != nil {
			return nil, fmt.Errorf("failed to unmarshal metadata: %w", err)
		}
	}

	job.IdempotencyKey = idempotencyKey.String
	job.LastError = lastError.String
	job.TraceID = traceID.String
	if claimedAt.Valid {
		job.ClaimedAt = &claimedAt.Time
	}
	if completedAt.Valid {
		job.CompletedAt = &completedAt.Time
	}

	return &job, nil
}

// List retrieves jobs with optional filtering and pagination
func (s *PostgresStore) List(ctx context.Context, filter *domain.JobFilter) ([]*domain.Job, error) {
	query := `
		SELECT id, job_type, payload, idempotency_key, status, priority,
		       attempts, max_attempts, last_error, trace_id, created_at,
		       updated_at, scheduled_for, claimed_at, completed_at, metadata
		FROM jobs
		WHERE 1=1
	`
	args := []interface{}{}
	argCount := 0

	// Add filters
	if filter.Status != nil {
		argCount++
		query += fmt.Sprintf(" AND status = $%d", argCount)
		args = append(args, *filter.Status)
	}

	if filter.JobType != nil {
		argCount++
		query += fmt.Sprintf(" AND job_type = $%d", argCount)
		args = append(args, *filter.JobType)
	}

	// Add ordering (most recent first)
	query += " ORDER BY created_at DESC"

	// Add pagination
	if filter.Limit > 0 {
		argCount++
		query += fmt.Sprintf(" LIMIT $%d", argCount)
		args = append(args, filter.Limit)
	} else {
		// Default limit to prevent huge result sets
		query += " LIMIT 100"
	}

	if filter.Offset > 0 {
		argCount++
		query += fmt.Sprintf(" OFFSET $%d", argCount)
		args = append(args, filter.Offset)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*domain.Job
	for rows.Next() {
		var job domain.Job
		var payloadJSON, metadataJSON []byte
		var idempotencyKey, lastError, traceID sql.NullString
		var claimedAt, completedAt sql.NullTime

		err := rows.Scan(
			&job.ID, &job.JobType, &payloadJSON, &idempotencyKey,
			&job.Status, &job.Priority, &job.Attempts, &job.MaxAttempts,
			&lastError, &traceID, &job.CreatedAt, &job.UpdatedAt,
			&job.ScheduledFor, &claimedAt, &completedAt, &metadataJSON,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan job: %w", err)
		}

		// Unmarshal JSON fields
		if err := json.Unmarshal(payloadJSON, &job.Payload); err != nil {
			return nil, fmt.Errorf("failed to unmarshal payload: %w", err)
		}

		if len(metadataJSON) > 0 {
			if err := json.Unmarshal(metadataJSON, &job.Metadata); err != nil {
				return nil, fmt.Errorf("failed to unmarshal metadata: %w", err)
			}
		}

		job.IdempotencyKey = idempotencyKey.String
		job.LastError = lastError.String
		job.TraceID = traceID.String
		if claimedAt.Valid {
			job.ClaimedAt = &claimedAt.Time
		}
		if completedAt.Valid {
			job.CompletedAt = &completedAt.Time
		}

		jobs = append(jobs, &job)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating jobs: %w", err)
	}

	return jobs, nil
}

// GetByIdempotencyKey retrieves a job by idempotency key
func (s *PostgresStore) GetByIdempotencyKey(ctx context.Context, key string) (*domain.Job, error) {
	query := `
		SELECT id, job_type, payload, idempotency_key, status, priority,
		       attempts, max_attempts, last_error, trace_id, created_at,
		       updated_at, scheduled_for, claimed_at, completed_at, metadata
		FROM jobs
		WHERE idempotency_key = $1
	`

	var job domain.Job
	var payloadJSON, metadataJSON []byte
	var idempotencyKey, lastError, traceID sql.NullString
	var claimedAt, completedAt sql.NullTime

	err := s.db.QueryRowContext(ctx, query, key).Scan(
		&job.ID, &job.JobType, &payloadJSON, &idempotencyKey,
		&job.Status, &job.Priority, &job.Attempts, &job.MaxAttempts,
		&lastError, &traceID, &job.CreatedAt, &job.UpdatedAt,
		&job.ScheduledFor, &claimedAt, &completedAt, &metadataJSON,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrJobNotFound
		}
		return nil, fmt.Errorf("failed to get job: %w", err)
	}

	if err := json.Unmarshal(payloadJSON, &job.Payload); err != nil {
		return nil, fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	if len(metadataJSON) > 0 {
		if err := json.Unmarshal(metadataJSON, &job.Metadata); err != nil {
			return nil, fmt.Errorf("failed to unmarshal metadata: %w", err)
		}
	}

	job.IdempotencyKey = idempotencyKey.String
	job.LastError = lastError.String
	job.TraceID = traceID.String
	if claimedAt.Valid {
		job.ClaimedAt = &claimedAt.Time
	}
	if completedAt.Valid {
		job.CompletedAt = &completedAt.Time
	}

	return &job, nil
}

// ReleaseClaimed releases all jobs claimed by a specific worker
func (s *PostgresStore) ReleaseClaimed(ctx context.Context, workerID string) error {
	query := `
		UPDATE jobs
		SET status = 'pending',
		    claimed_at = NULL,
		    claimed_by = NULL,
		    updated_at = $1
		WHERE claimed_by = $2
		  AND status IN ('claimed', 'running')
	`

	result, err := s.db.ExecContext(ctx, query, time.Now(), workerID)
	if err != nil {
		return fmt.Errorf("failed to release claimed jobs: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows > 0 {
		s.logger.Info("released claimed jobs",
			zap.String("worker_id", workerID),
			zap.Int64("count", rows))
	}

	return nil
}

// Health checks database connectivity
func (s *PostgresStore) Health(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// Close closes the database connection
func (s *PostgresStore) Close() error {
	s.logger.Info("closing postgres store")
	return s.db.Close()
}

// Helper function to handle nullable strings
func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: s, Valid: true}
}
