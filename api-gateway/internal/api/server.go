package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/enterprise/api-gateway/internal/auth"
	"github.com/enterprise/api-gateway/internal/config"
	"github.com/enterprise/api-gateway/internal/domain"
	"github.com/enterprise/api-gateway/internal/health"
	"github.com/enterprise/api-gateway/internal/middleware"
	"github.com/enterprise/api-gateway/internal/proxy"
	"github.com/enterprise/api-gateway/internal/ratelimit"
	"github.com/gorilla/mux"
	"go.uber.org/zap"
)

// Server represents the API Gateway server
type Server struct {
	config          *config.Config
	router          *mux.Router
	httpProxy       *proxy.ServiceProxy
	wsProxy         *proxy.WebSocketProxy
	jwtManager      *auth.JWTManager
	apiKeyManager   *auth.APIKeyManager
	rateLimiter     ratelimit.RateLimiter
	healthChecker   *health.HealthChecker
	logger          *zap.Logger
}

// NewServer creates a new API Gateway server
func NewServer(cfg *config.Config, logger *zap.Logger) (*Server, error) {
	// Create HTTP proxy
	httpProxy := proxy.NewServiceProxy(
		cfg.ProxyTimeout,
		cfg.MaxIdleConns,
		cfg.IdleConnTimeout,
		cfg.EnableCircuitBreaker,
		cfg.CircuitBreakerThreshold,
		cfg.CircuitBreakerTimeout,
		logger,
	)

	// Create WebSocket proxy
	wsProxy := proxy.NewWebSocketProxy(cfg.WebSocketURL, logger)

	// Create auth managers
	jwtManager := auth.NewJWTManager(cfg.JWTSecret, cfg.JWTExpirationHours)
	apiKeyManager := auth.NewAPIKeyManager()

	// Add demo API key for testing
	demoUser := &domain.User{
		ID:       "demo-user-1",
		Email:    "demo@example.com",
		Role:     "user",
		IsActive: true,
	}
	apiKeyManager.AddAPIKey("gw_demo_key_12345", demoUser)

	// Create rate limiter
	var rateLimiter ratelimit.RateLimiter
	if cfg.EnableRateLimiting {
		// Try Redis first, fall back to in-memory
		redisLimiter, err := ratelimit.NewRedisRateLimiter(
			cfg.RedisAddr,
			cfg.RedisPassword,
			cfg.RedisDB,
			cfg.RateLimitPerMinute,
			logger,
		)
		if err != nil {
			logger.Warn("failed to connect to Redis, using in-memory rate limiter", zap.Error(err))
			rateLimiter = ratelimit.NewInMemoryRateLimiter(cfg.RateLimitPerMinute, cfg.RateLimitBurst, logger)
		} else {
			rateLimiter = redisLimiter
		}
	}

	// Create health checker
	healthChecker := health.NewHealthChecker(logger)
	healthChecker.RegisterService("task-queue", cfg.TaskQueueURL+"/health")
	healthChecker.RegisterService("event-engine", cfg.EventEngineURL+"/health")
	healthChecker.RegisterService("websocket-server", cfg.WebSocketURL+"/health")

	server := &Server{
		config:        cfg,
		httpProxy:     httpProxy,
		wsProxy:       wsProxy,
		jwtManager:    jwtManager,
		apiKeyManager: apiKeyManager,
		rateLimiter:   rateLimiter,
		healthChecker: healthChecker,
		logger:        logger,
	}

	server.setupRoutes()

	return server, nil
}

