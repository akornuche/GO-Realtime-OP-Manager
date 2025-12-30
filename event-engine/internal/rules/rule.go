package rules

import (
	"context"
	"github.com/enterprise/event-engine/internal/domain"
)

// Rule defines the interface for event evaluation rules
// Rules MUST be stateless and thread-safe
type Rule interface {
	// Name returns a unique identifier for this rule
	Name() string

	// Evaluate determines if the rule triggers for the given event
	// MUST be idempotent and safe for concurrent execution
	Evaluate(ctx context.Context, event *domain.Event) (*domain.RuleResult, error)

	// EventTypes returns the event types this rule handles
	// Empty slice means all event types
	EventTypes() []string
}

// Engine manages rule evaluation
type Engine interface {
	// RegisterRule adds a rule to the engine
	RegisterRule(rule Rule) error

	// Evaluate runs all applicable rules against an event
	Evaluate(ctx context.Context, event *domain.Event) ([]domain.RuleResult, error)

	// GetRules returns all registered rules
	GetRules() []Rule
}
