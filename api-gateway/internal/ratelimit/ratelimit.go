package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/enterprise/api-gateway/internal/observability"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"golang.org/x/time/rate"
)

var (
	ErrRateLimitExceeded = errors.New("rate limit exceeded")
)

// RateLimiter interface for rate limiting
type RateLimiter interface {
	Allow(ctx context.Context, key string) (bool, error)
	GetRemaining(ctx context.Context, key string) (int, error)
}

// InMemoryRateLimiter implements token bucket rate limiting in memory
type InMemoryRateLimiter struct {
	limiters map[string]*rate.Limiter
	limit    int
	burst    int
	logger   *zap.Logger
}

// NewInMemoryRateLimiter creates a new in-memory rate limiter
func NewInMemoryRateLimiter(limitPerMinute, burst int, logger *zap.Logger) *InMemoryRateLimiter {
	return &InMemoryRateLimiter{
		limiters: make(map[string]*rate.Limiter),
		limit:    limitPerMinute,
		burst:    burst,
		logger:   logger,
	}
}

// Allow checks if a request is allowed
func (r *InMemoryRateLimiter) Allow(ctx context.Context, key string) (bool, error) {
	limiter, exists := r.limiters[key]
	if !exists {
		// Create new limiter for this key
		limiter = rate.NewLimiter(rate.Limit(float64(r.limit)/60.0), r.burst)
		r.limiters[key] = limiter
	}

	allowed := limiter.Allow()
	if !allowed {
		observability.RateLimitedRequests.WithLabelValues(key, "").Inc()
	}

	return allowed, nil
}

// GetRemaining returns the remaining quota
func (r *InMemoryRateLimiter) GetRemaining(ctx context.Context, key string) (int, error) {
	limiter, exists := r.limiters[key]
	if !exists {
		return r.burst, nil
	}

	// Estimate remaining tokens
	remaining := int(limiter.Tokens())
	if remaining < 0 {
		remaining = 0
	}

	return remaining, nil
}

// RedisRateLimiter implements rate limiting using Redis
type RedisRateLimiter struct {
	client *redis.Client
	limit  int
	window time.Duration
	logger *zap.Logger
}

// NewRedisRateLimiter creates a new Redis-based rate limiter
func NewRedisRateLimiter(redisAddr, password string, db, limitPerMinute int, logger *zap.Logger) (*RedisRateLimiter, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: password,
		DB:       db,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	return &RedisRateLimiter{
		client: client,
		limit:  limitPerMinute,
		window: time.Minute,
		logger: logger,
	}, nil
}

// Allow checks if a request is allowed using sliding window algorithm
func (r *RedisRateLimiter) Allow(ctx context.Context, key string) (bool, error) {
	now := time.Now()
	windowStart := now.Add(-r.window)

	pipe := r.client.Pipeline()

	// Remove old entries
	pipe.ZRemRangeByScore(ctx, key, "0", fmt.Sprintf("%d", windowStart.UnixNano()))

	// Count requests in current window
	pipe.ZCard(ctx, key)

	// Add current request
	pipe.ZAdd(ctx, key, redis.Z{
		Score:  float64(now.UnixNano()),
		Member: now.UnixNano(),
	})

	// Set expiration
	pipe.Expire(ctx, key, r.window+time.Second)

	cmds, err := pipe.Exec(ctx)
	if err != nil {
		r.logger.Error("rate limit check failed", zap.Error(err))
		// Fail open - allow the request if Redis is down
		return true, err
	}

	// Get count from second command (ZCard)
	count := cmds[1].(*redis.IntCmd).Val()

	allowed := count < int64(r.limit)
	if !allowed {
		observability.RateLimitedRequests.WithLabelValues(key, "").Inc()
	}

	return allowed, nil
}

// GetRemaining returns the remaining quota
func (r *RedisRateLimiter) GetRemaining(ctx context.Context, key string) (int, error) {
	now := time.Now()
	windowStart := now.Add(-r.window)

	// Count requests in current window
	count, err := r.client.ZCount(ctx, key,
		fmt.Sprintf("%d", windowStart.UnixNano()),
		fmt.Sprintf("%d", now.UnixNano()),
	).Result()

	if err != nil {
		return 0, err
	}

	remaining := r.limit - int(count)
	if remaining < 0 {
		remaining = 0
	}

	observability.RateLimitRemaining.WithLabelValues(key).Set(float64(remaining))

	return remaining, nil
}

// Close closes the Redis connection
func (r *RedisRateLimiter) Close() error {
	return r.client.Close()
}
