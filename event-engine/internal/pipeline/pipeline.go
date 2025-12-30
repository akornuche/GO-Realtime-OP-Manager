package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/enterprise/event-engine/internal/domain"
	"github.com/enterprise/event-engine/internal/publisher"
	"github.com/enterprise/event-engine/internal/rules"
	"github.com/enterprise/event-engine/internal/taskqueue"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Config defines pipeline configuration
type Config struct {
	// Channel buffer sizes for backpressure
	IngestBufferSize     int
	ValidationBufferSize int
	EnrichmentBufferSize int
	RuleBufferSize       int
	PublishBufferSize    int

	// Worker counts per stage
	ValidationWorkers int
	EnrichmentWorkers int
	RuleWorkers       int
	PublishWorkers    int

	// Timeouts
	ProcessingTimeout time.Duration
	ShutdownTimeout   time.Duration
}

// DefaultConfig returns sensible defaults
func DefaultConfig() Config {
	return Config{
		IngestBufferSize:     1000,
		ValidationBufferSize: 500,
		EnrichmentBufferSize: 500,
		RuleBufferSize:       500,
		PublishBufferSize:    500,

		ValidationWorkers: 5,
		EnrichmentWorkers: 5,
		RuleWorkers:       10,
		PublishWorkers:    5,

		ProcessingTimeout: 30 * time.Second,
		ShutdownTimeout:   30 * time.Second,
	}
}

// Pipeline processes events through multiple stages with bounded concurrency
type Pipeline struct {
	config     Config
	ruleEngine rules.Engine
	taskQueue  *taskqueue.Client
	publisher  publisher.Publisher
	logger     *zap.Logger

	// Stage channels (all bounded)
	ingestCh     chan *domain.Event
	validationCh chan *domain.Event
	enrichmentCh chan *domain.Event
	ruleCh       chan *domain.Event
	publishCh    chan *publishTask

	// Concurrency control
	wg        sync.WaitGroup
	stopCh    chan struct{}
	stoppedCh chan struct{}
}

type publishTask struct {
	event  *domain.Event
	result *domain.ProcessingResult
}

// NewPipeline creates a new event processing pipeline
func NewPipeline(
	config Config,
	ruleEngine rules.Engine,
	taskQueue *taskqueue.Client,
	publisher publisher.Publisher,
	logger *zap.Logger,
) *Pipeline {
	return &Pipeline{
		config:     config,
		ruleEngine: ruleEngine,
		taskQueue:  taskQueue,
		publisher:  publisher,
		logger:     logger,

		ingestCh:     make(chan *domain.Event, config.IngestBufferSize),
		validationCh: make(chan *domain.Event, config.ValidationBufferSize),
		enrichmentCh: make(chan *domain.Event, config.EnrichmentBufferSize),
		ruleCh:       make(chan *domain.Event, config.RuleBufferSize),
		publishCh:    make(chan *publishTask, config.PublishBufferSize),

		stopCh:    make(chan struct{}),
		stoppedCh: make(chan struct{}),
	}
}

// Start begins the pipeline
func (p *Pipeline) Start(ctx context.Context) error {
	p.logger.Info("starting event processing pipeline",
		zap.Int("validation_workers", p.config.ValidationWorkers),
		zap.Int("enrichment_workers", p.config.EnrichmentWorkers),
		zap.Int("rule_workers", p.config.RuleWorkers),
		zap.Int("publish_workers", p.config.PublishWorkers))

	// Start validation stage
	for i := 0; i < p.config.ValidationWorkers; i++ {
		p.wg.Add(1)
		go p.validationWorker(ctx, i)
	}

	// Start enrichment stage
	for i := 0; i < p.config.EnrichmentWorkers; i++ {
		p.wg.Add(1)
		go p.enrichmentWorker(ctx, i)
	}

	// Start rule evaluation stage
	for i := 0; i < p.config.RuleWorkers; i++ {
		p.wg.Add(1)
		go p.ruleWorker(ctx, i)
	}

	// Start publish stage
	for i := 0; i < p.config.PublishWorkers; i++ {
		p.wg.Add(1)
		go p.publishWorker(ctx, i)
	}

	p.logger.Info("event processing pipeline started")
	return nil
}

