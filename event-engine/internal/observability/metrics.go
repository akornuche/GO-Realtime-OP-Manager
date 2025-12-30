package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics holds all Prometheus metrics for the event engine
type Metrics struct {
	// Event metrics
	EventsIngested   prometheus.Counter
	EventsProcessed  prometheus.Counter
	EventsFailed     prometheus.Counter
	EventDuration    prometheus.Histogram
	EventsByType     *prometheus.CounterVec

	// Pipeline metrics
	PipelineQueueDepth *prometheus.GaugeVec
	PipelineWorkers    *prometheus.GaugeVec

	// Rule metrics
	RulesEvaluated   prometheus.Counter
	RulesTriggered   *prometheus.CounterVec
	RuleDuration     prometheus.Histogram

	// Job creation metrics
	JobsCreated      prometheus.Counter
	JobCreationFailed prometheus.Counter

	// HTTP metrics
	HTTPRequests     *prometheus.CounterVec
	HTTPDuration     *prometheus.HistogramVec
}

// NewMetrics creates and registers all metrics
func NewMetrics() *Metrics {
	return &Metrics{
		EventsIngested: promauto.NewCounter(prometheus.CounterOpts{
			Name: "event_engine_events_ingested_total",
			Help: "Total number of events ingested",
		}),

		EventsProcessed: promauto.NewCounter(prometheus.CounterOpts{
			Name: "event_engine_events_processed_total",
			Help: "Total number of events fully processed",
		}),

		EventsFailed: promauto.NewCounter(prometheus.CounterOpts{
			Name: "event_engine_events_failed_total",
			Help: "Total number of events that failed processing",
		}),

		EventDuration: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "event_engine_event_processing_duration_seconds",
			Help:    "Event processing duration in seconds",
			Buckets: prometheus.ExponentialBuckets(0.001, 2, 10), // 1ms to ~1s
		}),

		EventsByType: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "event_engine_events_by_type_total",
			Help: "Total number of events by type",
		}, []string{"event_type"}),

		PipelineQueueDepth: promauto.NewGaugeVec(prometheus.GaugeOpts{
			Name: "event_engine_pipeline_queue_depth",
			Help: "Number of events waiting in pipeline stages",
		}, []string{"stage"}),

		PipelineWorkers: promauto.NewGaugeVec(prometheus.GaugeOpts{
			Name: "event_engine_pipeline_workers",
			Help: "Number of workers per pipeline stage",
		}, []string{"stage"}),

		RulesEvaluated: promauto.NewCounter(prometheus.CounterOpts{
			Name: "event_engine_rules_evaluated_total",
			Help: "Total number of rule evaluations",
		}),

		RulesTriggered: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "event_engine_rules_triggered_total",
			Help: "Total number of times rules were triggered",
		}, []string{"rule", "severity"}),

		RuleDuration: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "event_engine_rule_evaluation_duration_seconds",
			Help:    "Rule evaluation duration in seconds",
			Buckets: prometheus.ExponentialBuckets(0.0001, 2, 10), // 0.1ms to ~100ms
		}),

		JobsCreated: promauto.NewCounter(prometheus.CounterOpts{
			Name: "event_engine_jobs_created_total",
			Help: "Total number of jobs created in task queue",
		}),

		JobCreationFailed: promauto.NewCounter(prometheus.CounterOpts{
			Name: "event_engine_job_creation_failed_total",
			Help: "Total number of failed job creation attempts",
		}),

		HTTPRequests: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "event_engine_http_requests_total",
			Help: "Total number of HTTP requests",
		}, []string{"method", "path", "status"}),

		HTTPDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "event_engine_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "path"}),
	}
}
