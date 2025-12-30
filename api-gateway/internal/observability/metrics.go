package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// Request metrics
	RequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_requests_total",
		Help: "Total number of requests received",
	}, []string{"method", "path", "status"})

	RequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "gateway_request_duration_seconds",
		Help:    "Request duration in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "path"})

	// Proxy metrics
	ProxyRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_proxy_requests_total",
		Help: "Total number of proxied requests",
	}, []string{"service", "method", "status"})

	ProxyDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "gateway_proxy_duration_seconds",
		Help:    "Proxy request duration in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"service"})

	ProxyErrors = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_proxy_errors_total",
		Help: "Total number of proxy errors",
	}, []string{"service", "error_type"})

	// Authentication metrics
	AuthRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_auth_requests_total",
		Help: "Total number of authentication requests",
	}, []string{"type", "status"}) // type: jwt, apikey; status: success, failure

	// Rate limiting metrics
	RateLimitedRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_rate_limited_requests_total",
		Help: "Total number of rate limited requests",
	}, []string{"user_id", "ip"})

	RateLimitRemaining = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "gateway_rate_limit_remaining",
		Help: "Remaining rate limit quota",
	}, []string{"user_id"})

	// Circuit breaker metrics
	CircuitBreakerState = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "gateway_circuit_breaker_state",
		Help: "Circuit breaker state (0=closed, 1=open, 2=half-open)",
	}, []string{"service"})

	CircuitBreakerTrips = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_circuit_breaker_trips_total",
		Help: "Total number of circuit breaker trips",
	}, []string{"service"})

	// WebSocket metrics
	ActiveWebSockets = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "gateway_active_websockets",
		Help: "Number of active WebSocket connections through gateway",
	})

	WebSocketMessagesTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_websocket_messages_total",
		Help: "Total number of WebSocket messages",
	}, []string{"direction"}) // direction: inbound, outbound

	// Health check metrics
	ServiceHealth = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "gateway_service_health",
		Help: "Service health status (1=healthy, 0=unhealthy)",
	}, []string{"service"})
)
