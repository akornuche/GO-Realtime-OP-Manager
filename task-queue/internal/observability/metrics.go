package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics holds all Prometheus metrics for the task queue
type Metrics struct {
	// Job metrics
	JobsCreated      prometheus.Counter
	JobsCompleted    prometheus.Counter
	JobsFailed       prometheus.Counter
	JobsRetried      prometheus.Counter
	JobDuration      prometheus.Histogram
	JobsInFlight     prometheus.Gauge
	JobQueueDepth    prometheus.Gauge
	JobsByType       *prometheus.CounterVec
	JobsByStatus     *prometheus.GaugeVec

	// Worker metrics
	WorkerPoolSize   prometheus.Gauge
	WorkersActive    prometheus.Gauge
	WorkerUtilization prometheus.Gauge

	// Store metrics
	StoreOperations  *prometheus.CounterVec
	StoreDuration    *prometheus.HistogramVec
	StoreErrors      *prometheus.CounterVec

	// HTTP metrics
	HTTPRequests     *prometheus.CounterVec
	HTTPDuration     *prometheus.HistogramVec
}

// NewMetrics creates and registers all metrics
func NewMetrics() *Metrics {
	return &Metrics{
		JobsCreated: promauto.NewCounter(prometheus.CounterOpts{
			Name: "task_queue_jobs_created_total",
			Help: "Total number of jobs created",
		}),

		JobsCompleted: promauto.NewCounter(prometheus.CounterOpts{
			Name: "task_queue_jobs_completed_total",
			Help: "Total number of jobs completed successfully",
		}),

		JobsFailed: promauto.NewCounter(prometheus.CounterOpts{
			Name: "task_queue_jobs_failed_total",
			Help: "Total number of jobs that failed permanently",
		}),

		JobsRetried: promauto.NewCounter(prometheus.CounterOpts{
			Name: "task_queue_jobs_retried_total",
			Help: "Total number of job retry attempts",
		}),

		JobDuration: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "task_queue_job_duration_seconds",
			Help:    "Job execution duration in seconds",
			Buckets: prometheus.ExponentialBuckets(0.1, 2, 10), // 0.1s to ~102s
		}),

		JobsInFlight: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "task_queue_jobs_in_flight",
			Help: "Number of jobs currently being executed",
		}),

		JobQueueDepth: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "task_queue_job_queue_depth",
			Help: "Number of jobs waiting in the dispatcher queue",
		}),

		JobsByType: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "task_queue_jobs_by_type_total",
			Help: "Total number of jobs by type",
		}, []string{"job_type"}),

		JobsByStatus: promauto.NewGaugeVec(prometheus.GaugeOpts{
			Name: "task_queue_jobs_by_status",
			Help: "Number of jobs by status",
		}, []string{"status"}),

		WorkerPoolSize: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "task_queue_worker_pool_size",
			Help: "Configured number of workers in the pool",
		}),

		WorkersActive: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "task_queue_workers_active",
			Help: "Number of workers currently processing jobs",
		}),

		WorkerUtilization: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "task_queue_worker_utilization",
			Help: "Worker pool utilization ratio (0-1)",
		}),

		StoreOperations: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "task_queue_store_operations_total",
			Help: "Total number of store operations",
		}, []string{"operation"}),

		StoreDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "task_queue_store_operation_duration_seconds",
			Help:    "Store operation duration in seconds",
			Buckets: prometheus.ExponentialBuckets(0.001, 2, 10), // 1ms to ~1s
		}, []string{"operation"}),

		StoreErrors: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "task_queue_store_errors_total",
			Help: "Total number of store errors",
		}, []string{"operation"}),

		HTTPRequests: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "task_queue_http_requests_total",
			Help: "Total number of HTTP requests",
		}, []string{"method", "path", "status"}),

		HTTPDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "task_queue_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "path"}),
	}
}
