package handler

import (
	"context"
	"encoding/json"
	"time"

	"github.com/enterprise/websocket-server/internal/domain"
	"github.com/enterprise/websocket-server/internal/observability"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

// ConnectionHandler handles a single WebSocket connection
type ConnectionHandler struct {
	conn        *domain.Connection
	connManager domain.ConnectionManager
	subManager  domain.SubscriptionManager
	broadcaster domain.Broadcaster
	config      *HandlerConfig
	logger      *zap.Logger
}

// HandlerConfig holds configuration for connection handlers
type HandlerConfig struct {
	PingInterval     time.Duration
	PongWait         time.Duration
	WriteWait        time.Duration
	MaxMessageSize   int64
	SlowConsumerWait time.Duration
}

// NewConnectionHandler creates a new connection handler
func NewConnectionHandler(
	conn *domain.Connection,
	connManager domain.ConnectionManager,
	subManager domain.SubscriptionManager,
	broadcaster domain.Broadcaster,
	config *HandlerConfig,
	logger *zap.Logger,
) *ConnectionHandler {
	return &ConnectionHandler{
		conn:        conn,
		connManager: connManager,
		subManager:  subManager,
		broadcaster: broadcaster,
		config:      config,
		logger:      logger,
	}
}

// Handle manages the connection lifecycle
func (h *ConnectionHandler) Handle(ctx context.Context) {
	// Start goroutines for reading and writing
	go h.writePump(ctx)
	go h.readPump(ctx)
}

// readPump handles incoming messages from the client
func (h *ConnectionHandler) readPump(ctx context.Context) {
	defer func() {
		h.cleanup(ctx, "read_complete")
	}()

	// Configure connection
	h.conn.Conn.SetReadDeadline(time.Now().Add(h.config.PongWait))
	h.conn.Conn.SetPongHandler(func(string) error {
		h.conn.Conn.SetReadDeadline(time.Now().Add(h.config.PongWait))
		h.conn.LastActivity = time.Now()
		return nil
	})
	h.conn.Conn.SetReadLimit(h.config.MaxMessageSize)

	for {
		select {
		case <-ctx.Done():
			h.logger.Info("read pump stopping due to context cancellation",
				zap.String("conn_id", h.conn.ID),
			)
			return

		default:
			// Read message from client
			_, message, err := h.conn.Conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
					h.logger.Warn("unexpected close error",
						zap.String("conn_id", h.conn.ID),
						zap.Error(err),
					)
					observability.DisconnectionsTotal.WithLabelValues("error").Inc()
				} else {
					h.logger.Info("connection closed",
						zap.String("conn_id", h.conn.ID),
					)
					observability.DisconnectionsTotal.WithLabelValues("normal").Inc()
				}
				return
			}

			// Update last activity
			h.conn.LastActivity = time.Now()

			// Process the message
			h.handleClientMessage(ctx, message)
		}
	}
}

// writePump handles outgoing messages to the client
func (h *ConnectionHandler) writePump(ctx context.Context) {
	ticker := time.NewTicker(h.config.PingInterval)
	defer func() {
		ticker.Stop()
		h.cleanup(ctx, "write_complete")
	}()

	for {
		select {
		case <-ctx.Done():
			h.logger.Info("write pump stopping due to context cancellation",
				zap.String("conn_id", h.conn.ID),
			)
			return

		case message, ok := <-h.conn.Send:
			// Set write deadline
			h.conn.Conn.SetWriteDeadline(time.Now().Add(h.config.WriteWait))

			if !ok {
				// Channel closed, connection is being terminated
				h.conn.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				h.logger.Info("send channel closed, terminating connection",
					zap.String("conn_id", h.conn.ID),
				)
				return
			}

			// Send the message
			start := time.Now()
			if err := h.conn.Conn.WriteMessage(websocket.TextMessage, message); err != nil {
				h.logger.Error("error writing message",
					zap.String("conn_id", h.conn.ID),
					zap.Error(err),
				)
				observability.DisconnectionsTotal.WithLabelValues("write_error").Inc()
				return
			}

			// Record send duration
			observability.MessageSendDuration.WithLabelValues("unknown").Observe(time.Since(start).Seconds())

			// Check buffer usage for slow consumer detection
			bufferUsage := float64(len(h.conn.Send)) / float64(cap(h.conn.Send))
			if bufferUsage > 0.9 {
				h.logger.Warn("connection buffer nearly full",
					zap.String("conn_id", h.conn.ID),
					zap.Float64("buffer_usage", bufferUsage),
				)
			}

		case <-ticker.C:
			// Send ping
			h.conn.Conn.SetWriteDeadline(time.Now().Add(h.config.WriteWait))
			if err := h.conn.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				h.logger.Warn("ping failed, closing connection",
					zap.String("conn_id", h.conn.ID),
					zap.Error(err),
				)
				observability.DisconnectionsTotal.WithLabelValues("ping_timeout").Inc()
				return
			}
		}
	}
}

