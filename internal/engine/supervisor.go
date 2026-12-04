package engine

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
)

// Supervisor manages goroutine lifecycle for the engine.
// It tracks all active goroutines and provides a clean shutdown path.
// No pipeline logic belongs here.
type Supervisor struct {
	mu     sync.Mutex
	active map[string]bool // job IDs with a running goroutine
	wg     sync.WaitGroup
	log    *slog.Logger
}

// NewSupervisor creates a Supervisor.
func NewSupervisor() *Supervisor {
	return &Supervisor{
		active: make(map[string]bool),
		log:    slog.Default().With("component", "supervisor"),
	}
}

// Spawn starts fn in a goroutine tracked under jobID.
// Returns an error if jobID is already active.
func (s *Supervisor) Spawn(jobID string, fn func(ctx context.Context)) error {
	s.mu.Lock()
	if s.active[jobID] {
		s.mu.Unlock()
		return fmt.Errorf("supervisor: job %s is already running", jobID)
	}
	s.active[jobID] = true
	s.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.release(jobID)
		s.log.Info("goroutine spawned", "job_id", jobID)
		fn(context.Background())
		s.log.Info("goroutine finished", "job_id", jobID)
	}()
	return nil
}

// Drain waits for all active goroutines to exit, or until ctx is done.
func (s *Supervisor) Drain(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		s.log.Info("all goroutines exited cleanly")
	case <-ctx.Done():
		s.log.Warn("drain timeout — some goroutines may still be running")
	}
}

func (s *Supervisor) release(jobID string) {
	s.mu.Lock()
	delete(s.active, jobID)
	s.mu.Unlock()
}
