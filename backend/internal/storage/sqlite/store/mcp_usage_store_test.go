package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

func TestMCPResponseSizeSurvivesMergeAndOnlyTheSizeIsRead(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "p1")
	sess, err := s.CreateSession(context.Background(), sampleRecord("p1"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	end := wfNow.Add(time.Second)
	size := int64(1234)
	// The pre signal opens the call, the post one brings the size, and a late
	// duplicate pre must not erase it.
	for _, call := range []domain.ToolCall{
		{SessionID: sess.ID, ToolUseID: "m1", Kind: "mcp", Name: "get", MCPServer: "github", StartedAt: wfNow},
		{SessionID: sess.ID, ToolUseID: "m1", Kind: "mcp", Name: "get", MCPServer: "github", StartedAt: wfNow, EndedAt: &end, ResponseBytes: &size},
		{SessionID: sess.ID, ToolUseID: "m1", Kind: "mcp", Name: "get", MCPServer: "github", StartedAt: wfNow},
		{SessionID: sess.ID, ToolUseID: "m2", Kind: "mcp", Name: "get", MCPServer: "github", StartedAt: end, InSubagent: true},
	} {
		if err := s.UpsertToolCall(ctx, call); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.ListMCPUsageCalls(ctx, sess.ID)
	if err != nil || len(got) != 2 {
		t.Fatalf("calls = %+v %v", got, err)
	}
	if got[0].ResponseBytes == nil || *got[0].ResponseBytes != 1234 || got[0].EndedAt == nil || got[0].Server != "github" || got[0].InSubagent {
		t.Fatalf("sized call = %+v", got[0])
	}
	if got[1].ResponseBytes != nil || !got[1].InSubagent {
		t.Fatalf("unsized subagent call = %+v", got[1])
	}
}

func TestListMCPUsageEventsReadsCountsAndLeavesSubagentsOut(t *testing.T) {
	s := sqlitetest.MustOpenAt(t, t.TempDir())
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
	got, err := s.ListMCPUsageEvents(ctx, sess.ID)
	mustNoError(t, err)
	if len(got) != 1 {
		t.Fatalf("events = %+v", got)
	}
	e := got[0]
	if *e.UncachedInput != 100 || *e.CacheRead != 40 || *e.Output != 20 || e.CacheWrite != 10 || !e.ReportedByAgent || !e.At.Equal(now) {
		t.Fatalf("event = %+v", e)
	}
	if e.InputCostNanos != nil || e.CachedCostNanos != nil {
		t.Fatalf("an unpriced event has no costs: %+v", e)
	}
}
