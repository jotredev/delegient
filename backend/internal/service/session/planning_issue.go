package session

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// ProjectIssue reads one issue of a project's tracker, for planning.
func (s *Service) ProjectIssue(ctx context.Context, projectID domain.ProjectID, number int) (domain.Issue, error) {
	project, ok, err := s.store.GetProject(ctx, string(projectID))
	if err != nil {
		return domain.Issue{}, fmt.Errorf("project %s: %w", projectID, err)
	}
	if !ok {
		return domain.Issue{}, apierr.NotFound("PROJECT_NOT_FOUND", "Unknown project")
	}
	// The project's configured tracker, else the one its origin points at.
	intake := project.Config.TrackerIntake
	provider := intake.Provider
	if provider == "" {
		provider = domain.InferTrackerProvider(project.RepoOriginURL)
	}
	id, ok := s.trackerIDForIssue(ports.SpawnConfig{IssueID: domain.IssueID(strconv.Itoa(number)), TrackerProvider: provider}, project)
	if repo := strings.TrimSpace(intake.Repo); repo != "" && ok {
		id.Provider, id.Native = provider, fmt.Sprintf("%s#%d", repo, number)
	}
	if !ok || s.tracker == nil {
		return domain.Issue{}, apierr.Invalid("PLANNING_NO_TRACKER", "This project has no issue tracker", nil)
	}
	issue, err := s.tracker.Get(ctx, id)
	if err != nil {
		return domain.Issue{}, apierr.Invalid("PLANNING_ISSUE_UNAVAILABLE", "The issue could not be read: "+err.Error(), nil)
	}
	return issue, nil
}
