package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// RecordDeliveredPrompt appends one prompt delivered to a session's agent. A
// blank prompt is skipped. The text is capped at domain.MaxDeliveredPromptBytes.
func (s *Store) RecordDeliveredPrompt(ctx context.Context, p domain.DeliveredPrompt) error {
	if p.SessionID == "" {
		return fmt.Errorf("record delivered prompt: session is required")
	}
	if !p.Role.Valid() {
		return fmt.Errorf("record delivered prompt: unknown role %q", p.Role)
	}
	if !p.Origin.Valid() {
		return fmt.Errorf("record delivered prompt: unknown origin %q", p.Origin)
	}
	if p.ReviewRound < 0 || (p.ReviewRound > 0 && p.Origin != domain.PromptOriginReviewer) {
		return fmt.Errorf("record delivered prompt: review round %d needs a reviewer correction", p.ReviewRound)
	}
	if strings.TrimSpace(p.Text) == "" {
		return nil
	}
	round := sql.NullInt64{Int64: int64(p.ReviewRound), Valid: p.ReviewRound > 0}
	at := p.CreatedAt
	if at.IsZero() {
		at = time.Now()
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.qw.InsertSessionDeliveredPrompt(ctx, gen.InsertSessionDeliveredPromptParams{
		SessionID: string(p.SessionID), Role: string(p.Role), Origin: string(p.Origin),
		Text: domain.CapDeliveredPrompt(p.Text), CreatedAt: at.UTC(), ReviewRound: round,
	}); err != nil {
		return fmt.Errorf("record delivered prompt for %s: %w", p.SessionID, err)
	}
	return nil
}

// ListDeliveredPrompts returns a session's delivered prompts, oldest first.
func (s *Store) ListDeliveredPrompts(ctx context.Context, id domain.SessionID) ([]domain.DeliveredPrompt, error) {
	rows, err := s.qr.ListSessionDeliveredPrompts(ctx, string(id))
	if err != nil {
		return nil, fmt.Errorf("list delivered prompts for %s: %w", id, err)
	}
	out := make([]domain.DeliveredPrompt, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.DeliveredPrompt{
			ID: r.ID, SessionID: domain.SessionID(r.SessionID), Role: domain.DeliveredPromptRole(r.Role),
			Origin: domain.DeliveredPromptOrigin(r.Origin), Text: r.Text, CreatedAt: r.CreatedAt.UTC(),
			ReviewRound: int(r.ReviewRound.Int64),
		})
	}
	return out, nil
}
