package flow

import (
	"context"
	"fmt"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// stop tells the person, once per key, that Delegient will not go on by itself.
func (c *Coordinator) stop(ctx context.Context, w *work, key, reason string) error {
	if w.flow.StopKey == key {
		return nil
	}
	told, err := c.announce(ctx, w, ports.NotificationIntent{
		Type:      domain.NotificationReviewChangesRequested,
		Title:     fmt.Sprintf("Delegient stopped on PR #%d", w.pr.Number),
		Body:      "It needs you: " + reason,
		SourceKey: "flow-stop:" + w.pr.URL + ":" + key,
	}, "Delegient stopped its work on "+prLink(w.pr)+" and it needs the person: "+reason)
	if err != nil || !told {
		return err
	}
	w.flow.StopKey = key
	return c.save(ctx, w)
}

// ready sends the one final notice of a work.
func (c *Coordinator) ready(ctx context.Context, w *work, message string) error {
	if w.flow.ReadyNotified {
		return nil
	}
	told, err := c.announce(ctx, w, ports.NotificationIntent{
		Type:      domain.NotificationReadyToMerge,
		Body:      message,
		SourceKey: "flow-ready:" + w.pr.URL,
	}, message)
	if err != nil || !told {
		return err
	}
	w.flow.ReadyNotified = true
	return c.save(ctx, w)
}

// announce stores the notification and passes the message to the orchestrator
// of the work, which only relays it. It reports whether both are done; the
// notification's source key keeps a retry from repeating it.
func (c *Coordinator) announce(ctx context.Context, w *work, intent ports.NotificationIntent, message string) (bool, error) {
	intent.SessionID, intent.ProjectID, intent.SessionDisplayName = w.session.ID, w.session.ProjectID, w.session.DisplayName
	intent.PRURL, intent.PRNumber, intent.PRTitle = w.pr.URL, w.pr.Number, w.pr.Title
	intent.PRSourceBranch, intent.PRTargetBranch = w.pr.SourceBranch, w.pr.TargetBranch
	intent.CreatedAt = c.d.Clock()
	if c.d.Notifier != nil {
		if err := c.d.Notifier.Notify(ctx, intent); err != nil {
			return false, err
		}
	}
	orchestrator := w.session.OrchestratorSessionID
	if w.session.Kind == domain.KindOrchestrator {
		orchestrator = w.session.ID
	}
	if orchestrator == "" || c.d.Orchestrators == nil {
		return true, nil
	}
	record, found, err := c.d.Store.GetSession(ctx, orchestrator)
	if err != nil {
		return false, err
	}
	if !found || record.IsTerminated {
		return true, nil
	}
	return c.d.Orchestrators.Tell(ctx, orchestrator, "Tell the person this now. Do nothing else about it: do not correct, review or merge anything.\n"+message)
}
