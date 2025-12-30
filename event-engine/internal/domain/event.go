package domain

import (
	"time"
)

// Event represents a real-time event flowing through the system
// This is the IMMUTABLE core contract for all events
type Event struct {
	// Core identification
	EventID   string    `json:"event_id"`
	EventType string    `json:"event_type"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
	TraceID   string    `json:"trace_id"`

	// Event data
	Payload map[string]any `json:"payload"`

	// Enrichment metadata (added during processing)
	Enrichments map[string]any `json:"enrichments,omitempty"`

	// Processing metadata
	ReceivedAt  time.Time `json:"received_at,omitempty"`
	ProcessedAt time.Time `json:"processed_at,omitempty"`
	Version     string    `json:"version,omitempty"`
}

// EventSubmission represents an incoming event submission request
type EventSubmission struct {
	EventType string         `json:"event_type"`
	Source    string         `json:"source,omitempty"`
	Payload   map[string]any `json:"payload"`
	TraceID   string         `json:"trace_id,omitempty"`
}

// Validate checks if the event submission is valid
func (e *EventSubmission) Validate() error {
	if e.EventType == "" {
		return ErrMissingEventType
	}
	if e.Payload == nil {
		return ErrMissingPayload
	}
	return nil
}

// RuleResult represents the outcome of rule evaluation
type RuleResult struct {
	RuleName  string         `json:"rule_name"`
	Triggered bool           `json:"triggered"`
	Severity  string         `json:"severity,omitempty"`
	Reason    string         `json:"reason,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	EvaluatedAt time.Time    `json:"evaluated_at"`
}

// ProcessingResult represents the complete result of event processing
type ProcessingResult struct {
	Event        *Event        `json:"event"`
	RuleResults  []RuleResult  `json:"rule_results"`
	JobsCreated  []string      `json:"jobs_created,omitempty"`
	Errors       []string      `json:"errors,omitempty"`
	ProcessingMS int64         `json:"processing_ms"`
}

// Domain errors
var (
	ErrMissingEventType = &ValidationError{Field: "event_type", Message: "event_type is required"}
	ErrMissingPayload   = &ValidationError{Field: "payload", Message: "payload is required"}
	ErrInvalidEvent     = &ValidationError{Field: "event", Message: "invalid event"}
)

// ValidationError represents a validation error
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}
