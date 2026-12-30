package session

import (
	"context"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
)

// ProjectTrackerRepo is where a project's issues live: the tracker it was
// configured with, else the one its origin points at.
func (s *Service) ProjectTrackerRepo(ctx context.Context, projectID domain.ProjectID) (domain.TrackerRepo, error) {
	project, ok, err := s.store.GetProject(ctx, string(projectID))
	if err != nil {
		return domain.TrackerRepo{}, fmt.Errorf("project %s: %w", projectID, err)
	}
	if !ok {
		return domain.TrackerRepo{}, apierr.NotFound("PROJECT_NOT_FOUND", "Unknown project")
	}
	intake := project.Config.TrackerIntake
	provider := intake.Provider
	if provider == "" {
		provider = domain.InferTrackerProvider(project.RepoOriginURL)
	}
	resolved, host, repo, ok := s.repoForTracker(project, provider)
	if configured := strings.TrimSpace(intake.Repo); configured != "" {
		if provider == "" {
			provider = domain.TrackerProviderGitHub
		}
		if resolved != provider {
			host = ""
		}
		return domain.TrackerRepo{Provider: provider, Native: configured, Host: host}, nil
	}
	if !ok {
		return domain.TrackerRepo{}, apierr.Invalid("PLANNING_NO_TRACKER", "This project has no issue tracker", nil)
	}
	return domain.TrackerRepo{Provider: resolved, Native: repo, Host: host}, nil
}

// ProjectIssue reads one issue of a project's tracker, for planning.
func (s *Service) ProjectIssue(ctx context.Context, projectID domain.ProjectID, number int) (domain.Issue, error) {
	repo, err := s.ProjectTrackerRepo(ctx, projectID)
	if err != nil {
		return domain.Issue{}, err
	}
	if s.tracker == nil {
		return domain.Issue{}, apierr.Invalid("PLANNING_NO_TRACKER", "This project has no issue tracker", nil)
	}
	issue, err := s.tracker.Get(ctx, domain.TrackerID{Provider: repo.Provider, Native: fmt.Sprintf("%s#%d", repo.Native, number), Host: repo.Host})
	if err != nil {
		return domain.Issue{}, apierr.Invalid("PLANNING_ISSUE_UNAVAILABLE", "The issue could not be read: "+err.Error(), nil)
	}
	return issue, nil
}
