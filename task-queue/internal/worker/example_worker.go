package worker

import (
	"context"
	"fmt"

	"github.com/enterprise/task-queue/internal/domain"
	"go.uber.org/zap"
)

// ExampleWorker is a sample worker implementation
// This demonstrates how to implement the Worker interface
type ExampleWorker struct {
	logger *zap.Logger
}

// NewExampleWorker creates a new example worker
func NewExampleWorker(logger *zap.Logger) *ExampleWorker {
	return &ExampleWorker{
		logger: logger,
	}
}

// Name returns the worker name
func (w *ExampleWorker) Name() string {
	return "example_worker"
}

// CanHandle checks if this worker can handle the job type
func (w *ExampleWorker) CanHandle(jobType string) bool {
	return jobType == "send_alert" || jobType == "process_event"
}

// Execute performs the job
func (w *ExampleWorker) Execute(ctx context.Context, job *domain.Job) error {
	w.logger.Info("executing example job",
		zap.String("job_id", job.ID),
		zap.String("job_type", job.JobType),
		zap.Any("payload", job.Payload))

	// Check for context cancellation
	select {
	case <-ctx.Done():
		return fmt.Errorf("job cancelled: %w", ctx.Err())
	default:
	}

	// Simulate work based on job type
	switch job.JobType {
	case "send_alert":
		return w.sendAlert(ctx, job)
	case "process_event":
		return w.processEvent(ctx, job)
	default:
		return fmt.Errorf("unknown job type: %s", job.JobType)
	}
}

func (w *ExampleWorker) sendAlert(ctx context.Context, job *domain.Job) error {
	// Extract event_id from payload
	eventID, ok := job.Payload["event_id"].(string)
	if !ok {
		return fmt.Errorf("missing event_id in payload")
	}

	w.logger.Info("sending alert",
		zap.String("event_id", eventID))

	// TODO: Implement actual alert sending logic
	// For now, this is idempotent and safe to retry

	return nil
}

func (w *ExampleWorker) processEvent(ctx context.Context, job *domain.Job) error {
	w.logger.Info("processing event",
		zap.Any("payload", job.Payload))

	// TODO: Implement actual event processing logic

	return nil
}
