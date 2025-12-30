package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/enterprise/api-gateway/internal/domain"
	"github.com/enterprise/api-gateway/internal/observability"
	"go.uber.org/zap"
)

var (
	ErrServiceUnavailable = errors.New("service unavailable")
	ErrCircuitBreakerOpen = errors.New("circuit breaker is open")
)

// ServiceProxy proxies requests to backend services
type ServiceProxy struct {
	client          *http.Client
	circuitBreakers map[string]*CircuitBreaker
	cbMu            sync.RWMutex
	enableCB        bool
	cbThreshold     int
	cbTimeout       time.Duration
	logger          *zap.Logger
}

// NewServiceProxy creates a new service proxy
func NewServiceProxy(
	timeout time.Duration,
	maxIdleConns int,
	idleConnTimeout time.Duration,
	enableCircuitBreaker bool,
	cbThreshold int,
	cbTimeout time.Duration,
	logger *zap.Logger,
) *ServiceProxy {
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			MaxIdleConns:        maxIdleConns,
			MaxIdleConnsPerHost: maxIdleConns / 10,
			IdleConnTimeout:     idleConnTimeout,
		},
	}

	return &ServiceProxy{
		client:          client,
		circuitBreakers: make(map[string]*CircuitBreaker),
		enableCB:        enableCircuitBreaker,
		cbThreshold:     cbThreshold,
		cbTimeout:       cbTimeout,
		logger:          logger,
	}
}

// ProxyRequest proxies an HTTP request to a backend service
func (p *ServiceProxy) ProxyRequest(ctx context.Context, serviceName, targetURL string, r *http.Request) (*http.Response, error) {
	start := time.Now()

	// Check circuit breaker
	if p.enableCB {
		cb := p.getCircuitBreaker(serviceName)
		if !cb.AllowRequest() {
			observability.ProxyErrors.WithLabelValues(serviceName, "circuit_breaker_open").Inc()
			return nil, ErrCircuitBreakerOpen
		}
	}

	// Parse target URL
	target, err := url.Parse(targetURL)
	if err != nil {
		observability.ProxyErrors.WithLabelValues(serviceName, "invalid_url").Inc()
		return nil, fmt.Errorf("invalid target URL: %w", err)
	}

	// Create new request
	proxyReq, err := http.NewRequestWithContext(ctx, r.Method, target.String(), r.Body)
	if err != nil {
		observability.ProxyErrors.WithLabelValues(serviceName, "request_creation_failed").Inc()
		return nil, fmt.Errorf("failed to create proxy request: %w", err)
	}

	// Copy headers
	for key, values := range r.Header {
		for _, value := range values {
			proxyReq.Header.Add(key, value)
		}
	}

	// Add forwarding headers
	if r.RemoteAddr != "" {
		proxyReq.Header.Set("X-Forwarded-For", r.RemoteAddr)
	}
	proxyReq.Header.Set("X-Forwarded-Proto", "http")
	proxyReq.Header.Set("X-Forwarded-Host", r.Host)

	// Send request
	resp, err := p.client.Do(proxyReq)

	// Record metrics
	duration := time.Since(start)
	observability.ProxyDuration.WithLabelValues(serviceName).Observe(duration.Seconds())

	if err != nil {
		p.logger.Error("proxy request failed",
			zap.String("service", serviceName),
			zap.String("url", targetURL),
			zap.Error(err),
		)
		observability.ProxyErrors.WithLabelValues(serviceName, "request_failed").Inc()
		observability.ProxyRequestsTotal.WithLabelValues(serviceName, r.Method, "error").Inc()

		// Record failure in circuit breaker
		if p.enableCB {
			p.getCircuitBreaker(serviceName).RecordFailure()
		}

		return nil, fmt.Errorf("proxy request failed: %w", err)
	}

	// Record success
	statusCode := fmt.Sprintf("%d", resp.StatusCode)
	observability.ProxyRequestsTotal.WithLabelValues(serviceName, r.Method, statusCode).Inc()

	if p.enableCB {
		if resp.StatusCode >= 500 {
			p.getCircuitBreaker(serviceName).RecordFailure()
		} else {
			p.getCircuitBreaker(serviceName).RecordSuccess()
		}
	}

	p.logger.Debug("proxy request completed",
		zap.String("service", serviceName),
		zap.String("method", r.Method),
		zap.String("url", targetURL),
		zap.Int("status", resp.StatusCode),
		zap.Duration("duration", duration),
	)

	return resp, nil
}

