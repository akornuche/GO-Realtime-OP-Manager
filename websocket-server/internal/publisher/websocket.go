package publisher

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/enterprise/websocket-server/internal/domain"
	"go.uber.org/zap"
)

// WebSocketPublisher implements the event-engine Publisher interface
type WebSocketPublisher struct {
	broadcaster domain.Broadcaster
	logger      *zap.Logger
}

// NewWebSocketPublisher creates a new WebSocket publisher
func NewWebSocketPublisher(broadcaster domain.Broadcaster, logger *zap.Logger) *WebSocketPublisher {
	return &WebSocketPublisher{
		broadcaster: broadcaster,
		logger:      logger,
	}
}

// Publish sends a message to all subscribers of a topic
func (p *WebSocketPublisher) Publish(ctx context.Context, topic string, message []byte) error {
	// Parse the incoming message to add metadata
	var data map[string]interface{}
	if err := json.Unmarshal(message, &data); err != nil {
		p.logger.Error("failed to unmarshal message",
			zap.String("topic", topic),
			zap.Error(err),
		)
		return fmt.Errorf("invalid message format: %w", err)
	}

	// Wrap in ServerMessage format
	serverMsg := domain.ServerMessage{
		Type:      "message",
		Topic:     topic,
		Data:      data,
		Timestamp: time.Now(),
	}

	// Marshal to JSON
	msgBytes, err := json.Marshal(serverMsg)
	if err != nil {
		p.logger.Error("failed to marshal server message",
			zap.String("topic", topic),
			zap.Error(err),
		)
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	// Broadcast to all subscribers
	if err := p.broadcaster.Broadcast(ctx, topic, msgBytes); err != nil {
		p.logger.Error("failed to broadcast message",
			zap.String("topic", topic),
			zap.Error(err),
		)
		return fmt.Errorf("broadcast failed: %w", err)
	}

	p.logger.Debug("message published",
		zap.String("topic", topic),
		zap.Int("size", len(msgBytes)),
	)

	return nil
}

// Close shuts down the publisher
func (p *WebSocketPublisher) Close() error {
	p.logger.Info("closing WebSocket publisher")
	// Broadcaster is closed separately by the main application
	return nil
}

// Health checks the health of the publisher
func (p *WebSocketPublisher) Health(ctx context.Context) error {
	// Simple health check - could be extended to check broadcaster state
	return nil
}