// setupRoutes configures all routes
func (s *Server) setupRoutes() {
	router := mux.NewRouter()

	// Apply global middleware
	router.Use(middleware.RecoveryMiddleware(s.logger))
	router.Use(middleware.LoggingMiddleware(s.logger))
	router.Use(middleware.CORSMiddleware(
		s.config.CORSAllowOrigins,
		s.config.CORSAllowMethods,
		s.config.CORSAllowHeaders,
		s.config.EnableCORS,
	))

	// Global OPTIONS handler for CORS preflight
	router.Methods("OPTIONS").HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, X-Trace-ID")
		w.Header().Set("Access-Control-Max-Age", "3600")
		w.WriteHeader(http.StatusOK)
	})

	// Public routes (no auth required)
	router.HandleFunc("/health", s.healthChecker.HandleHealth).Methods("GET")
	router.HandleFunc("/ready", s.healthChecker.HandleReadiness).Methods("GET")
	router.HandleFunc("/version", s.healthChecker.HandleVersion).Methods("GET")
	router.HandleFunc("/auth/login", s.handleLogin).Methods("POST")

	// API v1 routes (with auth and rate limiting)
	v1 := router.PathPrefix("/api/v1").Subrouter()
	v1.Use(middleware.AuthMiddleware(s.jwtManager, s.apiKeyManager, s.logger, s.config.EnableAuthentication))
	v1.Use(middleware.RateLimitMiddleware(s.rateLimiter, s.logger, s.config.EnableRateLimiting))

	// Task Queue proxy
	v1.PathPrefix("/jobs").HandlerFunc(s.proxyToTaskQueue)

	// Event Engine proxy
	v1.PathPrefix("/events").HandlerFunc(s.proxyToEventEngine)

	// Alerts proxy (to event engine)
	v1.PathPrefix("/alerts").HandlerFunc(s.proxyToEventEngine)

	// System health endpoint
	v1.HandleFunc("/health", s.handleSystemHealth).Methods("GET")

	// WebSocket proxy
	v1.HandleFunc("/ws", s.wsProxy.ProxyWebSocket)

	// WebSocket publish endpoint (HTTP to WebSocket)
	v1.HandleFunc("/publish", s.handlePublish).Methods("POST")

	// Admin routes
	admin := v1.PathPrefix("/admin").Subrouter()
	// TODO: Add role-based access control
	admin.HandleFunc("/apikeys", s.handleGenerateAPIKey).Methods("POST")

	s.router = router
}

// Handler returns the HTTP handler
func (s *Server) Handler() http.Handler {
	return s.router
}

// proxyToTaskQueue proxies requests to the task queue service
func (s *Server) proxyToTaskQueue(w http.ResponseWriter, r *http.Request) {
	// Strip /api/v1 prefix from the path
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	targetURL := s.config.TaskQueueURL + path

	resp, err := s.httpProxy.ProxyRequest(r.Context(), "task-queue", targetURL, r)
	if err != nil {
		s.logger.Error("failed to proxy to task-queue", zap.Error(err))
		respondError(w, "Service unavailable", http.StatusServiceUnavailable, r)
		return
	}
	defer resp.Body.Close()

	if err := proxy.CopyResponse(w, resp); err != nil {
		s.logger.Error("failed to copy response", zap.Error(err))
	}
}

// proxyToEventEngine proxies requests to the event engine service
func (s *Server) proxyToEventEngine(w http.ResponseWriter, r *http.Request) {
	// Strip /api/v1 prefix from the path
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	targetURL := s.config.EventEngineURL + path

	resp, err := s.httpProxy.ProxyRequest(r.Context(), "event-engine", targetURL, r)
	if err != nil {
		s.logger.Error("failed to proxy to event-engine", zap.Error(err))
		respondError(w, "Service unavailable", http.StatusServiceUnavailable, r)
		return
	}
	defer resp.Body.Close()

	if err := proxy.CopyResponse(w, resp); err != nil {
		s.logger.Error("failed to copy response", zap.Error(err))
	}
}

// handlePublish handles publishing messages to WebSocket
func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) {
	// Proxy to WebSocket server's publish endpoint
	targetURL := s.config.WebSocketURL + "/publish"

	if err := s.wsProxy.ProxyHTTPToWebSocket(w, r, targetURL); err != nil {
		s.logger.Error("failed to publish to websocket", zap.Error(err))
		respondError(w, "Failed to publish message", http.StatusInternalServerError, r)
	}
}

