// Package queue provides per-project FIFO job queues backed by SQLite.
// All state transitions go through the centralized state machine in state_machine.go.
package queue

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/udaypankhaniya/trangly/internal/api/sse"
	"github.com/udaypankhaniya/trangly/internal/domain"
	"github.com/udaypankhaniya/trangly/internal/infra/db"
)

// Manager maintains per-project FIFO queues backed by SQLite.
// After a crash, jobs that were executing are failed on startup.
type Manager struct {
	db          *db.DB
	broadcaster *sse.Broadcaster
	mu          sync.Mutex
	log         *slog.Logger
}

// NewManager creates a Manager and fails any jobs interrupted by the previous run.
func NewManager(database *db.DB, broadcaster *sse.Broadcaster) (*Manager, error) {
	m := &Manager{
		db:          database,
		broadcaster: broadcaster,
		log:         slog.Default().With("component", "queue"),
	}
	if err := m.recoverInterruptedJobs(); err != nil {
		return nil, fmt.Errorf("queue: recover interrupted jobs: %w", err)
	}
	return m, nil
}

// NextPendingAny returns the next pending job across all projects (oldest first).
func (m *Manager) NextPendingAny() (*domain.DeployJob, error) {
	rows, err := m.db.ListActiveJobs()
	if err != nil {
		return nil, fmt.Errorf("queue: list active jobs: %w", err)
	}
	for _, r := range rows {
		if r.Status == domain.StatusPending {
			return r.ToDomain(), nil
		}
	}
	return nil, nil
}

// ListActive returns all non-terminal jobs across all projects.
func (m *Manager) ListActive() ([]*domain.DeployJob, error) {
	rows, err := m.db.ListActiveJobs()
	if err != nil {
		return nil, fmt.Errorf("queue: list active: %w", err)
	}
	jobs := make([]*domain.DeployJob, 0, len(rows))
	for _, r := range rows {
		jobs = append(jobs, r.ToDomain())
	}
	return jobs, nil
}

// UpdateStatus transitions a job from its current status to the new status.
func (m *Manager) UpdateStatus(jobID, newStatus string) error {
	return m.transition(jobID, newStatus, func() error {
		return m.db.UpdateJobStatus(jobID, newStatus)
	})
}

// Hold transitions a pending job to the held state with a reason.
func (m *Manager) Hold(jobID, reason string) error {
	return m.transition(jobID, domain.StatusHeld, func() error {
		return m.db.UpdateJobHeld(jobID, reason, time.Now().UTC())
	})
}

// MarkStarted transitions a job to running and records the worker and start time.
func (m *Manager) MarkStarted(jobID string, workerID int) error {
	return m.transition(jobID, domain.StatusRunning, func() error {
		return m.db.UpdateJobStarted(jobID, workerID, time.Now().UTC())
	})
}

// MarkFinished transitions a job to a terminal state (success or failed).
func (m *Manager) MarkFinished(jobID, status, errMsg string) error {
	return m.transition(jobID, status, func() error {
		return m.db.UpdateJobFinished(jobID, status, errMsg, time.Now().UTC())
	})
}

// transition validates that jobID may move to newStatus, calls write to store
// the change, and publishes the new status to the dashboard.
func (m *Manager) transition(jobID, newStatus string, write func() error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	row, err := m.db.GetJob(jobID)
	if errors.Is(err, db.ErrNotFound) {
		return fmt.Errorf("queue: job %s not found", jobID)
	}
	if err != nil {
		return fmt.Errorf("queue: get job: %w", err)
	}
	if err := ValidateTransition(row.Status, newStatus); err != nil {
		return err
	}
	if err := write(); err != nil {
		return err
	}
	m.publishStatusChange(jobID, newStatus)
	return nil
}

// Cancel fails a pending or held job. Used by DELETE /api/queue/:job_id.
// Jobs that are already executing cannot be cancelled.
func (m *Manager) Cancel(jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	row, err := m.db.GetJob(jobID)
	if errors.Is(err, db.ErrNotFound) {
		return fmt.Errorf("queue: job %s not found", jobID)
	}
	if err != nil {
		return fmt.Errorf("queue: get job: %w", err)
	}
	if row.Status != domain.StatusPending && row.Status != domain.StatusHeld {
		return fmt.Errorf("queue: can only cancel pending or held jobs, got %q", row.Status)
	}
	if err := m.db.UpdateJobFinished(jobID, domain.StatusFailed, "cancelled by user", time.Now().UTC()); err != nil {
		return err
	}
	m.publishStatusChange(jobID, domain.StatusFailed)
	return nil
}

// recoverInterruptedJobs fails any job that was executing when the previous
// run stopped. Pending and held jobs are left for the scheduler.
func (m *Manager) recoverInterruptedJobs() error {
	rows, err := m.db.ListActiveJobs()
	if err != nil {
		return err
	}
	recovered := 0
	for _, r := range rows {
		if !domain.IsExecuting(r.Status) {
			continue
		}
		if err := m.db.UpdateJobFinished(r.ID, domain.StatusFailed,
			"interrupted by Trangly restart", time.Now().UTC()); err != nil {
			m.log.Warn("could not reset interrupted job", "job_id", r.ID, "err", err)
		}
		recovered++
	}
	if recovered > 0 {
		m.log.Info("failed jobs interrupted by previous run", "count", recovered)
	}
	return nil
}

// JobStatusEvent is the SSE payload published on every job status change.
type JobStatusEvent struct {
	Type      string `json:"type"`
	JobID     string `json:"job_id"`
	ProjectID string `json:"project_id"`
	Status    string `json:"status"`
	CommitSHA string `json:"commit_sha"`
	Branch    string `json:"branch"`
	Error     string `json:"error,omitempty"`
}

// publishStatusChange sends a dashboard SSE event for a job status change.
func (m *Manager) publishStatusChange(jobID, newStatus string) {
	if m.broadcaster == nil {
		return
	}
	row, err := m.db.GetJob(jobID)
	if err != nil {
		return
	}
	job := row.ToDomain()
	m.broadcaster.PublishJSON(sse.TopicDashboard, JobStatusEvent{
		Type:      "job_status",
		JobID:     job.ID,
		ProjectID: job.ProjectID,
		Status:    newStatus,
		CommitSHA: job.CommitSHA,
		Branch:    job.Branch,
		Error:     job.Error,
	})
}
