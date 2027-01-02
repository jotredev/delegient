package planning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// IssueTracker reads and opens the issues of a project's tracker.
type IssueTracker interface {
	ports.IssueCreator
	Get(ctx context.Context, id domain.TrackerID) (domain.Issue, error)
	List(ctx context.Context, repo domain.TrackerRepo, filter domain.ListFilter) ([]domain.Issue, error)
}

// IssuesInput names the ideas to publish. Preview only says what would happen.
type IssuesInput struct {
	IdeaIDs []string
	Preview bool
	// Fingerprints are those of the preview the person confirms, by idea id.
	Fingerprints map[string]string
}

// Issue creation failures, by what the person can expect of them.
const (
	// IssueRejected: the tracker refused, so nothing was created.
	IssueRejected = "PLANNING_ISSUE_REJECTED"
	// IssueUnconfirmed: it may or may not exist. The next request looks for it.
	IssueUnconfirmed = "PLANNING_ISSUE_UNCONFIRMED"
)

// IssueResult is what happened, or would happen, to one idea.
type IssueResult struct {
	IdeaID string `json:"ideaId"`
	Title  string `json:"title"`
	// Fingerprint stands for where and what would be published. Confirming sends
	// it back; absent for an idea that has its issue.
	Fingerprint string        `json:"fingerprint,omitempty"`
	Issue       *IssueRefView `json:"issue,omitempty"`
	Error       string        `json:"error,omitempty"`
	ErrorCode   string        `json:"errorCode,omitempty"`
}

// IssuesResult is the repository the issues go to and each idea's outcome.
type IssuesResult struct {
	Provider string        `json:"provider"`
	Repo     string        `json:"repo"`
	Results  []IssueResult `json:"results" nullable:"false"`
	// Changed says the destination or a document is no longer as confirmed:
	// nothing was published.
	Changed bool `json:"changed,omitempty"`
}

// issueSearchLimit is how many of the newest issues are read, at most, to find
// one whose creation was not confirmed.
const issueSearchLimit = 1000

// issueClockSkew is how far the provider's clock may be from this computer's.
const issueClockSkew = 10 * time.Minute

// issueMarker is left in an issue's body so that it can be found again.
func issueMarker(ideaID string) string { return "<!-- delegient-idea:" + ideaID + " -->" }

// CreateIssues publishes one issue per idea. An idea that has one keeps it, one
// failure does not stop the others, and nothing is retried on its own.
func (l *Launcher) CreateIssues(ctx context.Context, project domain.ProjectID, in IssuesInput) (IssuesResult, error) {
	if err := l.requireProject(ctx, project); err != nil {
		return IssuesResult{}, err
	}
	l.issueMu.Lock()
	defer l.issueMu.Unlock()
	ideas, err := l.projectIdeas(ctx, project, in.IdeaIDs)
	if err != nil {
		return IssuesResult{}, err
	}
	repo, err := l.sessions.ProjectTrackerRepo(ctx, project)
	if err != nil {
		return IssuesResult{}, err
	}
	if l.tracker == nil {
		return IssuesResult{}, apierr.Invalid("PLANNING_NO_TRACKER", "This project has no issue tracker", nil)
	}
	out := IssuesResult{Provider: string(repo.Provider), Repo: repo.Native, Results: []IssueResult{}}
	// The confirmation covers what was shown: everything is composed first, and
	// if any of it differs nothing is published and this answers with the new
	// preview. What is published is what was compared.
	bodies, fingerprints := map[string]string{}, map[string]string{}
	for _, idea := range ideas {
		if err := l.requireUnimplemented(ctx, idea.ID); err != nil {
			return IssuesResult{}, err
		}
		if idea.Issue != nil {
			continue
		}
		document, err := l.ideaDocument(ctx, idea)
		if err != nil {
			return IssuesResult{}, err
		}
		bodies[idea.ID] = document + "\n\n" + issueMarker(idea.ID) + "\n"
		fingerprints[idea.ID] = issueFingerprint(repo, idea.Title, bodies[idea.ID])
		out.Changed = out.Changed || (!in.Preview && in.Fingerprints[idea.ID] != fingerprints[idea.ID])
	}
	for _, idea := range ideas {
		result := IssueResult{IdeaID: idea.ID, Title: idea.Title, Fingerprint: fingerprints[idea.ID]}
		switch {
		case idea.Issue != nil:
			result.Issue = issueRefView(*idea.Issue)
		case !in.Preview && !out.Changed:
			issue, err := l.publish(ctx, repo, idea, bodies[idea.ID])
			if err != nil {
				result.Error, result.ErrorCode = err.Error(), IssueUnconfirmed
				if errors.Is(err, ports.ErrIssueNotCreated) {
					result.ErrorCode = IssueRejected
				}
			} else {
				result.Issue = issueRefView(issue)
			}
		}
		out.Results = append(out.Results, result)
	}
	return out, nil
}

