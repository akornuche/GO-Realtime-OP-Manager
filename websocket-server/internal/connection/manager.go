package connection

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/enterprise/websocket-server/internal/domain"
	"github.com/enterprise/websocket-server/internal/observability"
	"go.uber.org/zap"
)

var (
	ErrConnectionNotFound  = errors.New("connection not found")
	ErrMaxConnectionsLimit = errors.New("maximum connections limit reached")
)

// Manager implements the ConnectionManager interface
type Manager struct {
	connections map[string]*domain.Connection
	mu          sync.RWMutex
	maxConns    int
	logger      *zap.Logger
}

// NewManager creates a new connection manager
func NewManager(maxConnections int) *Manager {
	return &Manager{
		connections: make(map[string]*domain.Connection),
		maxConns:    maxConnections,
		logger:      observability.GetLogger(),
	}
}

// Register adds a new connection
func (m *Manager) Register(ctx context.Context, conn *domain.Connection) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Check connection limit
	if len(m.connections) >= m.maxConns {
		m.logger.Warn("max connections limit reached",
			zap.Int("current", len(m.connections)),
			zap.Int("max", m.maxConns),
		)
		return ErrMaxConnectionsLimit
	}

	// Add connection
	m.connections[conn.ID] = conn

	// Update metrics
	observability.ActiveConnections.Set(float64(len(m.connections)))
	observability.TotalConnections.Inc()

	m.logger.Info("connection registered",
		zap.String("conn_id", conn.ID),
		zap.Int("total_connections", len(m.connections)),
	)

	return nil
}

// Unregister removes a connection
func (m *Manager) Unregister(ctx context.Context, connID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	conn, exists := m.connections[connID]
	if !exists {
		return ErrConnectionNotFound
	}

	// Close the send channel
	close(conn.Send)

	// Remove from map
	delete(m.connections, connID)

	// Update metrics
	observability.ActiveConnections.Set(float64(len(m.connections)))

	m.logger.Info("connection unregistered",
		zap.String("conn_id", connID),
		zap.Int("total_connections", len(m.connections)),
		zap.Duration("connection_duration", time.Since(conn.ConnectedAt)),
	)

	return nil
}

// Get retrieves a connection by ID
func (m *Manager) Get(ctx context.Context, connID string) (*domain.Connection, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	conn, exists := m.connections[connID]
	if !exists {
		return nil, ErrConnectionNotFound
	}

	return conn, nil
}

// GetAll returns all active connections
func (m *Manager) GetAll(ctx context.Context) []*domain.Connection {
	m.mu.RLock()
	defer m.mu.RUnlock()

	connections := make([]*domain.Connection, 0, len(m.connections))
	for _, conn := range m.connections {
		connections = append(connections, conn)
	}

	return connections
}

// Count returns the number of active connections
func (m *Manager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return len(m.connections)
}

// Close shuts down the connection manager
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.logger.Info("closing connection manager",
		zap.Int("active_connections", len(m.connections)),
	)

	// Close all connections
	for connID, conn := range m.connections {
		// Close WebSocket connection
		if err := conn.Conn.Close(); err != nil {
			m.logger.Error("error closing connection",
				zap.String("conn_id", connID),
				zap.Error(err),
			)
		}

		// Close send channel
		close(conn.Send)
	}

	// Clear the map
	m.connections = make(map[string]*domain.Connection)

	// Update metrics
	observability.ActiveConnections.Set(0)

	m.logger.Info("connection manager closed")

	return nil
}
