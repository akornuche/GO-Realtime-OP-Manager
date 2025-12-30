package publisher

import (
	"context"
	"sync"

	"go.uber.org/zap"
)

// InMemoryPublisher is a simple in-memory publisher for Phase 2
// Phase 3 will replace this with actual WebSocket integration
type InMemoryPublisher struct {
	logger *zap.Logger
	mu     sync.RWMutex
}

// NewInMemoryPublisher creates a new in-memory publisher
func NewInMemoryPublisher(logger *zap.Logger) *InMemoryPublisher {
	return &InMemoryPublisher{
		logger: logger,
	}
}

// Publish logs the message (placeholder for Phase 3)
func (p *InMemoryPublisher) Publish(ctx context.Context, topic string, message []byte) error {
	p.logger.Info("publishing message",
		zap.String("topic", topic),
		zap.Int("message_size", len(message)))
	
	// In Phase 3, this will send to WebSocket connections
	return nil
}

// Close shuts down the publisher
func (p *InMemoryPublisher) Close() error {
	p.logger.Info("closing in-memory publisher")
	return nil
}

// Health checks if the publisher is operational
func (p *InMemoryPublisher) Health(ctx context.Context) error {
	return nil
}
