package store

import (
	"context"
	"fmt"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// SessionUsageTotals sums tokens and cost per session for the given ids.
// Sessions without usage events are absent from the map.
func (s *Store) SessionUsageTotals(ctx context.Context, ids []domain.SessionID) (map[domain.SessionID]domain.SessionUsageTotals, error) {
	out := make(map[domain.SessionID]domain.SessionUsageTotals, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.qr.SumSessionUsageTotals(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("sum session usage totals: %w", err)
	}
	for _, r := range rows {
		out[r.SessionID] = sessionUsageTotalsFromRow(r)
	}
	return out, nil
}

func sessionUsageTotalsFromRow(r gen.SumSessionUsageTotalsRow) domain.SessionUsageTotals {
	kind := domain.UsageCostNone
	switch {
	case r.PricedEvents == 0:
	case r.ReportedEvents == r.Events:
		kind = domain.UsageCostReported
	default:
		kind = domain.UsageCostCalculated
	}
	totals := domain.SessionUsageTotals{
		Requests:            r.Events,
		UncachedInputTokens: r.UncachedInputTokens,
		CacheReadTokens:     r.CacheReadTokens,
		CacheWriteTokens:    r.CacheWriteTokens,
		OutputTokens:        r.OutputTokens,
		CostKind:            kind,
	}
	if kind != domain.UsageCostNone {
		totals.CostNanos = r.CostNanos
	}
	return totals
}
