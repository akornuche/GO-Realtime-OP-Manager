package publisher

import (
	"context"
)

// Publisher defines the interface for publishing events to external systems
// This abstraction allows the event engine to be decoupled from the WebSocket server
type Publisher interface {
	// Publish sends a message to a specific topic
	// MUST handle slow consumers gracefully
	// MUST return error only for systemic failures, not individual subscriber issues
	Publish(ctx context.Context, topic string, message []byte) error

	// Close shuts down the publisher
	Close() error

	// Health checks if the publisher is operational
	Health(ctx context.Context) error
}
