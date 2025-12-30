package rules

import (
	"context"
	"fmt"
	"sync"

	"github.com/enterprise/event-engine/internal/domain"
	"go.uber.org/zap"
)

// DefaultEngine is a thread-safe rule engine implementation
type DefaultEngine struct {
	rules  []Rule
	mu     sync.RWMutex
	logger *zap.Logger
}

// NewEngine creates a new rule engine
func NewEngine(logger *zap.Logger) Engine {
	return &DefaultEngine{
		rules:  make([]Rule, 0),
		logger: logger,
	}
}

// RegisterRule adds a rule to the engine
func (e *DefaultEngine) RegisterRule(rule Rule) error {
	if rule == nil {
		return fmt.Errorf("rule cannot be nil")
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	// Check for duplicate rule names
	for _, r := range e.rules {
		if r.Name() == rule.Name() {
			return fmt.Errorf("rule %s already registered", rule.Name())
		}
	}

	e.rules = append(e.rules, rule)
	e.logger.Info("rule registered", zap.String("rule", rule.Name()))

	return nil
}

// Evaluate runs all applicable rules against an event
func (e *DefaultEngine) Evaluate(ctx context.Context, event *domain.Event) ([]domain.RuleResult, error) {
	e.mu.RLock()
	applicableRules := e.getApplicableRules(event.EventType)
	e.mu.RUnlock()

	if len(applicableRules) == 0 {
		e.logger.Debug("no applicable rules for event type",
			zap.String("event_type", event.EventType))
		return []domain.RuleResult{}, nil
	}

	results := make([]domain.RuleResult, 0, len(applicableRules))
	
	// Evaluate rules concurrently for performance
	type ruleEvalResult struct {
		result *domain.RuleResult
		err    error
	}

	resultsChan := make(chan ruleEvalResult, len(applicableRules))
	
	for _, rule := range applicableRules {
		rule := rule // Capture loop variable
		go func() {
			result, err := rule.Evaluate(ctx, event)
			resultsChan <- ruleEvalResult{result: result, err: err}
		}()
	}

	// Collect results
	var evaluationErrors []error
	for i := 0; i < len(applicableRules); i++ {
		select {
		case res := <-resultsChan:
			if res.err != nil {
				evaluationErrors = append(evaluationErrors, res.err)
				e.logger.Error("rule evaluation failed",
					zap.Error(res.err),
					zap.String("event_id", event.EventID))
			} else if res.result != nil {
				results = append(results, *res.result)
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	if len(evaluationErrors) > 0 {
		e.logger.Warn("some rules failed evaluation",
			zap.Int("failed_count", len(evaluationErrors)),
			zap.String("event_id", event.EventID))
	}

	return results, nil
}

// GetRules returns all registered rules
func (e *DefaultEngine) GetRules() []Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()

	rules := make([]Rule, len(e.rules))
	copy(rules, e.rules)
	return rules
}

// getApplicableRules returns rules that should evaluate this event type
func (e *DefaultEngine) getApplicableRules(eventType string) []Rule {
	applicable := make([]Rule, 0)

	for _, rule := range e.rules {
		eventTypes := rule.EventTypes()
		
		// Empty slice means the rule handles all event types
		if len(eventTypes) == 0 {
			applicable = append(applicable, rule)
			continue
		}

		// Check if event type matches
		for _, et := range eventTypes {
			if et == eventType {
				applicable = append(applicable, rule)
				break
			}
		}
	}

	return applicable
}
