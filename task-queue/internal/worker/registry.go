package worker

import (
	"errors"
	"fmt"
	"sync"
)

// DefaultRegistry is a thread-safe worker registry
type DefaultRegistry struct {
	workers map[string]Worker
	mu      sync.RWMutex
}

// NewRegistry creates a new worker registry
func NewRegistry() Registry {
	return &DefaultRegistry{
		workers: make(map[string]Worker),
	}
}

// Register adds a worker to the registry
func (r *DefaultRegistry) Register(worker Worker) error {
	if worker == nil {
		return errors.New("worker cannot be nil")
	}

	name := worker.Name()
	if name == "" {
		return errors.New("worker name cannot be empty")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.workers[name]; exists {
		return fmt.Errorf("worker %s already registered", name)
	}

	r.workers[name] = worker
	return nil
}

// GetWorker returns a worker capable of handling the given job type
func (r *DefaultRegistry) GetWorker(jobType string) Worker {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, worker := range r.workers {
		if worker.CanHandle(jobType) {
			return worker
		}
	}

	return nil
}

// ListWorkers returns all registered workers
func (r *DefaultRegistry) ListWorkers() []Worker {
	r.mu.RLock()
	defer r.mu.RUnlock()

	workers := make([]Worker, 0, len(r.workers))
	for _, worker := range r.workers {
		workers = append(workers, worker)
	}

	return workers
}