// handleClientMessage processes incoming client messages
func (h *ConnectionHandler) handleClientMessage(ctx context.Context, message []byte) {
	var clientMsg domain.ClientMessage
	if err := json.Unmarshal(message, &clientMsg); err != nil {
		h.logger.Warn("invalid client message format",
			zap.String("conn_id", h.conn.ID),
			zap.Error(err),
		)
		h.sendError(ctx, "invalid message format", "")
		return
	}

	observability.MessagesReceived.WithLabelValues(clientMsg.Type).Inc()

	h.logger.Debug("received client message",
		zap.String("conn_id", h.conn.ID),
		zap.String("type", clientMsg.Type),
		zap.String("topic", clientMsg.Topic),
	)

	switch clientMsg.Type {
	case "subscribe":
		h.handleSubscribe(ctx, &clientMsg)
	case "unsubscribe":
		h.handleUnsubscribe(ctx, &clientMsg)
	case "ping":
		h.handlePing(ctx, &clientMsg)
	default:
		h.logger.Warn("unknown message type",
			zap.String("conn_id", h.conn.ID),
			zap.String("type", clientMsg.Type),
		)
		h.sendError(ctx, "unknown message type", clientMsg.TraceID)
	}
}

// handleSubscribe processes a subscription request
func (h *ConnectionHandler) handleSubscribe(ctx context.Context, msg *domain.ClientMessage) {
	if msg.Topic == "" {
		h.sendError(ctx, "topic is required", msg.TraceID)
		return
	}

	// Add subscription
	if err := h.subManager.Subscribe(ctx, h.conn.ID, msg.Topic); err != nil {
		h.logger.Error("failed to subscribe",
			zap.String("conn_id", h.conn.ID),
			zap.String("topic", msg.Topic),
			zap.Error(err),
		)
		h.sendError(ctx, "subscription failed", msg.TraceID)
		return
	}

	// Update connection's subscription map
	h.conn.Subscriptions[msg.Topic] = true

	// Send confirmation
	response := domain.ServerMessage{
		Type:      "subscribed",
		Topic:     msg.Topic,
		Timestamp: time.Now(),
		TraceID:   msg.TraceID,
	}

	h.sendMessage(ctx, &response)

	h.logger.Info("subscription added",
		zap.String("conn_id", h.conn.ID),
		zap.String("topic", msg.Topic),
	)
}

// handleUnsubscribe processes an unsubscription request
func (h *ConnectionHandler) handleUnsubscribe(ctx context.Context, msg *domain.ClientMessage) {
	if msg.Topic == "" {
		h.sendError(ctx, "topic is required", msg.TraceID)
		return
	}

	// Remove subscription
	if err := h.subManager.Unsubscribe(ctx, h.conn.ID, msg.Topic); err != nil {
		h.logger.Error("failed to unsubscribe",
			zap.String("conn_id", h.conn.ID),
			zap.String("topic", msg.Topic),
			zap.Error(err),
		)
		h.sendError(ctx, "unsubscription failed", msg.TraceID)
		return
	}

	// Update connection's subscription map
	delete(h.conn.Subscriptions, msg.Topic)

	// Send confirmation
	response := domain.ServerMessage{
		Type:      "unsubscribed",
		Topic:     msg.Topic,
		Timestamp: time.Now(),
		TraceID:   msg.TraceID,
	}

	h.sendMessage(ctx, &response)

	h.logger.Info("subscription removed",
		zap.String("conn_id", h.conn.ID),
		zap.String("topic", msg.Topic),
	)
}

// handlePing processes a ping request
func (h *ConnectionHandler) handlePing(ctx context.Context, msg *domain.ClientMessage) {
	response := domain.ServerMessage{
		Type:      "pong",
		Timestamp: time.Now(),
		TraceID:   msg.TraceID,
	}

	h.sendMessage(ctx, &response)
}

// sendMessage sends a server message to the client
func (h *ConnectionHandler) sendMessage(ctx context.Context, msg *domain.ServerMessage) {
	msgBytes, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("failed to marshal server message",
			zap.String("conn_id", h.conn.ID),
			zap.Error(err),
		)
		return
	}

	// Try to send, but don't block
	select {
	case h.conn.Send <- msgBytes:
		// Sent successfully
	case <-time.After(h.config.SlowConsumerWait):
		h.logger.Warn("slow consumer timeout, message dropped",
			zap.String("conn_id", h.conn.ID),
			zap.String("msg_type", msg.Type),
		)
		observability.MessagesDropped.WithLabelValues("control", "slow_consumer").Inc()
	}
}

// sendError sends an error message to the client
func (h *ConnectionHandler) sendError(ctx context.Context, errorMsg, traceID string) {
	response := domain.ServerMessage{
		Type: "error",
		Data: map[string]interface{}{
			"error": errorMsg,
		},
		Timestamp: time.Now(),
		TraceID:   traceID,
	}

	h.sendMessage(ctx, &response)
}

// cleanup handles connection cleanup
func (h *ConnectionHandler) cleanup(ctx context.Context, reason string) {
	h.logger.Info("cleaning up connection",
		zap.String("conn_id", h.conn.ID),
		zap.String("reason", reason),
	)

	// Remove all subscriptions
	if err := h.subManager.UnsubscribeAll(ctx, h.conn.ID); err != nil {
		h.logger.Error("failed to remove subscriptions during cleanup",
			zap.String("conn_id", h.conn.ID),
			zap.Error(err),
		)
	}

	// Unregister connection
	if err := h.connManager.Unregister(ctx, h.conn.ID); err != nil {
		h.logger.Error("failed to unregister connection",
			zap.String("conn_id", h.conn.ID),
			zap.Error(err),
		)
	}

	// Close WebSocket connection
	if err := h.conn.Conn.Close(); err != nil {
		h.logger.Error("error closing WebSocket connection",
			zap.String("conn_id", h.conn.ID),
			zap.Error(err),
		)
	}

	h.logger.Info("connection cleanup complete",
		zap.String("conn_id", h.conn.ID),
		zap.Duration("connection_lifetime", time.Since(h.conn.ConnectedAt)),
	)
}
