package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/enterprise/websocket-server/internal/domain"
	"github.com/enterprise/websocket-server/internal/observability"
	"github.com/gorilla/mux"
	"go.uber.org/zap"
)

// PublishRequest represents a message publish request
type PublishRequest struct {
	Topic   string                 `json:"topic"`
	Data    map[string]interface{} `json:"data"`
	TraceID string                 `json:"trace_id,omitempty"`
}

// PublishResponse represents the publish response
type PublishResponse struct {
	Success   bool      `json:"success"`
	Topic     string    `json:"topic"`
	Timestamp time.Time `json:"timestamp"`
	TraceID   string    `json:"trace_id"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error   string `json:"error"`
	TraceID string `json:"trace_id,omitempty"`
}

// PublishHandler handles message publishing via HTTP
type PublishHandler struct {
	broadcaster domain.Broadcaster
	logger      *zap.Logger
}

// NewPublishHandler creates a new publish handler
func NewPublishHandler(broadcaster domain.Broadcaster, logger *zap.Logger) *PublishHandler {
	return &PublishHandler{
		broadcaster: broadcaster,
		logger:      logger,
	}
}

// HandlePublish processes a publish request
func (h *PublishHandler) HandlePublish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get or generate trace ID
	traceID := r.Header.Get("X-Trace-ID")
	if traceID == "" {
		traceID = generateUUID()
	}

	// Parse request
	var req PublishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.logger.Warn("invalid publish request",
			zap.String("trace_id", traceID),
			zap.Error(err),
		)
		observability.PublishRequestsTotal.WithLabelValues("unknown", "error").Inc()
		h.sendError(w, "invalid request body", traceID, http.StatusBadRequest)
		return
	}

	// Use trace ID from request if provided
	if req.TraceID != "" {
		traceID = req.TraceID
	}

	// Validate topic
	if req.Topic == "" {
		h.logger.Warn("missing topic in publish request",
			zap.String("trace_id", traceID),
		)
		observability.PublishRequestsTotal.WithLabelValues("", "error").Inc()
		h.sendError(w, "topic is required", traceID, http.StatusBadRequest)
		return
	}

	// Create server message
	serverMsg := domain.ServerMessage{
		Type:      "message",
		Topic:     req.Topic,
		Data:      req.Data,
		Timestamp: time.Now(),
		TraceID:   traceID,
	}

	// Marshal to JSON
	msgBytes, err := json.Marshal(serverMsg)
	if err != nil {
		h.logger.Error("failed to marshal message",
			zap.String("topic", req.Topic),
			zap.String("trace_id", traceID),
			zap.Error(err),
		)
		observability.PublishRequestsTotal.WithLabelValues(req.Topic, "error").Inc()
		h.sendError(w, "failed to process message", traceID, http.StatusInternalServerError)
		return
	}

	// Broadcast the message
	if err := h.broadcaster.Broadcast(ctx, req.Topic, msgBytes); err != nil {
		h.logger.Error("failed to broadcast message",
			zap.String("topic", req.Topic),
			zap.String("trace_id", traceID),
			zap.Error(err),
		)
		observability.PublishRequestsTotal.WithLabelValues(req.Topic, "error").Inc()
		h.sendError(w, "broadcast failed", traceID, http.StatusInternalServerError)
		return
	}

	// Record success
	observability.PublishRequestsTotal.WithLabelValues(req.Topic, "success").Inc()

	// Send response
	response := PublishResponse{
		Success:   true,
		Topic:     req.Topic,
		Timestamp: time.Now(),
		TraceID:   traceID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(response)

	h.logger.Info("message published",
		zap.String("topic", req.Topic),
		zap.String("trace_id", traceID),
	)
}

// HandleHealth returns health status
func (h *PublishHandler) HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "healthy",
		"time":   time.Now().Format(time.RFC3339),
	})
}

// sendError sends an error response
func (h *PublishHandler) sendError(w http.ResponseWriter, message, traceID string, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(ErrorResponse{
		Error:   message,
		TraceID: traceID,
	})
}

// SetupRoutes configures HTTP routes
func SetupRoutes(broadcaster domain.Broadcaster, logger *zap.Logger) *mux.Router {
	handler := NewPublishHandler(broadcaster, logger)

	router := mux.NewRouter()

	// Middleware
	router.Use(loggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))

	// Routes
	router.HandleFunc("/health", handler.HandleHealth).Methods("GET")
	router.HandleFunc("/publish", handler.HandlePublish).Methods("POST")

	return router
}

// loggingMiddleware logs HTTP requests
func loggingMiddleware(logger *zap.Logger) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Get or generate trace ID
			traceID := r.Header.Get("X-Trace-ID")
			if traceID == "" {
				traceID = generateUUID()
			}

			// Add trace ID to context
			ctx := context.WithValue(r.Context(), "trace_id", traceID)
			r = r.WithContext(ctx)

			// Add trace ID to response header
			w.Header().Set("X-Trace-ID", traceID)

			// Log request
			logger.Info("http request",
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.String("remote_addr", r.RemoteAddr),
				zap.String("trace_id", traceID),
			)

			next.ServeHTTP(w, r)

			logger.Info("http request completed",
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.Duration("duration", time.Since(start)),
				zap.String("trace_id", traceID),
			)
		})
	}
}

// recoveryMiddleware recovers from panics
func recoveryMiddleware(logger *zap.Logger) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if err := recover(); err != nil {
					logger.Error("panic recovered",
						zap.Any("error", err),
						zap.String("path", r.URL.Path),
					)

					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusInternalServerError)
					json.NewEncoder(w).Encode(ErrorResponse{
						Error: "internal server error",
					})
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}
