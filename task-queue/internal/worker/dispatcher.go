package worker

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/enterprise/task-queue/internal/domain"
	"github.com/enterprise/task-queue/internal/store"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// DispatcherConfig defines configuration for the dispatcher
type DispatcherConfig struct {
	// WorkerCount is the number of concurrent workers
	WorkerCount int

	// PollInterval is how often to poll for new jobs
	PollInterval time.Duration

	// JobTimeout is the maximum time a job can run
	JobTimeout time.Duration

	// ShutdownTimeout is the maximum time to wait for graceful shutdown
	ShutdownTimeout time.Duration
}

// DefaultConfig returns sensible defaults
func DefaultConfig() DispatcherConfig {
	return DispatcherConfig{
		WorkerCount:     10,
		PollInterval:    1 * time.Second,
		JobTimeout:      5 * time.Minute,
		ShutdownTimeout: 30 * time.Second,
	}
}

// Dispatcher manages job execution with bounded concurrency
type Dispatcher struct {
	config   DispatcherConfig
	store    store.JobStore
	registry Registry
	workerID string
	logger   *zap.Logger

	// Concurrency control
	jobQueue     chan *domain.Job // Bounded channel for backpressure
	stopCh       chan struct{}
	shutdownCh   chan struct{}
	workersWg    sync.WaitGroup
	fetcherWg    sync.WaitGroup
	inflightJobs sync.WaitGroup
}

// NewDispatcher creates a new job dispatcher
func NewDispatcher(
	config DispatcherConfig,
	store store.JobStore,
	registry Registry,
	logger *zap.Logger,
) *Dispatcher {
	return &Dispatcher{
		config:     config,
		store:      store,
		registry:   registry,
		workerID:   fmt.Sprintf("worker-%s", uuid.New().String()[:8]),
		logger:     logger,
		jobQueue:   make(chan *domain.Job, config.WorkerCount*2), // Bounded channel
		stopCh:     make(chan struct{}),
		shutdownCh: make(chan struct{}),
	}
}

// Start begins the dispatcher
func (d *Dispatcher) Start(ctx context.Context) error {
	d.logger.Info("starting dispatcher",
		zap.String("worker_id", d.workerID),
		zap.Int("worker_count", d.config.WorkerCount),
		zap.Duration("poll_interval", d.config.PollInterval))

	// Start worker pool
	for i := 0; i < d.config.WorkerCount; i++ {
		d.workersWg.Add(1)
		go d.runWorker(ctx, i)
	}

	// Start job fetcher
	d.fetcherWg.Add(1)
	go d.runFetcher(ctx)

	d.logger.Info("dispatcher started successfully")
	return nil
}

// Shutdown gracefully stops the dispatcher
func (d *Dispatcher) Shutdown(ctx context.Context) error {
	d.logger.Info("initiating graceful shutdown",
		zap.String("worker_id", d.workerID),
		zap.Duration("timeout", d.config.ShutdownTimeout))

	// Signal shutdown
	close(d.stopCh)

	// Create timeout context
	shutdownCtx, cancel := context.WithTimeout(ctx, d.config.ShutdownTimeout)
	defer cancel()

	// Wait for fetcher to stop (will drain jobQueue)
	fetcherDone := make(chan struct{})
	go func() {
		d.fetcherWg.Wait()
		close(fetcherDone)
	}()

	select {
	case <-fetcherDone:
		d.logger.Info("job fetcher stopped")
	case <-shutdownCtx.Done():
		d.logger.Warn("job fetcher shutdown timeout")
	}

	// Close job queue (workers will finish current jobs)
	close(d.jobQueue)

	// Wait for workers to finish
	workersDone := make(chan struct{})
	go func() {
		d.workersWg.Wait()
		close(workersDone)
	}()

	select {
	case <-workersDone:
		d.logger.Info("all workers stopped")
	case <-shutdownCtx.Done():
		d.logger.Warn("worker shutdown timeout")
	}

	// Wait for inflight jobs
	inflightDone := make(chan struct{})
	go func() {
		d.inflightJobs.Wait()
		close(inflightDone)
	}()

	select {
	case <-inflightDone:
		d.logger.Info("all inflight jobs completed")
	case <-shutdownCtx.Done():
		d.logger.Warn("inflight jobs timeout")
	}

	// Release any claimed jobs back to the queue
	if err := d.store.ReleaseClaimed(context.Background(), d.workerID); err != nil {
		d.logger.Error("failed to release claimed jobs", zap.Error(err))
	}

	close(d.shutdownCh)
	d.logger.Info("dispatcher shutdown complete")
	return nil
}

