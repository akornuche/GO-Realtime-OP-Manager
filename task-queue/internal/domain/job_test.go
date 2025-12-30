package domain

import (
	"testing"
	"time"
)

func TestJob_IsTerminal(t *testing.T) {
	tests := []struct {
		name   string
		status JobStatus
		want   bool
	}{
		{"completed is terminal", JobStatusCompleted, true},
		{"failed is terminal", JobStatusFailed, true},
		{"pending is not terminal", JobStatusPending, false},
		{"claimed is not terminal", JobStatusClaimed, false},
		{"running is not terminal", JobStatusRunning, false},
		{"retrying is not terminal", JobStatusRetrying, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := &Job{Status: tt.status}
			if got := job.IsTerminal(); got != tt.want {
				t.Errorf("Job.IsTerminal() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestJob_ShouldRetry(t *testing.T) {
	tests := []struct {
		name        string
		attempts    int
		maxAttempts int
		status      JobStatus
		want        bool
	}{
		{"should retry when attempts < max", 2, 3, JobStatusPending, true},
		{"should not retry when attempts >= max", 3, 3, JobStatusPending, false},
		{"should not retry when completed", 1, 3, JobStatusCompleted, false},
		{"should not retry when failed", 2, 3, JobStatusFailed, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := &Job{
				Attempts:    tt.attempts,
				MaxAttempts: tt.maxAttempts,
				Status:      tt.status,
			}
			if got := job.ShouldRetry(); got != tt.want {
				t.Errorf("Job.ShouldRetry() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestJob_NextRetryDelay(t *testing.T) {
	tests := []struct {
		name     string
		attempts int
		wantMin  time.Duration
		wantMax  time.Duration
	}{
		{"first retry", 0, 1 * time.Second, 1 * time.Second},
		{"second retry", 1, 2 * time.Second, 2 * time.Second},
		{"third retry", 2, 4 * time.Second, 4 * time.Second},
		{"many retries caps at 1 hour", 20, time.Hour, time.Hour},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := &Job{Attempts: tt.attempts}
			got := job.NextRetryDelay()
			if got < tt.wantMin || got > tt.wantMax {
				t.Errorf("Job.NextRetryDelay() = %v, want between %v and %v", got, tt.wantMin, tt.wantMax)
			}
		})
	}
}