// Ingest adds an event to the pipeline
func (p *Pipeline) Ingest(ctx context.Context, submission *domain.EventSubmission) (*domain.Event, error) {
	// Validate submission
	if err := submission.Validate(); err != nil {
		return nil, err
	}

	// Create event
	event := &domain.Event{
		EventID:     uuid.New().String(),
		EventType:   submission.EventType,
		Timestamp:   time.Now(),
		Source:      submission.Source,
		TraceID:     submission.TraceID,
		Payload:     submission.Payload,
		Enrichments: make(map[string]any),
		ReceivedAt:  time.Now(),
	}

	if event.Source == "" {
		event.Source = "api"
	}

	if event.TraceID == "" {
		event.TraceID = event.EventID
	}

	// Send to validation stage (with backpressure)
	select {
	case p.validationCh <- event:
		p.logger.Debug("event ingested",
			zap.String("event_id", event.EventID),
			zap.String("event_type", event.EventType))
		return event, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return nil, fmt.Errorf("pipeline backpressure: validation queue full")
	}
}

// validationWorker validates events
func (p *Pipeline) validationWorker(ctx context.Context, workerID int) {
	defer p.wg.Done()

	logger := p.logger.With(zap.Int("worker_id", workerID), zap.String("stage", "validation"))
	logger.Info("validation worker started")

	for {
		select {
		case event := <-p.validationCh:
			p.validateEvent(ctx, event, logger)
		case <-p.stopCh:
			logger.Info("validation worker stopping")
			return
		case <-ctx.Done():
			return
		}
	}
}

// validateEvent validates an event
func (p *Pipeline) validateEvent(ctx context.Context, event *domain.Event, logger *zap.Logger) {
	// Basic validation
	if event.EventType == "" || event.Payload == nil {
		logger.Error("invalid event",
			zap.String("event_id", event.EventID))
		return
	}

	// Send to enrichment stage
	select {
	case p.enrichmentCh <- event:
		logger.Debug("event validated", zap.String("event_id", event.EventID))
	case <-p.stopCh:
		return
	case <-ctx.Done():
		return
	}
}

// enrichmentWorker enriches events with additional data
func (p *Pipeline) enrichmentWorker(ctx context.Context, workerID int) {
	defer p.wg.Done()

	logger := p.logger.With(zap.Int("worker_id", workerID), zap.String("stage", "enrichment"))
	logger.Info("enrichment worker started")

	for {
		select {
		case event := <-p.enrichmentCh:
			p.enrichEvent(ctx, event, logger)
		case <-p.stopCh:
			logger.Info("enrichment worker stopping")
			return
		case <-ctx.Done():
			return
		}
	}
}

// enrichEvent adds enrichment data to events
func (p *Pipeline) enrichEvent(ctx context.Context, event *domain.Event, logger *zap.Logger) {
	// Add enrichment metadata
	event.Enrichments["processed_by"] = "event-engine"
	event.Enrichments["pipeline_version"] = "1.0.0"
	event.Enrichments["enriched_at"] = time.Now()

	// In production, this would call external services for:
	// - User profile lookup
	// - Geolocation
	// - Risk scoring
	// - Historical analysis

	// Send to rule evaluation stage
	select {
	case p.ruleCh <- event:
		logger.Debug("event enriched", zap.String("event_id", event.EventID))
	case <-p.stopCh:
		return
	case <-ctx.Done():
		return
	}
}

// ruleWorker evaluates rules against events
func (p *Pipeline) ruleWorker(ctx context.Context, workerID int) {
	defer p.wg.Done()

	logger := p.logger.With(zap.Int("worker_id", workerID), zap.String("stage", "rule_evaluation"))
	logger.Info("rule worker started")

	for {
		select {
		case event := <-p.ruleCh:
			p.evaluateRules(ctx, event, logger)
		case <-p.stopCh:
			logger.Info("rule worker stopping")
			return
		case <-ctx.Done():
			return
		}
	}
}

// evaluateRules runs rule engine and creates jobs for triggered rules
func (p *Pipeline) evaluateRules(ctx context.Context, event *domain.Event, logger *zap.Logger) {
	startTime := time.Now()

	// Evaluate all rules
	ruleResults, err := p.ruleEngine.Evaluate(ctx, event)
	if err != nil {
		logger.Error("rule evaluation failed",
			zap.String("event_id", event.EventID),
			zap.Error(err))
		return
	}

	// Create jobs for triggered rules
	jobsCreated := make([]string, 0)
	for _, result := range ruleResults {
		if result.Triggered {
			jobID, err := p.createJob(ctx, event, &result, logger)
			if err != nil {
				logger.Error("failed to create job",
					zap.String("event_id", event.EventID),
					zap.String("rule", result.RuleName),
					zap.Error(err))
			} else if jobID != "" {
				jobsCreated = append(jobsCreated, jobID)
			}
		}
	}

	event.ProcessedAt = time.Now()

	// Create processing result
	processingResult := &domain.ProcessingResult{
		Event:        event,
		RuleResults:  ruleResults,
		JobsCreated:  jobsCreated,
		ProcessingMS: time.Since(startTime).Milliseconds(),
	}

	// Send to publish stage
	select {
	case p.publishCh <- &publishTask{event: event, result: processingResult}:
		logger.Debug("rules evaluated",
			zap.String("event_id", event.EventID),
			zap.Int("rules_triggered", len(jobsCreated)))
	case <-p.stopCh:
		return
	case <-ctx.Done():
		return
	}
}