// runFetcher continuously fetches jobs and sends them to workers
func (d *Dispatcher) runFetcher(ctx context.Context) {
	defer d.fetcherWg.Done()

	ticker := time.NewTicker(d.config.PollInterval)
	defer ticker.Stop()

	d.logger.Info("job fetcher started")

	for {
		select {
		case <-d.stopCh:
			d.logger.Info("job fetcher stopping")
			return

		case <-ctx.Done():
			d.logger.Info("job fetcher context cancelled")
			return

		case <-ticker.C:
			d.fetchAndEnqueue(ctx)
		}
	}
}

// fetchAndEnqueue fetches jobs and enqueues them for processing
func (d *Dispatcher) fetchAndEnqueue(ctx context.Context) {
	// Fetch jobs until queue is full or no more jobs available
	for {
		select {
		case <-d.stopCh:
			return
		default:
		}

		// Check if queue has capacity (non-blocking)
		if len(d.jobQueue) >= cap(d.jobQueue) {
			d.logger.Debug("job queue full, waiting")
			return
		}

		// Fetch next job
		job, err := d.store.FetchNext(ctx, d.workerID)
		if err != nil {
			d.logger.Error("failed to fetch job", zap.Error(err))
			return
		}

		if job == nil {
			// No jobs available
			return
		}

		// Enqueue job (blocking if queue is full)
		select {
		case d.jobQueue <- job:
			d.logger.Debug("job enqueued",
				zap.String("job_id", job.ID),
				zap.String("job_type", job.JobType))
		case <-d.stopCh:
			// Shutdown initiated, release the job
			d.logger.Info("releasing job due to shutdown",
				zap.String("job_id", job.ID))
			_ = d.store.UpdateStatus(ctx, job.ID, domain.JobStatusPending)
			return
		case <-ctx.Done():
			return
		}
	}
}

// runWorker processes jobs from the queue
func (d *Dispatcher) runWorker(ctx context.Context, workerNum int) {
	defer d.workersWg.Done()

	logger := d.logger.With(zap.Int("worker_num", workerNum))
	logger.Info("worker started")

	for job := range d.jobQueue {
		d.inflightJobs.Add(1)
		d.executeJob(ctx, job, logger)
		d.inflightJobs.Done()
	}

	logger.Info("worker stopped")
}

// executeJob executes a single job
func (d *Dispatcher) executeJob(ctx context.Context, job *domain.Job, logger *zap.Logger) {
	logger = logger.With(
		zap.String("job_id", job.ID),
		zap.String("job_type", job.JobType),
		zap.String("trace_id", job.TraceID))

	logger.Info("executing job")

	// Find worker for job type
	worker := d.registry.GetWorker(job.JobType)
	if worker == nil {
		logger.Error("no worker found for job type")
		err := d.store.RecordFailure(ctx, job.ID, fmt.Errorf("no worker registered for job type: %s", job.JobType))
		if err != nil {
			logger.Error("failed to record failure", zap.Error(err))
		}
		return
	}

	// Update status to running
	if err := d.store.UpdateStatus(ctx, job.ID, domain.JobStatusRunning); err != nil {
		logger.Error("failed to update job status to running", zap.Error(err))
		return
	}

	// Create timeout context for job execution
	jobCtx, cancel := context.WithTimeout(ctx, d.config.JobTimeout)
	defer cancel()

	// Execute job
	startTime := time.Now()
	err := worker.Execute(jobCtx, job)
	duration := time.Since(startTime)

	if err != nil {
		logger.Error("job execution failed",
			zap.Error(err),
			zap.Duration("duration", duration))

		// Record failure
		if recordErr := d.store.RecordFailure(ctx, job.ID, err); recordErr != nil {
			logger.Error("failed to record job failure", zap.Error(recordErr))
		}
		return
	}

	// Mark as completed
	if err := d.store.MarkCompleted(ctx, job.ID, nil); err != nil {
		logger.Error("failed to mark job as completed", zap.Error(err))
		return
	}

	logger.Info("job completed successfully",
		zap.Duration("duration", duration))
}

// WaitForShutdown blocks until shutdown is complete
func (d *Dispatcher) WaitForShutdown() {
	<-d.shutdownCh
}
