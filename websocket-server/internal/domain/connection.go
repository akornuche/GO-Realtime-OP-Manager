package domain

import (
	"context"
	"time"

	"github.com/gorilla/websocket"
)

// Connection represents a WebSocket client connection
type Connection struct {
	ID            string
	Conn          *websocket.Conn
	Send          chan []byte // Bounded channel for outgoing messages
	Subscriptions map[string]bool
	ConnectedAt   time.Time
	LastActivity  time.Time
}

// ConnectionManager manages WebSocket connections
type ConnectionManager interface {
	// Register adds a new connection
	Register(ctx context.Context, conn *Connection) error

	// Unregister removes a connection
	Unregister(ctx context.Context, connID string) error

	// Get retrieves a connection by ID
	Get(ctx context.Context, connID string) (*Connection, error)

	// GetAll returns all active connections
	GetAll(ctx context.Context) []*Connection

	// Count returns the number of active connections
	Count() int

	// Close shuts down the connection manager
	Close() error
}

// Message represents a message to be sent to clients
type Message struct {
	Topic     string
	Payload   []byte
	Timestamp time.Time
}

// ClientMessage represents a message received from a client
type ClientMessage struct {
	Type    string                 `json:"type"`    // "subscribe", "unsubscribe", "ping"
	Topic   string                 `json:"topic"`   // Topic to subscribe/unsubscribe
	Data    map[string]interface{} `json:"data"`    // Additional data
	TraceID string                 `json:"trace_id"`
}

// ServerMessage represents a message sent to a client
type ServerMessage struct {
	Type      string                 `json:"type"`       // "message", "subscribed", "unsubscribed", "error", "pong"
	Topic     string                 `json:"topic"`      // Topic of the message
	Data      map[string]interface{} `json:"data"`       // Message payload
	Timestamp time.Time              `json:"timestamp"`  // Server timestamp
	TraceID   string                 `json:"trace_id"`   // For tracing
}

// SubscriptionManager manages topic subscriptions
type SubscriptionManager interface {
	// Subscribe adds a connection to a topic
	Subscribe(ctx context.Context, connID, topic string) error

	// Unsubscribe removes a connection from a topic
	Unsubscribe(ctx context.Context, connID, topic string) error

	// GetSubscribers returns all connection IDs subscribed to a topic
	GetSubscribers(ctx context.Context, topic string) []string

	// GetSubscriptions returns all topics a connection is subscribed to
	GetSubscriptions(ctx context.Context, connID string) []string

	// UnsubscribeAll removes all subscriptions for a connection
	UnsubscribeAll(ctx context.Context, connID string) error

	// Close shuts down the subscription manager
	Close() error
}

// Broadcaster handles message broadcasting to subscribers
type Broadcaster interface {
	// Broadcast sends a message to all subscribers of a topic
	Broadcast(ctx context.Context, topic string, message []byte) error

	// BroadcastToConnection sends a message to a specific connection
	BroadcastToConnection(ctx context.Context, connID string, message []byte) error

	// Start begins the broadcaster's processing loop
	Start(ctx context.Context) error

	// Close shuts down the broadcaster
	Close() error
}
