package worker

import (
	"context"
	"errors"
	"testing"

	"github.com/enterprise/task-queue/internal/domain"
)

type mockWorker struct {
	name       string
	canHandle  bool
	executeErr error
}

func (m *mockWorker) Name() string                                      { return m.name }
func (m *mockWorker) CanHandle(jobType string) bool                     { return m.canHandle }
func (m *mockWorker) Execute(ctx context.Context, job *domain.Job) error { return m.executeErr }

func TestDefaultRegistry_Register(t *testing.T) {
	t.Run("successfully registers worker", func(t *testing.T) {
		registry := NewRegistry()
		worker := &mockWorker{name: "test_worker"}

		err := registry.Register(worker)
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}

		workers := registry.ListWorkers()
		if len(workers) != 1 {
			t.Errorf("expected 1 worker, got %d", len(workers))
		}
	})

	t.Run("fails to register duplicate worker", func(t *testing.T) {
		registry := NewRegistry()
		worker := &mockWorker{name: "test_worker"}

		_ = registry.Register(worker)
		err := registry.Register(worker)

		if err == nil {
			t.Error("expected error for duplicate registration, got nil")
		}
	})

	t.Run("fails to register nil worker", func(t *testing.T) {
		registry := NewRegistry()
		err := registry.Register(nil)

		if err == nil {
			t.Error("expected error for nil worker, got nil")
		}
	})
}

func TestDefaultRegistry_GetWorker(t *testing.T) {
	t.Run("returns worker that can handle job type", func(t *testing.T) {
		registry := NewRegistry()
		worker := &mockWorker{name: "test_worker", canHandle: true}
		_ = registry.Register(worker)

		result := registry.GetWorker("some_job_type")
		if result == nil {
			t.Error("expected worker, got nil")
		}
	})

	t.Run("returns nil when no worker can handle job type", func(t *testing.T) {
		registry := NewRegistry()
		worker := &mockWorker{name: "test_worker", canHandle: false}
		_ = registry.Register(worker)

		result := registry.GetWorker("some_job_type")
		if result != nil {
			t.Error("expected nil, got worker")
		}
	})
}

func TestExampleWorker_CanHandle(t *testing.T) {
	worker := &ExampleWorker{}

	tests := []struct {
		jobType string
		want    bool
	}{
		{"send_alert", true},
		{"process_event", true},
		{"unknown_type", false},
	}

	for _, tt := range tests {
		t.Run(tt.jobType, func(t *testing.T) {
			if got := worker.CanHandle(tt.jobType); got != tt.want {
				t.Errorf("CanHandle(%s) = %v, want %v", tt.jobType, got, tt.want)
			}
		})
	}
}
