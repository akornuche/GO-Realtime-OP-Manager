package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/enterprise/websocket-server/internal/config"
	"github.com/enterprise/websocket-server/internal/domain"
	"github.com/enterprise/websocket-server/internal/handler"
	"github.com/enterprise/websocket-server/internal/observability"
	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

// generateUUID generates a simple UUID v4
func generateUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		// TODO: Implement proper origin checking in production
		return true
	},
}

// WebSocketHandler handles WebSocket connections
type WebSocketHandler struct {
	connManager domain.ConnectionManager
	subManager  domain.SubscriptionManager
	broadcaster domain.Broadcaster
	config      *config.Config
	logger      *zap.Logger
}

// NewWebSocketHandler creates a new WebSocket handler
func NewWebSocketHandler(
	connManager domain.ConnectionManager,
	subManager domain.SubscriptionManager,
	broadcaster domain.Broadcaster,
	cfg *config.Config,
	logger *zap.Logger,
) *WebSocketHandler {
	return &WebSocketHandler{
		connManager: connManager,
		subManager:  subManager,
		broadcaster: broadcaster,
		config:      cfg,
		logger:      logger,
	}
}

// HandleWebSocket upgrades HTTP to WebSocket and manages the connection
func (h *WebSocketHandler) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	// Get trace ID
	traceID := r.Header.Get("X-Trace-ID")
	if traceID == "" {
		traceID = generateUUID()
	}

	// Configure upgrader
	upgrader.ReadBufferSize = h.config.WSReadBufferSize
	upgrader.WriteBufferSize = h.config.WSWriteBufferSize
	upgrader.HandshakeTimeout = h.config.WSHandshakeTimeout

	// Upgrade connection
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.Error("failed to upgrade connection",
			zap.Error(err),
			zap.String("trace_id", traceID),
		)
		return
	}

	// Create connection object
	connID := generateUUID()
	conn := &domain.Connection{
		ID:            connID,
		Conn:          ws,
		Send:          make(chan []byte, h.config.ConnectionBufferSize),
		Subscriptions: make(map[string]bool),
		ConnectedAt:   time.Now(),
		LastActivity:  time.Now(),
	}

	// Register connection
	ctx := context.Background()
	if err := h.connManager.Register(ctx, conn); err != nil {
		h.logger.Error("failed to register connection",
			zap.Error(err),
			zap.String("conn_id", connID),
			zap.String("trace_id", traceID),
		)
		ws.Close()
		return
	}

	h.logger.Info("websocket connection established",
		zap.String("conn_id", connID),
		zap.String("remote_addr", r.RemoteAddr),
		zap.String("trace_id", traceID),
	)

	// Create and start connection handler
	handlerConfig := &handler.HandlerConfig{
		PingInterval:     h.config.WSPingInterval,
		PongWait:         h.config.WSPongWait,
		WriteWait:        h.config.WSWriteWait,
		MaxMessageSize:   h.config.WSMessageSizeLimit,
		SlowConsumerWait: h.config.SlowConsumerThreshold,
	}

	connHandler := handler.NewConnectionHandler(
		conn,
		h.connManager,
		h.subManager,
		h.broadcaster,
		handlerConfig,
		h.logger,
	)

	// Handle the connection (blocks until connection closes)
	connHandler.Handle(ctx)
}

// SetupWebSocketRoutes configures WebSocket routes
func SetupWebSocketRoutes(
	connManager domain.ConnectionManager,
	subManager domain.SubscriptionManager,
	broadcaster domain.Broadcaster,
	cfg *config.Config,
	logger *zap.Logger,
) *mux.Router {
	wsHandler := NewWebSocketHandler(connManager, subManager, broadcaster, cfg, logger)

	router := mux.NewRouter()

	// WebSocket endpoint
	router.HandleFunc("/ws", wsHandler.HandleWebSocket)

	// Health check
	router.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"healthy"}`))
	}).Methods("GET")

	// Stats endpoint
	router.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// Return basic stats
		stats := map[string]interface{}{
			"connections": connManager.Count(),
			"timestamp":   time.Now().Format(time.RFC3339),
		}
		observability.GetLogger().Info("stats requested", zap.Any("stats", stats))
	}).Methods("GET")

	return router
}