// createJob submits a job to the task queue
func (p *Pipeline) createJob(ctx context.Context, event *domain.Event, result *domain.RuleResult, logger *zap.Logger) (string, error) {
	submission := &taskqueue.JobSubmission{
		JobType: "send_alert",
		Payload: map[string]any{
			"event_id":   event.EventID,
			"event_type": event.EventType,
			"rule":       result.RuleName,
			"severity":   result.Severity,
			"reason":     result.Reason,
			"metadata":   result.Metadata,
		},
		IdempotencyKey: fmt.Sprintf("alert_%s_%s", event.EventID, result.RuleName),
		Priority:       p.getPriority(result.Severity),
		MaxAttempts:    3,
		Metadata: map[string]string{
			"event_id":   event.EventID,
			"rule":       result.RuleName,
			"created_by": "event-engine",
		},
	}

	// Add trace ID to context
	ctx = context.WithValue(ctx, "trace_id", event.TraceID)

	job, err := p.taskQueue.SubmitJob(ctx, submission)
	if err != nil {
		return "", err
	}

	logger.Info("job created for rule",
		zap.String("job_id", job.ID),
		zap.String("event_id", event.EventID),
		zap.String("rule", result.RuleName),
		zap.String("severity", result.Severity))

	return job.ID, nil
}

// getPriority converts severity to priority
func (p *Pipeline) getPriority(severity string) int {
	switch severity {
	case "critical":
		return 100
	case "high":
		return 75
	case "medium":
		return 50
	case "low":
		return 25
	default:
		return 10
	}
}

// publishWorker publishes events to external systems
func (p *Pipeline) publishWorker(ctx context.Context, workerID int) {
	defer p.wg.Done()

	logger := p.logger.With(zap.Int("worker_id", workerID), zap.String("stage", "publish"))
	logger.Info("publish worker started")

	for {
		select {
		case task := <-p.publishCh:
			p.publishEvent(ctx, task, logger)
		case <-p.stopCh:
			logger.Info("publish worker stopping")
			return
		case <-ctx.Done():
			return
		}
	}
}

// publishEvent publishes processed events
func (p *Pipeline) publishEvent(ctx context.Context, task *publishTask, logger *zap.Logger) {
	// Publish to appropriate topics based on triggered rules
	for _, result := range task.result.RuleResults {
		if result.Triggered {
			topic := fmt.Sprintf("alerts.%s", result.Severity)
			
			// Create alert message
			message := map[string]any{
				"event_id":   task.event.EventID,
				"event_type": task.event.EventType,
				"rule":       result.RuleName,
				"severity":   result.Severity,
				"reason":     result.Reason,
				"timestamp":  time.Now(),
			}

			// Marshal to JSON
			messageBytes, err := json.Marshal(message)
			if err != nil {
				logger.Error("failed to marshal message",
					zap.String("event_id", task.event.EventID),
					zap.Error(err))
				continue
			}

			// Publish (with timeout)
			publishCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = p.publisher.Publish(publishCtx, topic, messageBytes)
			cancel()

			if err != nil {
				logger.Error("failed to publish message",
					zap.String("event_id", task.event.EventID),
					zap.String("topic", topic),
					zap.Error(err))
			} else {
				logger.Debug("message published",
					zap.String("event_id", task.event.EventID),
					zap.String("topic", topic))
			}
		}
	}
}

// Shutdown gracefully stops the pipeline
func (p *Pipeline) Shutdown(ctx context.Context) error {
	p.logger.Info("initiating pipeline shutdown")

	// Signal all workers to stop
	close(p.stopCh)

	// Create shutdown context with timeout
	shutdownCtx, cancel := context.WithTimeout(ctx, p.config.ShutdownTimeout)
	defer cancel()

	// Wait for workers to finish
	workersDone := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(workersDone)
	}()

	select {
	case <-workersDone:
		p.logger.Info("all pipeline workers stopped")
	case <-shutdownCtx.Done():
		p.logger.Warn("pipeline shutdown timeout")
	}

	close(p.stoppedCh)
	return nil
}