// handleLogin handles user login
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req domain.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, "Invalid request body", http.StatusBadRequest, r)
		return
	}

	// TODO: Implement actual user authentication against a database
	// For now, use demo credentials
	if req.Email != "demo@example.com" || req.Password != "demo123" {
		respondError(w, "Invalid credentials", http.StatusUnauthorized, r)
		return
	}

	user := &domain.User{
		ID:       "demo-user-1",
		Email:    req.Email,
		Role:     "user",
		IsActive: true,
	}

	token, expiresAt, err := s.jwtManager.GenerateToken(user)
	if err != nil {
		s.logger.Error("failed to generate token", zap.Error(err))
		respondError(w, "Failed to generate token", http.StatusInternalServerError, r)
		return
	}

	response := domain.LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		User:      *user,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)

	s.logger.Info("user logged in", zap.String("email", req.Email))
}

// handleGenerateAPIKey handles API key generation
func (s *Server) handleGenerateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req domain.APIKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, "Invalid request body", http.StatusBadRequest, r)
		return
	}

	// Get user from context
	user, ok := r.Context().Value(middleware.ContextKeyUser).(*domain.User)
	if !ok {
		respondError(w, "Unauthorized", http.StatusUnauthorized, r)
		return
	}

	apiKey, err := s.apiKeyManager.GenerateAPIKey(user)
	if err != nil {
		s.logger.Error("failed to generate API key", zap.Error(err))
		respondError(w, "Failed to generate API key", http.StatusInternalServerError, r)
		return
	}

	response := domain.APIKeyResponse{
		APIKey:    apiKey,
		UserID:    user.ID,
		CreatedAt: time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(response)

	s.logger.Info("API key generated", zap.String("user_id", user.ID))
}

// respondError sends an error response
func respondError(w http.ResponseWriter, message string, statusCode int, r *http.Request) {
	traceID, _ := r.Context().Value(middleware.ContextKeyTraceID).(string)

	response := domain.ErrorResponse{
		Error:     message,
		TraceID:   traceID,
		Timestamp: time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(response)
}

// handleSystemHealth aggregates health from all services
func (s *Server) handleSystemHealth(w http.ResponseWriter, r *http.Request) {
	// Check all service health endpoints
	services := []struct {
		name string
		url  string
	}{
		{"task-queue", "http://task-queue:8080/health"},
		{"event-engine", "http://event-engine:8081/health"},
		{"websocket-server", "http://websocket-server:9093/health"},
	}

	health := domain.SystemHealth{
		Status: "healthy",
		Services: []domain.ServiceHealth{},
		Timestamp: time.Now(),
	}

	client := &http.Client{Timeout: 5 * time.Second}

	for _, service := range services {
		serviceHealth := domain.ServiceHealth{
			Name:     service.name,
			URL:      service.url,
			Healthy:  false,
			Latency:  0,
			Error:    "",
		}

		start := time.Now()
		resp, err := client.Get(service.url)
		latency := time.Since(start)

		if err != nil {
			serviceHealth.Error = err.Error()
			health.Status = "degraded"
		} else {
			resp.Body.Close()
			serviceHealth.Healthy = resp.StatusCode == 200
			serviceHealth.Latency = latency.Milliseconds()

			if !serviceHealth.Healthy {
				health.Status = "degraded"
			}
		}

		health.Services = append(health.Services, serviceHealth)
	}

	// Add basic system metrics (mocked for now)
	health.Queue = domain.QueueHealth{
		PendingJobs: 0,
		FailedJobs:  0,
		ActiveWorkers: 0,
	}
	health.Events = domain.EventHealth{
		IngestRatePerSec: 0,
	}
	health.Realtime = domain.RealtimeHealth{
		ActiveConnections: 0,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(health)
}
