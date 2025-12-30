package broadcaster

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/enterprise/websocket-server/internal/domain"
	"github.com/enterprise/websocket-server/internal/observability"
	"go.uber.org/zap"
)

// Broadcaster implements message broadcasting to subscribers
type Broadcaster struct {
	connManager domain.ConnectionManager
	subManager  domain.SubscriptionManager
	messages    chan *broadcastJob
	workers     int
	bufferSize  int
	logger      *zap.Logger
	wg          sync.WaitGroup
	ctx         context.Context
	cancel      context.CancelFunc
}

// broadcastJob represents a broadcast task
type broadcastJob struct {
	topic     string
	message   []byte
	timestamp time.Time
}

// NewBroadcaster creates a new broadcaster
func NewBroadcaster(
	connManager domain.ConnectionManager,
	subManager domain.SubscriptionManager,
	workers int,
	bufferSize int,
) *Broadcaster {
	ctx, cancel := context.WithCancel(context.Background())

	return &Broadcaster{
		connManager: connManager,
		subManager:  subManager,
		messages:    make(chan *broadcastJob, bufferSize),
		workers:     workers,
		bufferSize:  bufferSize,
		logger:      observability.GetLogger(),
		ctx:         ctx,
		cancel:      cancel,
	}
}

// Start begins the broadcaster's processing loop
func (b *Broadcaster) Start(ctx context.Context) error {
	b.logger.Info("starting broadcaster",
		zap.Int("workers", b.workers),
		zap.Int("buffer_size", b.bufferSize),
	)

	// Start worker pool
	for i := 0; i < b.workers; i++ {
		b.wg.Add(1)
		go b.worker(i)
	}

	b.logger.Info("broadcaster started")
	return nil
}

// worker processes broadcast jobs from the queue
func (b *Broadcaster) worker(id int) {
	defer b.wg.Done()

	b.logger.Info("broadcast worker started", zap.Int("worker_id", id))

	for {
		select {
		case <-b.ctx.Done():
			b.logger.Info("broadcast worker stopping", zap.Int("worker_id", id))
			return

		case job, ok := <-b.messages:
			if !ok {
				b.logger.Info("broadcast channel closed, worker stopping", zap.Int("worker_id", id))
				return
			}

			// Process the broadcast job
			b.processBroadcast(job)
		}
	}
}

// processBroadcast sends a message to all subscribers of a topic
func (b *Broadcaster) processBroadcast(job *broadcastJob) {
	start := time.Now()

	// Get all subscribers for the topic
	subscribers := b.subManager.GetSubscribers(b.ctx, job.topic)
	subscriberCount := len(subscribers)

	if subscriberCount == 0 {
		b.logger.Debug("no subscribers for topic",
			zap.String("topic", job.topic),
		)
		return
	}

	b.logger.Debug("broadcasting message",
		zap.String("topic", job.topic),
		zap.Int("subscribers", subscriberCount),
	)

	// Send message to each subscriber
	sent := 0
	dropped := 0

	for _, connID := range subscribers {
		conn, err := b.connManager.Get(b.ctx, connID)
		if err != nil {
			// Connection no longer exists
			b.logger.Warn("connection not found during broadcast",
				zap.String("conn_id", connID),
				zap.String("topic", job.topic),
			)
			observability.MessagesDropped.WithLabelValues(job.topic, "disconnected").Inc()
			dropped++
			continue
		}

		// Try to send message to connection's send buffer
		select {
		case conn.Send <- job.message:
			// Message sent successfully
			sent++
			observability.MessagesSent.WithLabelValues(job.topic).Inc()

		default:
			// Send buffer is full - slow consumer
			b.logger.Warn("slow consumer detected, dropping message",
				zap.String("conn_id", connID),
				zap.String("topic", job.topic),
				zap.Int("buffer_size", cap(conn.Send)),
			)
			observability.MessagesDropped.WithLabelValues(job.topic, "buffer_full").Inc()
			observability.SlowConsumersDetected.Inc()
			dropped++

			// Note: Actual disconnection will be handled by the connection handler
		}
	}

	// Record metrics
	duration := time.Since(start)
	observability.BroadcastDuration.WithLabelValues(job.topic).Observe(duration.Seconds())
	observability.BroadcastSubscribers.WithLabelValues(job.topic).Observe(float64(subscriberCount))

	b.logger.Debug("broadcast completed",
		zap.String("topic", job.topic),
		zap.Int("sent", sent),
		zap.Int("dropped", dropped),
		zap.Duration("duration", duration),
	)
}

// Broadcast sends a message to all subscribers of a topic
func (b *Broadcaster) Broadcast(ctx context.Context, topic string, message []byte) error {
	job := &broadcastJob{
		topic:     topic,
		message:   message,
		timestamp: time.Now(),
	}

	select {
	case b.messages <- job:
		return nil

	case <-ctx.Done():
		return ctx.Err()

	default:
		// Broadcast queue is full
		b.logger.Error("broadcast queue full, dropping message",
			zap.String("topic", topic),
			zap.Int("queue_size", len(b.messages)),
			zap.Int("queue_capacity", cap(b.messages)),
		)
		observability.MessagesDropped.WithLabelValues(topic, "queue_full").Inc()
		return fmt.Errorf("broadcast queue full")
	}
}

// BroadcastToConnection sends a message to a specific connection
func (b *Broadcaster) BroadcastToConnection(ctx context.Context, connID string, message []byte) error {
	conn, err := b.connManager.Get(ctx, connID)
	if err != nil {
		return fmt.Errorf("connection not found: %w", err)
	}

	select {
	case conn.Send <- message:
		observability.MessagesSent.WithLabelValues("direct").Inc()
		return nil

	case <-ctx.Done():
		return ctx.Err()

	default:
		// Send buffer is full
		observability.MessagesDropped.WithLabelValues("direct", "buffer_full").Inc()
		return fmt.Errorf("connection send buffer full")
	}
}

// Close shuts down the broadcaster
func (b *Broadcaster) Close() error {
	b.logger.Info("closing broadcaster")

	// Signal workers to stop
	b.cancel()

	// Close the message channel
	close(b.messages)

	// Wait for all workers to finish
	b.wg.Wait()

	b.logger.Info("broadcaster closed")
	return nil
}
