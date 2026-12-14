package sessionmanager

import (
	"context"
	"log/slog"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// deliveredPromptStore is the optional log of the prompts Delegient delivered
// to a session's agent, which the workflow panels show verbatim. Stores that do
// not keep it (focused test fakes) simply skip recording.
type deliveredPromptStore interface {
	RecordDeliveredPrompt(ctx context.Context, p domain.DeliveredPrompt) error
}

// recordDeliveredPrompt appends one prompt to the session's log. A failure is
// logged and never fails the spawn or send that carried the prompt.
func (m *Manager) recordDeliveredPrompt(ctx context.Context, id domain.SessionID, role domain.DeliveredPromptRole, origin domain.DeliveredPromptOrigin, text string, reviewRound int) {
	store, ok := m.store.(deliveredPromptStore)
	if !ok || id == "" || strings.TrimSpace(text) == "" {
		return
	}
	err := store.RecordDeliveredPrompt(context.WithoutCancel(ctx), domain.DeliveredPrompt{
		SessionID: id, Role: role, Origin: origin, Text: text, CreatedAt: m.clock(), ReviewRound: reviewRound,
	})
	if err != nil {
		slog.Default().WarnContext(ctx, "record delivered prompt failed", "session", id, "role", role, "err", err)
	}
}

// recordSpawnPrompts logs the two texts a spawn delivers: the standing
// instructions Delegient composed and the task prompt. The task's origin is
// who caused the spawn; the standing instructions are always Delegient's.
func (m *Manager) recordSpawnPrompts(ctx context.Context, id domain.SessionID, cfg ports.SpawnConfig, prompt, systemPrompt string) {
	m.recordDeliveredPrompt(ctx, id, domain.PromptRoleSystem, domain.PromptOriginDelegient, systemPrompt, 0)
	m.recordDeliveredPrompt(ctx, id, domain.PromptRoleTask, m.spawnOrigin(ctx, cfg), prompt, 0)
}

// recordCorrection logs a message sent to a running session with who caused
// it. A reviewer's correction also keeps the review round its sender named;
// no other origin takes a round, and a missing one is never inferred.
func (m *Manager) recordCorrection(ctx context.Context, id domain.SessionID, options ports.MessageDeliveryOptions, message string) {
	origin := m.correctionOrigin(ctx, options)
	round := 0
	if origin == domain.PromptOriginReviewer {
		round = ports.MessageReviewRoundFromContext(ctx)
	}
	m.recordDeliveredPrompt(ctx, id, domain.PromptRoleCorrection, origin, message, round)
}

// spawnOrigin says who caused this spawn from daemon-side facts only, mirroring
// the session service's created-by rule.
func (m *Manager) spawnOrigin(ctx context.Context, cfg ports.SpawnConfig) domain.DeliveredPromptOrigin {
	switch {
	case cfg.CreatedBy.Valid():
		return domain.OriginForCreator(cfg.CreatedBy)
	case cfg.AutomationRunID != nil:
		return domain.PromptOriginAutomation
	case cfg.ParentSessionID != "":
		if parent, ok, err := m.store.GetSession(ctx, cfg.ParentSessionID); err == nil && ok && parent.Kind != domain.KindOrchestrator {
			return domain.PromptOriginAutomation
		}
		return domain.PromptOriginOrchestrator
	default:
		return domain.PromptOriginPerson
	}
}

// correctionOrigin says who caused a message sent to a running session. The
// context carries an explicit origin set by the sending subsystem (the review
// notice, the lifecycle nudges); otherwise only the authorship facts of the
// send count. Anything else stays unknown rather than guessed.
func (m *Manager) correctionOrigin(ctx context.Context, options ports.MessageDeliveryOptions) domain.DeliveredPromptOrigin {
	if o := domain.DeliveredPromptOrigin(ports.MessageOriginFromContext(ctx)); o != domain.PromptOriginUnknown && o.Valid() {
		return o
	}
	if options.AuthoredByUser {
		return domain.PromptOriginPerson
	}
	if options.SenderSessionID != "" {
		if sender, ok, err := m.store.GetSession(ctx, domain.SessionID(options.SenderSessionID)); err == nil && ok && sender.Kind == domain.KindOrchestrator {
			return domain.PromptOriginOrchestrator
		}
	}
	return domain.PromptOriginUnknown
}
