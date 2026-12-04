package app

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/udaypankhaniya/trangly/internal/domain"
	"github.com/udaypankhaniya/trangly/internal/infra/db"
)

// DeployService handles triggering and querying deployments.
// It may only enqueue jobs; execution is handled exclusively by the scheduler → engine path.
type DeployService struct {
	db      *db.DB
	logsDir string
	log     *slog.Logger
}

// NewDeployService creates a DeployService.
func NewDeployService(database *db.DB, logsDir string) *DeployService {
	return &DeployService{
		db:      database,
		logsDir: logsDir,
		log:     slog.Default().With("service", "deploy"),
	}
}

// Trigger creates a new pending DeployJob for the given project.
// It validates the project exists and returns the enqueued job.
func (s *DeployService) Trigger(projectID, commitSHA, branch string) (*domain.DeployJob, error) {
	// Validate project exists.
	_, err := s.db.GetProject(projectID)
	if errors.Is(err, db.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("deploy: get project: %w", err)
	}

	id, err := newID()
	if err != nil {
		return nil, err
	}

	logPath := filepath.Join(s.logsDir, id+".log")
	now := time.Now().UTC()

	row := &db.DeployJobRow{
		ID:             id,
		ProjectID:      projectID,
		CommitSHA:      commitSHA,
		Branch:         branch,
		Status:         domain.StatusPending,
		EstimateSource: domain.EstimateSourceBootstrap,
		LogPath:        &logPath,
		QueuedAt:       now,
	}
	if err := s.db.InsertJob(row); err != nil {
		return nil, fmt.Errorf("deploy: insert job: %w", err)
	}

	s.log.Info("deploy job enqueued", "job_id", id, "project_id", projectID, "sha", commitSHA[:min(7, len(commitSHA))])

	return row.ToDomain(), nil
}

// GetJob returns a single deploy job by ID.
func (s *DeployService) GetJob(id string) (*domain.DeployJob, error) {
	row, err := s.db.GetJob(id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("deploy: get job: %w", err)
	}
	return row.ToDomain(), nil
}

// ListDeploymentsAdvanced returns deploy jobs with server-side sorting, searching,
// filtering, and pagination. It uses the advanced JOIN query that resolves project names.
func (s *DeployService) ListDeploymentsAdvanced(params db.DeploymentQueryParams) (*domain.DeploymentListResult, error) {
	rows, total, err := s.db.ListDeploymentsAdvanced(params)
	if err != nil {
		return nil, fmt.Errorf("deploy: list advanced: %w", err)
	}
	jobs := make([]*domain.DeployJob, 0, len(rows))
	for _, r := range rows {
		j := r.DeployJobRow.ToDomain()
		j.ProjectName = r.ProjectName
		jobs = append(jobs, j)
	}
	return &domain.DeploymentListResult{
		Items:  jobs,
		Total:  total,
		Limit:  params.Limit,
		Offset: params.Offset,
	}, nil
}

// GetLastDeploy returns the most recent terminal deploy for a project, or ErrNotFound.
func (s *DeployService) GetLastDeploy(projectID string) (*domain.DeployJob, error) {
	row, err := s.db.GetLastDeployForProject(projectID)
	if err != nil {
		return nil, err
	}
	return row.ToDomain(), nil
}

// ListAllActive returns all jobs in non-terminal states (for queue API).
func (s *DeployService) ListAllActive() ([]*domain.DeployJob, error) {
	rows, err := s.db.ListActiveJobs()
	if err != nil {
		return nil, fmt.Errorf("deploy: list active: %w", err)
	}
	jobs := make([]*domain.DeployJob, 0, len(rows))
	for _, r := range rows {
		jobs = append(jobs, r.ToDomain())
	}
	return jobs, nil
}