// getCircuitBreaker returns or creates a circuit breaker for a service
func (p *ServiceProxy) getCircuitBreaker(serviceName string) *CircuitBreaker {
	p.cbMu.RLock()
	cb, exists := p.circuitBreakers[serviceName]
	p.cbMu.RUnlock()

	if exists {
		return cb
	}

	p.cbMu.Lock()
	defer p.cbMu.Unlock()

	// Double-check after acquiring write lock
	if cb, exists := p.circuitBreakers[serviceName]; exists {
		return cb
	}

	cb = NewCircuitBreaker(serviceName, p.cbThreshold, p.cbTimeout, p.logger)
	p.circuitBreakers[serviceName] = cb

	return cb
}

// CopyResponse copies the response to the response writer
func CopyResponse(w http.ResponseWriter, resp *http.Response) error {
	// Copy headers
	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	// Set status code
	w.WriteHeader(resp.StatusCode)

	// Copy body
	_, err := io.Copy(w, resp.Body)
	return err
}

// CircuitBreaker implements the circuit breaker pattern
type CircuitBreaker struct {
	name        string
	threshold   int
	timeout     time.Duration
	state       domain.CircuitBreakerState
	failures    int
	lastFailure time.Time
	mu          sync.RWMutex
	logger      *zap.Logger
}

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker(name string, threshold int, timeout time.Duration, logger *zap.Logger) *CircuitBreaker {
	cb := &CircuitBreaker{
		name:      name,
		threshold: threshold,
		timeout:   timeout,
		state:     domain.CircuitBreakerClosed,
		logger:    logger,
	}

	// Initialize metric
	observability.CircuitBreakerState.WithLabelValues(name).Set(float64(domain.CircuitBreakerClosed))

	return cb
}

// AllowRequest checks if a request is allowed
func (cb *CircuitBreaker) AllowRequest() bool {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	switch cb.state {
	case domain.CircuitBreakerClosed:
		return true

	case domain.CircuitBreakerOpen:
		// Check if timeout has elapsed
		if time.Since(cb.lastFailure) > cb.timeout {
			// Transition to half-open
			cb.mu.RUnlock()
			cb.mu.Lock()
			cb.state = domain.CircuitBreakerHalfOpen
			observability.CircuitBreakerState.WithLabelValues(cb.name).Set(float64(domain.CircuitBreakerHalfOpen))
			cb.mu.Unlock()
			cb.mu.RLock()

			cb.logger.Info("circuit breaker transitioning to half-open",
				zap.String("service", cb.name),
			)
			return true
		}
		return false

	case domain.CircuitBreakerHalfOpen:
		return true

	default:
		return false
	}
}

// RecordSuccess records a successful request
func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == domain.CircuitBreakerHalfOpen {
		// Transition to closed
		cb.state = domain.CircuitBreakerClosed
		cb.failures = 0
		observability.CircuitBreakerState.WithLabelValues(cb.name).Set(float64(domain.CircuitBreakerClosed))

		cb.logger.Info("circuit breaker closed",
			zap.String("service", cb.name),
		)
	} else if cb.state == domain.CircuitBreakerClosed {
		// Reset failure count
		cb.failures = 0
	}
}

// RecordFailure records a failed request
func (cb *CircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures++
	cb.lastFailure = time.Now()

	if cb.failures >= cb.threshold {
		if cb.state != domain.CircuitBreakerOpen {
			cb.state = domain.CircuitBreakerOpen
			observability.CircuitBreakerState.WithLabelValues(cb.name).Set(float64(domain.CircuitBreakerOpen))
			observability.CircuitBreakerTrips.WithLabelValues(cb.name).Inc()

			cb.logger.Warn("circuit breaker opened",
				zap.String("service", cb.name),
				zap.Int("failures", cb.failures),
				zap.Int("threshold", cb.threshold),
			)
		}
	}
}
