package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/enterprise/event-engine/internal/domain"
	"github.com/enterprise/event-engine/internal/pipeline"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"go.uber.org/zap"
)

// Server handles HTTP requests for event ingestion
type Server struct {
	pipeline *pipeline.Pipeline
	logger   *zap.Logger
	router   *mux.Router
	server   *http.Server
}

// NewServer creates a new API server
func NewServer(pipeline *pipeline.Pipeline, logger *zap.Logger, port string) *Server {
	s := &Server{
		pipeline: pipeline,
		logger:   logger,
		router:   mux.NewRouter(),
	}

	s.setupRoutes()

	s.server = &http.Server{
		Addr:         ":" + port,
		Handler:      s.router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return s
}

// setupRoutes configures API routes
func (s *Server) setupRoutes() {
	// Middleware
	s.router.Use(s.requestIDMiddleware)
	s.router.Use(s.loggingMiddleware)
	s.router.Use(s.recoveryMiddleware)

	// Event endpoints
	s.router.HandleFunc("/events", s.handleIngestEvent).Methods(http.MethodPost)

	// Alert endpoints (basic implementation - returns empty array for now)
	s.router.HandleFunc("/alerts", s.handleListAlerts).Methods(http.MethodGet)

	// Health endpoint
	s.router.HandleFunc("/health", s.handleHealth).Methods(http.MethodGet)
}

// Start starts the HTTP server
func (s *Server) Start() error {
	s.logger.Info("starting HTTP server", zap.String("addr", s.server.Addr))
	if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Shutdown gracefully shuts down the server
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("shutting down HTTP server")
	return s.server.Shutdown(ctx)
}

// handleIngestEvent handles event submission
func (s *Server) handleIngestEvent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)
	traceID := r.Header.Get("X-Trace-ID")
	if traceID == "" {
		traceID = requestID
	}

	// Parse request body
	var submission domain.EventSubmission
	if err := json.NewDecoder(r.Body).Decode(&submission); err != nil {
		s.logger.Error("failed to decode request body",
			zap.String("request_id", requestID),
			zap.Error(err))
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Set trace ID
	submission.TraceID = traceID

	// Ingest event into pipeline
	event, err := s.pipeline.Ingest(ctx, &submission)
	if err != nil {
		if _, ok := err.(*domain.ValidationError); ok {
			respondError(w, http.StatusBadRequest, err.Error())
			return
		}

		s.logger.Error("failed to ingest event",
			zap.String("request_id", requestID),
			zap.Error(err))
		respondError(w, http.StatusServiceUnavailable, "service backpressure")
		return
	}

	s.logger.Info("event ingested",
		zap.String("request_id", requestID),
		zap.String("event_id", event.EventID),
		zap.String("event_type", event.EventType))

	respondJSON(w, http.StatusAccepted, event)
}

// handleListAlerts handles listing alerts (basic implementation)
func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement proper alert persistence and retrieval
	// For now, return empty array to prevent frontend crashes
	alerts := []map[string]interface{}{}
	
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"alerts": alerts,
		"total":  0,
		"message": "Alert persistence not yet implemented - alerts are published in real-time via WebSocket",
	})
}

// handleHealth handles health checks
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{
		"status": "healthy",
	})
}

// Middleware functions

func (s *Server) requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = uuid.New().String()
		}

		ctx := context.WithValue(r.Context(), requestIDKey, requestID)
		w.Header().Set("X-Request-ID", requestID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := getRequestID(r.Context())

		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		s.logger.Info("http request started",
			zap.String("request_id", requestID),
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.String("remote_addr", r.RemoteAddr))

		next.ServeHTTP(wrapped, r)

		duration := time.Since(start)
		s.logger.Info("http request completed",
			zap.String("request_id", requestID),
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.Int("status", wrapped.statusCode),
			zap.Duration("duration", duration))
	})
}

func (s *Server) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				requestID := getRequestID(r.Context())
				s.logger.Error("panic recovered",
					zap.String("request_id", requestID),
					zap.Any("error", err))
				respondError(w, http.StatusInternalServerError, "internal server error")
			}
		}()

		next.ServeHTTP(w, r)
	})
}

// Helper functions

type contextKey string

const requestIDKey contextKey = "request_id"

func getRequestID(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey).(string); ok {
		return id
	}
	return ""
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func respondJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func respondError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, map[string]string{
		"error": message,
	})
}
