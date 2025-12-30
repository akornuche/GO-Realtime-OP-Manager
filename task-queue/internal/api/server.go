package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/enterprise/task-queue/internal/domain"
	"github.com/enterprise/task-queue/internal/store"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"go.uber.org/zap"
)

// Server handles HTTP requests for job management
type Server struct {
	store  store.JobStore
	logger *zap.Logger
	router *mux.Router
	server *http.Server
}

// NewServer creates a new API server
func NewServer(store store.JobStore, logger *zap.Logger, port string) *Server {
	s := &Server{
		store:  store,
		logger: logger,
		router: mux.NewRouter(),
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

	// Job endpoints
	s.router.HandleFunc("/jobs", s.handleCreateJob).Methods(http.MethodPost)
	s.router.HandleFunc("/jobs", s.handleListJobs).Methods(http.MethodGet)
	s.router.HandleFunc("/jobs/{id}", s.handleGetJob).Methods(http.MethodGet)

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

// handleCreateJob handles job submission
func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)
	traceID := r.Header.Get("X-Trace-ID")
	if traceID == "" {
		traceID = requestID
	}

	// Parse request body
	var submission domain.JobSubmission
	if err := json.NewDecoder(r.Body).Decode(&submission); err != nil {
		s.logger.Error("failed to decode request body",
			zap.String("request_id", requestID),
			zap.Error(err))
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate submission
	if submission.JobType == "" {
		respondError(w, http.StatusBadRequest, "job_type is required")
		return
	}

	if submission.Payload == nil {
		submission.Payload = make(map[string]any)
	}

	// Create job
	job := &domain.Job{
		ID:             uuid.New().String(),
		JobType:        submission.JobType,
		Payload:        submission.Payload,
		IdempotencyKey: submission.IdempotencyKey,
		Status:         domain.JobStatusPending,
		Priority:       submission.Priority,
		MaxAttempts:    submission.MaxAttempts,
		TraceID:        traceID,
		Metadata:       submission.Metadata,
	}

	if job.MaxAttempts == 0 {
		job.MaxAttempts = 3
	}

	// Schedule for future if delay specified
	if submission.DelaySeconds > 0 {
		job.ScheduledFor = time.Now().Add(time.Duration(submission.DelaySeconds) * time.Second)
	}

	// Persist job
	if err := s.store.Create(ctx, job); err != nil {
		s.logger.Error("failed to create job",
			zap.String("request_id", requestID),
			zap.String("job_type", submission.JobType),
			zap.Error(err))
		respondError(w, http.StatusInternalServerError, "failed to create job")
		return
	}

	s.logger.Info("job created",
		zap.String("request_id", requestID),
		zap.String("job_id", job.ID),
		zap.String("job_type", job.JobType),
		zap.String("idempotency_key", job.IdempotencyKey))

	respondJSON(w, http.StatusCreated, job)
}

// handleListJobs handles listing jobs with optional filtering
func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	// Parse query parameters
	filter := &domain.JobFilter{}

	if status := r.URL.Query().Get("status"); status != "" {
		jobStatus := domain.JobStatus(status)
		filter.Status = &jobStatus
	}

	if jobType := r.URL.Query().Get("job_type"); jobType != "" {
		filter.JobType = &jobType
	}

	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 {
			filter.Limit = limit
		}
	} else {
		// Default limit
		filter.Limit = 50
	}

	if offsetStr := r.URL.Query().Get("offset"); offsetStr != "" {
		if offset, err := strconv.Atoi(offsetStr); err == nil && offset >= 0 {
			filter.Offset = offset
		}
	}

	jobs, err := s.store.List(ctx, filter)
	if err != nil {
		s.logger.Error("failed to list jobs",
			zap.String("request_id", requestID),
			zap.Error(err))
		respondError(w, http.StatusInternalServerError, "failed to retrieve jobs")
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"jobs": jobs,
		"total": len(jobs),
	})
}

// handleGetJob handles job status retrieval
func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	vars := mux.Vars(r)
	jobID := vars["id"]

	if jobID == "" {
		respondError(w, http.StatusBadRequest, "job_id is required")
		return
	}

	job, err := s.store.GetByID(ctx, jobID)
	if err != nil {
		if err.Error() == "job not found" {
			respondError(w, http.StatusNotFound, "job not found")
			return
		}

		s.logger.Error("failed to get job",
			zap.String("request_id", requestID),
			zap.String("job_id", jobID),
			zap.Error(err))
		respondError(w, http.StatusInternalServerError, "failed to retrieve job")
		return
	}

	respondJSON(w, http.StatusOK, job)
}

// handleHealth handles health checks
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Check store health
	if err := s.store.Health(ctx); err != nil {
		s.logger.Error("health check failed", zap.Error(err))
		respondJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "unhealthy",
			"error":  err.Error(),
		})
		return
	}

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

		// Wrap ResponseWriter to capture status code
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
	if err := json.NewEncoder(w).Encode(data); err != nil {
		// Log error but don't try to write again
		return
	}
}

func respondError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, map[string]string{
		"error": message,
	})
}
