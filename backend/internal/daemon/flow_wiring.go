package daemon

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/flow"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	reviewsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/review"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
	"github.com/aoagents/agent-orchestrator/backend/internal/sessionguard"
)

// flowReviews asks for the final review as an agent request: the person did not
// ask for it, so it counts towards the correction rounds.
type flowReviews struct{ reviews reviewsvc.Manager }

func (f flowReviews) RequestFinalReview(ctx context.Context, sessionID domain.SessionID, prURL string) error {
	_, err := f.reviews.TriggerRequested(ctx, sessionID, reviewsvc.TriggerRequest{Source: domain.ReviewTriggerAgent, PRURL: prURL})
	return err
}

type flowTrackerRepos interface {
	ProjectTrackerRepo(context.Context, domain.ProjectID) (domain.TrackerRepo, error)
}

// flowIssues opens correction sub-issues on the project's tracker.
type flowIssues struct {
	repos   flowTrackerRepos
	tracker ports.Tracker
	log     *slog.Logger
}

func (f flowIssues) EnsureSubIssue(ctx context.Context, project domain.ProjectID, parent int, marker, title, body string) (int, string, error) {
	repo, err := f.repos.ProjectTrackerRepo(ctx, project)
	if err != nil {
		return 0, "", err
	}
	// The marker finds the issue a cut left behind, so it is never opened twice.
	open, err := f.tracker.List(ctx, repo, domain.ListFilter{State: domain.ListOpen, Limit: 100})
	if err != nil {
		return 0, "", err
	}
	var issue domain.Issue
	found := false
	for _, candidate := range open {
		if strings.Contains(candidate.Body, marker) {
			issue, found = candidate, true
			break
		}
	}
	if !found {
		creator, ok := f.tracker.(ports.IssueCreator)
		if !ok {
			return 0, "", ports.ErrIssueNotCreated
		}
		if issue, err = creator.CreateIssue(ctx, repo, title, body+"\n"+marker+"\n"); err != nil {
			return 0, "", err
		}
	}
	number, err := strconv.Atoi(issue.ID.Native[strings.LastIndex(issue.ID.Native, "#")+1:])
	if err != nil {
		return 0, "", err
	}
	// Filing it under the parent is cosmetic: the plan already holds it.
	if linker, ok := f.tracker.(ports.SubIssueLinker); ok && !found {
		if err := linker.LinkSubIssue(ctx, repo, parent, number); err != nil {
			f.log.Warn("work flow: correction issue not linked to its parent", "parent", parent, "issue", number, "err", err)
		}
	}
	return number, issue.URL, nil
}

type flowSpawner interface {
	Spawn(context.Context, ports.SpawnConfig) (domain.Session, int, int, error)
}

// flowWorkers launches a correction worker like an orchestrator would: behind
// the project's worker limit.
type flowWorkers struct {
	queue    *workerqueue.Service
	sessions flowSpawner
}

func (f flowWorkers) Launch(ctx context.Context, cfg ports.SpawnConfig, issue int) error {
	ticket, err := f.queue.Admit(ctx, workerqueue.AdmitInput{
		ProjectID: cfg.ProjectID, IssueNumber: issue, ParentSessionID: cfg.ParentSessionID, Kind: cfg.Kind, WantsQueue: true,
		Request: domain.QueuedSpawnRequest{
			IssueID: cfg.IssueID, ParentSessionID: cfg.ParentSessionID, BaseBranch: cfg.BaseBranch, Prompt: cfg.Prompt,
			DisplayName: cfg.DisplayName, DisplayNameExplicit: cfg.DisplayNameExplicit, TaskType: cfg.TaskType, Async: cfg.Async,
			ClientRequestID: cfg.ClientRequestID, ClientRequestHash: cfg.ClientRequestHash,
		},
	})
	if err != nil || ticket.Queued {
		return err
	}
	defer ticket.Release()
	_, _, _, err = f.sessions.Spawn(ctx, cfg)
	return err
}

type flowOrchestrators struct{ guard *sessionguard.Guard }

func (f flowOrchestrators) Tell(ctx context.Context, id domain.SessionID, message string) (bool, error) {
	outcome, err := f.guard.Nudge(ctx, id, message)
	return outcome == sessionguard.Sent, err
}

var (
	_ flow.Reviews       = flowReviews{}
	_ flow.Issues        = flowIssues{}
	_ flow.Workers       = flowWorkers{}
	_ flow.Orchestrators = flowOrchestrators{}
)
