package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

func TestSessionUsageTotalsSeparatesCacheBuckets(t *testing.T) {
	dataDir := t.TempDir()
	s := sqlitetest.MustOpenAt(t, dataDir)
	ctx := context.Background()
	sess := seedUsageSession(t, s, domain.HarnessClaudeCode)
	now := time.Unix(1700000000, 0).UTC()
	source := seedUsageSource(t, s, sess, now)
	mustNoError(t, s.ApplyUsageChunk(ctx, source.ID, 0, source.UpdatedAt, domain.SourceCursorState{
		ByteOffset: 10, State: domain.UsageSourceActive, UpdatedAt: now,
	}, []domain.ModelUsageEvent{{
		ProviderID: domain.UsageProviderAnthropic, BillingProviderID: "anthropic", BillingProviderSource: domain.UsageBillingProviderObserved,
		ModelID: "claude-x", MeasurementKind: domain.UsageMeasurementNativeReported,
		Tokens:            canonicalUsageTokens(140, 40, 100, 20),
		ProviderUsageJSON: `{"cache_creation_input_tokens":10}`, CreatedAt: now, SourceEventKey: "e1",
	}}))
	raw, err := sql.Open("sqlite", "file:"+filepath.Join(dataDir, "delegient.db"))
	mustNoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	_, err = raw.ExecContext(ctx, `UPDATE model_usage_events SET estimated_cost_nanos = 5000000`)
	mustNoError(t, err)

	got, err := s.SessionUsageTotals(ctx, []domain.SessionID{sess.ID, "other"})
	mustNoError(t, err)
	want := domain.SessionUsageTotals{Requests: 1, UncachedInputTokens: 100, CacheReadTokens: 40, CacheWriteTokens: 10, OutputTokens: 20, CostNanos: 5_000_000, CostKind: domain.UsageCostReported}
	if len(got) != 1 || got[sess.ID] != want {
		t.Fatalf("totals = %+v, want %+v", got, want)
	}
}

func TestSessionUsageTotalsUnpricedIsNone(t *testing.T) {
	s := sqlitetest.MustOpenAt(t, t.TempDir())
	ctx := context.Background()
	sess := seedUsageSession(t, s, domain.HarnessClaudeCode)
	now := time.Unix(1700000000, 0).UTC()
	source := seedUsageSource(t, s, sess, now)
	mustNoError(t, s.ApplyUsageChunk(ctx, source.ID, 0, source.UpdatedAt, domain.SourceCursorState{
		ByteOffset: 10, State: domain.UsageSourceActive, UpdatedAt: now,
	}, []domain.ModelUsageEvent{{
		ProviderID: domain.UsageProviderAnthropic, ModelID: "claude-x", MeasurementKind: domain.UsageMeasurementAOEstimated,
		Tokens: canonicalUsageTokens(30, 10, 20, 5), CreatedAt: now, SourceEventKey: "e1",
	}}))
	got, err := s.SessionUsageTotals(ctx, []domain.SessionID{sess.ID})
	mustNoError(t, err)
	if got[sess.ID].CostKind != domain.UsageCostNone || got[sess.ID].CostNanos != 0 || got[sess.ID].OutputTokens != 5 {
		t.Fatalf("totals = %+v", got[sess.ID])
	}
}

func TestSessionUsageTotalsEmptyIDs(t *testing.T) {
	s := sqlitetest.MustOpenAt(t, t.TempDir())
	got, err := s.SessionUsageTotals(context.Background(), nil)
	mustNoError(t, err)
	if got == nil || len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}
