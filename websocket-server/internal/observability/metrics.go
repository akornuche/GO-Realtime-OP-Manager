package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// Connection metrics
	ActiveConnections = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "ws_server_active_connections",
		Help: "Number of active WebSocket connections",
	})

	TotalConnections = promauto.NewCounter(prometheus.CounterOpts{
		Name: "ws_server_connections_total",
		Help: "Total number of WebSocket connections established",
	})

	DisconnectionsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ws_server_disconnections_total",
		Help: "Total number of disconnections by reason",
	}, []string{"reason"}) // "normal", "slow_consumer", "error", "ping_timeout"

	// Subscription metrics
	ActiveSubscriptions = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "ws_server_active_subscriptions",
		Help: "Number of active subscriptions by topic",
	}, []string{"topic"})

	SubscriptionsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ws_server_subscriptions_total",
		Help: "Total number of subscription events",
	}, []string{"topic", "action"}) // action: "subscribe", "unsubscribe"

	// Message metrics
	MessagesSent = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ws_server_messages_sent_total",
		Help: "Total number of messages sent to clients",
	}, []string{"topic"})

	MessagesDropped = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ws_server_messages_dropped_total",
		Help: "Total number of messages dropped",
	}, []string{"topic", "reason"}) // reason: "slow_consumer", "buffer_full", "disconnected"

	MessagesReceived = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ws_server_messages_received_total",
		Help: "Total number of messages received from clients",
	}, []string{"type"}) // type: "subscribe", "unsubscribe", "ping"

	MessageSendDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "ws_server_message_send_duration_seconds",
		Help:    "Time to send a message to a client",
		Buckets: prometheus.DefBuckets,
	}, []string{"topic"})

	// Broadcast metrics
	BroadcastDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "ws_server_broadcast_duration_seconds",
		Help:    "Time to broadcast a message to all subscribers",
		Buckets: prometheus.DefBuckets,
	}, []string{"topic"})

	BroadcastSubscribers = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "ws_server_broadcast_subscribers",
		Help:    "Number of subscribers reached in a broadcast",
		Buckets: []float64{1, 5, 10, 50, 100, 500, 1000, 5000, 10000},
	}, []string{"topic"})

	// Buffer metrics
	ConnectionBufferUsage = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "ws_server_connection_buffer_usage",
		Help:    "Connection send buffer usage percentage",
		Buckets: []float64{0.1, 0.25, 0.5, 0.75, 0.9, 0.95, 1.0},
	}, []string{"conn_id"})

	SlowConsumersDetected = promauto.NewCounter(prometheus.CounterOpts{
		Name: "ws_server_slow_consumers_detected_total",
		Help: "Total number of slow consumers detected and disconnected",
	})

	// HTTP API metrics
	PublishRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ws_server_publish_requests_total",
		Help: "Total number of publish requests received",
	}, []string{"topic", "status"}) // status: "success", "error"
)