// issueFingerprint stands for one publication: its destination and its text.
func issueFingerprint(repo domain.TrackerRepo, title, body string) string {
	// Quoting keeps the parts apart whatever they contain.
	sum := sha256.Sum256(fmt.Appendf(nil, "%q", []string{string(repo.Provider), repo.Host, repo.Native, title, body}))
	return hex.EncodeToString(sum[:])
}

// publish creates one idea's issue, or finds the one an unconfirmed request
// left, and ties it to the idea.
func (l *Launcher) publish(ctx context.Context, repo domain.TrackerRepo, idea domain.PlanningIdea, body string) (domain.PlanningIssue, error) {
	// The request is sent and recorded even if the caller stops waiting.
	ctx = context.WithoutCancel(ctx)
	if idea.IssueRequestedAt != nil {
		found, ok, err := l.findIssue(ctx, repo, idea.ID, *idea.IssueRequestedAt)
		if err != nil {
			return domain.PlanningIssue{}, fmt.Errorf("could not check whether the issue was already created: %w", err)
		}
		if ok {
			return l.tie(ctx, repo, idea.ID, found)
		}
		if err := l.store.ReleasePlanningIdeaIssueRequest(ctx, idea.ID); err != nil {
			return domain.PlanningIssue{}, err
		}
	}
	claimed, err := l.store.ClaimPlanningIdeaIssueRequest(ctx, idea.ID, l.now())
	if err != nil || !claimed {
		return domain.PlanningIssue{}, errors.Join(ports.ErrIssueNotCreated, err)
	}
	created, err := l.tracker.CreateIssue(ctx, repo, idea.Title, body)
	if err != nil {
		if errors.Is(err, ports.ErrIssueNotCreated) {
			if releaseErr := l.store.ReleasePlanningIdeaIssueRequest(ctx, idea.ID); releaseErr != nil {
				l.log.Warn("planning: release issue request", "idea", idea.ID, "error", releaseErr)
			}
		}
		return domain.PlanningIssue{}, err
	}
	return l.tie(ctx, repo, idea.ID, created)
}

// findIssue looks for the idea's issue among those opened since it was asked
// for. It errs when there are too many to read, as it may be among the rest.
func (l *Launcher) findIssue(ctx context.Context, repo domain.TrackerRepo, ideaID string, requested time.Time) (domain.Issue, bool, error) {
	issues, err := l.tracker.List(ctx, repo, domain.ListFilter{State: domain.ListAll, Limit: issueSearchLimit})
	if err != nil {
		return domain.Issue{}, false, err
	}
	covered := len(issues) < issueSearchLimit
	for _, issue := range issues {
		if strings.Contains(issue.Body, issueMarker(ideaID)) {
			return issue, true, nil
		}
		covered = covered || (!issue.CreatedAt.IsZero() && issue.CreatedAt.Before(requested.Add(-issueClockSkew)))
	}
	if !covered {
		return domain.Issue{}, false, fmt.Errorf("more than %d issues were opened since", issueSearchLimit)
	}
	return domain.Issue{}, false, nil
}

func (l *Launcher) tie(ctx context.Context, repo domain.TrackerRepo, ideaID string, created domain.Issue) (domain.PlanningIssue, error) {
	_, number, _ := strings.Cut(created.ID.Native, "#")
	n, err := strconv.Atoi(number)
	if err != nil {
		return domain.PlanningIssue{}, fmt.Errorf("the tracker returned no issue number for %s", created.URL)
	}
	issue := domain.PlanningIssue{Provider: string(repo.Provider), Repo: repo.Native, Number: n, URL: created.URL}
	if err := l.store.SetPlanningIdeaIssue(ctx, ideaID, issue, l.now()); err != nil {
		return domain.PlanningIssue{}, err
	}
	return issue, nil
}

func issueRefView(issue domain.PlanningIssue) *IssueRefView {
	return &IssueRefView{
		Provider: issue.Provider, Repo: issue.Repo, Number: issue.Number, URL: issue.URL, ClosedAt: issue.ClosedAt,
	}
}

// issueHost is the self-managed GitLab host of an issue, "" for the public ones.
func issueHost(issue domain.PlanningIssue) string {
	u, err := url.Parse(issue.URL)
	if err != nil || issue.Provider != string(domain.TrackerProviderGitLab) || u.Host == "gitlab.com" {
		return ""
	}
	return u.Host
}
