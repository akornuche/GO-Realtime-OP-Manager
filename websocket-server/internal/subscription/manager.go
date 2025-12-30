package subscription

import (
	"context"
	"sync"

	"github.com/enterprise/websocket-server/internal/observability"
	"go.uber.org/zap"
)

// Manager implements the SubscriptionManager interface
type Manager struct {
	// topic -> set of connection IDs
	topicSubscribers map[string]map[string]bool
	// connection ID -> set of topics
	connTopics map[string]map[string]bool
	mu         sync.RWMutex
	logger     *zap.Logger
}

// NewManager creates a new subscription manager
func NewManager() *Manager {
	return &Manager{
		topicSubscribers: make(map[string]map[string]bool),
		connTopics:       make(map[string]map[string]bool),
		logger:           observability.GetLogger(),
	}
}

// Subscribe adds a connection to a topic
func (m *Manager) Subscribe(ctx context.Context, connID, topic string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Add to topic -> connections mapping
	if _, exists := m.topicSubscribers[topic]; !exists {
		m.topicSubscribers[topic] = make(map[string]bool)
	}
	m.topicSubscribers[topic][connID] = true

	// Add to connection -> topics mapping
	if _, exists := m.connTopics[connID]; !exists {
		m.connTopics[connID] = make(map[string]bool)
	}
	m.connTopics[connID][topic] = true

	// Update metrics
	observability.ActiveSubscriptions.WithLabelValues(topic).Set(float64(len(m.topicSubscribers[topic])))
	observability.SubscriptionsTotal.WithLabelValues(topic, "subscribe").Inc()

	m.logger.Info("subscription added",
		zap.String("conn_id", connID),
		zap.String("topic", topic),
		zap.Int("topic_subscribers", len(m.topicSubscribers[topic])),
	)

	return nil
}

// Unsubscribe removes a connection from a topic
func (m *Manager) Unsubscribe(ctx context.Context, connID, topic string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Remove from topic -> connections mapping
	if subscribers, exists := m.topicSubscribers[topic]; exists {
		delete(subscribers, connID)
		if len(subscribers) == 0 {
			delete(m.topicSubscribers, topic)
			observability.ActiveSubscriptions.WithLabelValues(topic).Set(0)
		} else {
			observability.ActiveSubscriptions.WithLabelValues(topic).Set(float64(len(subscribers)))
		}
	}

	// Remove from connection -> topics mapping
	if topics, exists := m.connTopics[connID]; exists {
		delete(topics, topic)
		if len(topics) == 0 {
			delete(m.connTopics, connID)
		}
	}

	// Update metrics
	observability.SubscriptionsTotal.WithLabelValues(topic, "unsubscribe").Inc()

	m.logger.Info("subscription removed",
		zap.String("conn_id", connID),
		zap.String("topic", topic),
	)

	return nil
}

// GetSubscribers returns all connection IDs subscribed to a topic
func (m *Manager) GetSubscribers(ctx context.Context, topic string) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	subscribers, exists := m.topicSubscribers[topic]
	if !exists {
		return []string{}
	}

	connIDs := make([]string, 0, len(subscribers))
	for connID := range subscribers {
		connIDs = append(connIDs, connID)
	}

	return connIDs
}

// GetSubscriptions returns all topics a connection is subscribed to
func (m *Manager) GetSubscriptions(ctx context.Context, connID string) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	topics, exists := m.connTopics[connID]
	if !exists {
		return []string{}
	}

	topicList := make([]string, 0, len(topics))
	for topic := range topics {
		topicList = append(topicList, topic)
	}

	return topicList
}

// UnsubscribeAll removes all subscriptions for a connection
func (m *Manager) UnsubscribeAll(ctx context.Context, connID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Get all topics for this connection
	topics, exists := m.connTopics[connID]
	if !exists {
		return nil
	}

	// Remove from all topic mappings
	for topic := range topics {
		if subscribers, topicExists := m.topicSubscribers[topic]; topicExists {
			delete(subscribers, connID)
			if len(subscribers) == 0 {
				delete(m.topicSubscribers, topic)
				observability.ActiveSubscriptions.WithLabelValues(topic).Set(0)
			} else {
				observability.ActiveSubscriptions.WithLabelValues(topic).Set(float64(len(subscribers)))
			}
		}
		observability.SubscriptionsTotal.WithLabelValues(topic, "unsubscribe").Inc()
	}

	// Remove connection from mapping
	delete(m.connTopics, connID)

	m.logger.Info("all subscriptions removed",
		zap.String("conn_id", connID),
		zap.Int("topic_count", len(topics)),
	)

	return nil
}

// Close shuts down the subscription manager
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.logger.Info("closing subscription manager",
		zap.Int("total_topics", len(m.topicSubscribers)),
	)

	// Clear all subscriptions
	m.topicSubscribers = make(map[string]map[string]bool)
	m.connTopics = make(map[string]map[string]bool)

	m.logger.Info("subscription manager closed")

	return nil
}
