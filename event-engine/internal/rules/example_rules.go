package rules

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/enterprise/event-engine/internal/domain"
	"go.uber.org/zap"
)

// HighValueTransactionRule triggers on high-value transactions
type HighValueTransactionRule struct {
	threshold float64
	logger    *zap.Logger
}

// NewHighValueTransactionRule creates a new high-value transaction rule
func NewHighValueTransactionRule(threshold float64, logger *zap.Logger) *HighValueTransactionRule {
	return &HighValueTransactionRule{
		threshold: threshold,
		logger:    logger,
	}
}

func (r *HighValueTransactionRule) Name() string {
	return "high_value_transaction"
}

func (r *HighValueTransactionRule) EventTypes() []string {
	return []string{"transaction.created", "transaction.updated"}
}

func (r *HighValueTransactionRule) Evaluate(ctx context.Context, event *domain.Event) (*domain.RuleResult, error) {
	result := &domain.RuleResult{
		RuleName:    r.Name(),
		Triggered:   false,
		EvaluatedAt: time.Now(),
	}

	// Extract amount from payload
	amount, ok := event.Payload["amount"].(float64)
	if !ok {
		// Try to convert from int
		if amountInt, ok := event.Payload["amount"].(int); ok {
			amount = float64(amountInt)
		} else {
			return result, nil // Skip if amount not found or wrong type
		}
	}

	if amount >= r.threshold {
		result.Triggered = true
		result.Severity = "high"
		result.Reason = fmt.Sprintf("Transaction amount %.2f exceeds threshold %.2f", amount, r.threshold)
		result.Metadata = map[string]any{
			"amount":    amount,
			"threshold": r.threshold,
		}

		r.logger.Info("high value transaction detected",
			zap.String("event_id", event.EventID),
			zap.Float64("amount", amount))
	}

	return result, nil
}

// VelocityCheckRule detects rapid successive events from the same source
type VelocityCheckRule struct {
	maxEventsPerMinute int
	logger             *zap.Logger
	// In production, this would use Redis or similar for distributed tracking
	eventCounts map[string][]time.Time
	mu          sync.RWMutex
}

// NewVelocityCheckRule creates a new velocity check rule
func NewVelocityCheckRule(maxEventsPerMinute int, logger *zap.Logger) *VelocityCheckRule {
	return &VelocityCheckRule{
		maxEventsPerMinute: maxEventsPerMinute,
		logger:             logger,
		eventCounts:        make(map[string][]time.Time),
	}
}

func (r *VelocityCheckRule) Name() string {
	return "velocity_check"
}

func (r *VelocityCheckRule) EventTypes() []string {
	return []string{} // Apply to all event types
}

func (r *VelocityCheckRule) Evaluate(ctx context.Context, event *domain.Event) (*domain.RuleResult, error) {
	result := &domain.RuleResult{
		RuleName:    r.Name(),
		Triggered:   false,
		EvaluatedAt: time.Now(),
	}

	// Extract user_id or similar identifier
	userID, ok := event.Payload["user_id"].(string)
	if !ok {
		return result, nil // Skip if no user_id
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Track event timestamp
	now := time.Now()
	oneMinuteAgo := now.Add(-1 * time.Minute)

	// Get recent events for this user
	recentEvents := r.eventCounts[userID]
	
	// Filter out events older than 1 minute
	filtered := make([]time.Time, 0)
	for _, t := range recentEvents {
		if t.After(oneMinuteAgo) {
			filtered = append(filtered, t)
		}
	}

	// Add current event
	filtered = append(filtered, now)
	r.eventCounts[userID] = filtered

	// Check if velocity threshold exceeded
	if len(filtered) > r.maxEventsPerMinute {
		result.Triggered = true
		result.Severity = "medium"
		result.Reason = fmt.Sprintf("User %s generated %d events in the last minute (threshold: %d)",
			userID, len(filtered), r.maxEventsPerMinute)
		result.Metadata = map[string]any{
			"user_id":      userID,
			"event_count":  len(filtered),
			"threshold":    r.maxEventsPerMinute,
		}

		r.logger.Warn("velocity threshold exceeded",
			zap.String("event_id", event.EventID),
			zap.String("user_id", userID),
			zap.Int("event_count", len(filtered)))
	}

	return result, nil
}

// SuspiciousPatternRule detects suspicious patterns in events
type SuspiciousPatternRule struct {
	logger *zap.Logger
}

// NewSuspiciousPatternRule creates a new suspicious pattern rule
func NewSuspiciousPatternRule(logger *zap.Logger) *SuspiciousPatternRule {
	return &SuspiciousPatternRule{
		logger: logger,
	}
}

func (r *SuspiciousPatternRule) Name() string {
	return "suspicious_pattern"
}

func (r *SuspiciousPatternRule) EventTypes() []string {
	return []string{"login.failed", "transaction.declined"}
}

func (r *SuspiciousPatternRule) Evaluate(ctx context.Context, event *domain.Event) (*domain.RuleResult, error) {
	result := &domain.RuleResult{
		RuleName:    r.Name(),
		Triggered:   false,
		EvaluatedAt: time.Now(),
	}

	// Check for suspicious indicators
	suspiciousScore := 0
	reasons := make([]string, 0)

	// Check for unusual IP
	if ip, ok := event.Payload["ip_address"].(string); ok {
		// In production, check against known bad IPs, geolocation, etc.
		if len(ip) == 0 {
			suspiciousScore += 10
			reasons = append(reasons, "missing IP address")
		}
	}

	// Check for unusual timing (e.g., middle of night)
	hour := event.Timestamp.Hour()
	if hour >= 2 && hour <= 5 {
		suspiciousScore += 5
		reasons = append(reasons, "unusual hour")
	}

	// Trigger if suspicious score is high enough
	if suspiciousScore >= 10 {
		result.Triggered = true
		result.Severity = "high"
		result.Reason = fmt.Sprintf("Suspicious pattern detected: %v", reasons)
		result.Metadata = map[string]any{
			"suspicious_score": suspiciousScore,
			"indicators":       reasons,
		}

		r.logger.Info("suspicious pattern detected",
			zap.String("event_id", event.EventID),
			zap.Int("score", suspiciousScore))
	}

	return result, nil
}
