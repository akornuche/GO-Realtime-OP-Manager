package domain

import (
	"time"
)

// JobStatus represents the lifecycle state of a job
type JobStatus string

const (
	JobStatusPending   JobStatus = "pending"
	JobStatusClaimed   JobStatus = "claimed"
	JobStatusRunning   JobStatus = "running"
	JobStatusCompleted JobStatus = "completed"
	JobStatusFailed    JobStatus = "failed"
	JobStatusRetrying  JobStatus = "retrying"
)

// Job represents a unit of work to be executed asynchronously
type Job struct {
	ID             string            `json:"id"`
	JobType        string            `json:"job_type"`
	Payload        map[string]any    `json:"payload"`
	IdempotencyKey string            `json:"idempotency_key,omitempty"`
	Status         JobStatus         `json:"status"`
	Priority       int               `json:"priority"` // Higher = more important
	Attempts       int               `json:"attempts"`
	MaxAttempts    int               `json:"max_attempts"`
	LastError      string            `json:"last_error,omitempty"`
	TraceID        string            `json:"trace_id,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
	ScheduledFor   time.Time         `json:"scheduled_for"` // For delayed execution
	ClaimedAt      *time.Time        `json:"claimed_at,omitempty"`
	CompletedAt    *time.Time        `json:"completed_at,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}

// JobSubmission represents the request to create a new job
type JobSubmission struct {
	JobType        string            `json:"job_type"`
	Payload        map[string]any    `json:"payload"`
	IdempotencyKey string            `json:"idempotency_key,omitempty"`
	Priority       int               `json:"priority,omitempty"`
	DelaySeconds   int               `json:"delay_seconds,omitempty"`
	MaxAttempts    int               `json:"max_attempts,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}

// JobFilter represents filtering and pagination options for job listing
type JobFilter struct {
	Status   *JobStatus `json:"status,omitempty"`
	JobType  *string    `json:"job_type,omitempty"`
	Limit    int        `json:"limit,omitempty"`
	Offset   int        `json:"offset,omitempty"`
}

// JobResult represents the outcome of job execution
type JobResult struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
	Output  any    `json:"output,omitempty"`
}

// IsTerminal returns true if the job is in a terminal state
func (j *Job) IsTerminal() bool {
	return j.Status == JobStatusCompleted || j.Status == JobStatusFailed
}

// ShouldRetry determines if a failed job should be retried
func (j *Job) ShouldRetry() bool {
	return j.Attempts < j.MaxAttempts && !j.IsTerminal()
}

// NextRetryDelay calculates exponential backoff delay
func (j *Job) NextRetryDelay() time.Duration {
	// Exponential backoff: 2^attempts seconds, max 1 hour
	baseDelay := time.Second * time.Duration(1<<uint(j.Attempts))
	maxDelay := time.Hour
	if baseDelay > maxDelay {
		return maxDelay
	}
	return baseDelay
}
