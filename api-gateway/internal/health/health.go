package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/enterprise/api-gateway/internal/domain"
	"github.com/enterprise/api-gateway/internal/observability"
	"go.uber.org/zap"
)

const version = "1.0.0"

// HealthChecker checks the health of backend services
type HealthChecker struct {
	services map[string]string // service name -> health endpoint URL
	client   *http.Client
	logger   *zap.Logger
	mu       sync.RWMutex
	cache    map[string]*domain.ServiceStatus
}

// NewHealthChecker creates a new health checker
func NewHealthChecker(logger *zap.Logger) *HealthChecker {
	return &HealthChecker{
		services: make(map[string]string),
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
		logger: logger,
		cache:  make(map[string]*domain.ServiceStatus),
	}
}

// RegisterService registers a service for health checking
func (h *HealthChecker) RegisterService(name, healthURL string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.services[name] = healthURL
	h.logger.Info("service registered for health checking",
		zap.String("service", name),
		zap.String("health_url", healthURL),
	)
}

// CheckService checks the health of a single service
func (h *HealthChecker) CheckService(ctx context.Context, name, healthURL string) *domain.ServiceStatus {
	start := time.Now()

	status := &domain.ServiceStatus{
		Name:      name,
		URL:       healthURL,
		Timestamp: time.Now(),
	}

	req, err := http.NewRequestWithContext(ctx, "GET", healthURL, nil)
	if err != nil {
		status.Healthy = false
		status.Error = err.Error()
		observability.ServiceHealth.WithLabelValues(name).Set(0)
		return status
	}

	resp, err := h.client.Do(req)
	if err != nil {
		status.Healthy = false
		status.Error = err.Error()
		observability.ServiceHealth.WithLabelValues(name).Set(0)
		h.logger.Warn("service health check failed",
			zap.String("service", name),
			zap.Error(err),
		)
		return status
	}
	defer resp.Body.Close()

	status.Latency = time.Since(start).Milliseconds()

	if resp.StatusCode == http.StatusOK {
		status.Healthy = true
		observability.ServiceHealth.WithLabelValues(name).Set(1)
	} else {
		status.Healthy = false
		status.Error = "unhealthy status code: " + resp.Status
		observability.ServiceHealth.WithLabelValues(name).Set(0)
	}

	return status
}

// CheckAll checks the health of all registered services
func (h *HealthChecker) CheckAll(ctx context.Context) []domain.ServiceStatus {
	h.mu.RLock()
	services := make(map[string]string)
	for name, url := range h.services {
		services[name] = url
	}
	h.mu.RUnlock()

	var wg sync.WaitGroup
	statuses := make([]domain.ServiceStatus, 0, len(services))
	statusChan := make(chan *domain.ServiceStatus, len(services))

	for name, url := range services {
		wg.Add(1)
		go func(n, u string) {
			defer wg.Done()
			status := h.CheckService(ctx, n, u)
			statusChan <- status
		}(name, url)
	}

	go func() {
		wg.Wait()
		close(statusChan)
	}()

	for status := range statusChan {
		statuses = append(statuses, *status)

		// Update cache
		h.mu.Lock()
		h.cache[status.Name] = status
		h.mu.Unlock()
	}

	return statuses
}

// GetHealth returns the gateway health status
func (h *HealthChecker) GetHealth(ctx context.Context) *domain.GatewayHealth {
	statuses := h.CheckAll(ctx)

	overallHealthy := true
	for _, status := range statuses {
		if !status.Healthy {
			overallHealthy = false
			break
		}
	}

	health := &domain.GatewayHealth{
		Version:   version,
		Timestamp: time.Now(),
		Services:  statuses,
	}

	if overallHealthy {
		health.Status = "healthy"
	} else {
		health.Status = "degraded"
	}

	return health
}

// HandleHealth handles GET /health requests
func (h *HealthChecker) HandleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	health := h.GetHealth(ctx)

	w.Header().Set("Content-Type", "application/json")

	if health.Status == "healthy" {
		w.WriteHeader(http.StatusOK)
	} else {
		w.WriteHeader(http.StatusServiceUnavailable)
	}

	json.NewEncoder(w).Encode(health)
}

// HandleReadiness handles GET /ready requests (simpler check)
func (h *HealthChecker) HandleReadiness(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "ready",
		"version":   version,
		"timestamp": time.Now(),
	})
}

// HandleVersion handles GET /version requests
func (h *HealthChecker) HandleVersion(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"version":   version,
		"service":   "api-gateway",
		"timestamp": time.Now().Format(time.RFC3339),
	})
}
