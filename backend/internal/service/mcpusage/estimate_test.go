package mcpusage

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

var t0 = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func at(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }

func i64(v int64) *int64 { return &v }

func mcp(server string, startSec, endSec int, bytes int64) domain.MCPCall {
	end := at(endSec)
	return domain.MCPCall{Kind: domain.ToolCallMCP, Server: server, StartedAt: at(startSec), EndedAt: &end, ResponseBytes: i64(bytes)}
}

// event builds a model response. cost fields are nano-USD for the input (fresh
// plus cache write) and the cache read.
func event(sec int, uncached, read, output, write int64, inputCost, readCost int64) domain.MCPUsageEvent {
	return domain.MCPUsageEvent{
		At: at(sec), UncachedInput: i64(uncached), CacheRead: i64(read), Output: i64(output), CacheWrite: write,
		InputCostNanos: i64(inputCost), CachedCostNanos: i64(readCost), ReportedByAgent: true,
	}
}

func find(t *testing.T, got []domain.MCPServerUsage, server string) domain.MCPServerUsage {
	t.Helper()
	for _, u := range got {
		if u.Server == server {
			return u
		}
	}
	t.Fatalf("server %q missing in %+v", server, got)
	return domain.MCPServerUsage{}
}

func TestOneCallMeasuredDeltaSplitsAndReadsLaterTurns(t *testing.T) {
	// The call runs between response 0 and response 1. Input grows from
	// 1000 to 3500 and the model wrote 100 tokens, so the response added 2400.
	// Response 1 billed 2500 uncached tokens, 500 of them written to the cache.
	events := []domain.MCPUsageEvent{
		event(0, 200, 800, 100, 0, 0, 0),
		event(20, 2500, 1000, 50, 500, 2500_000, 100_000),
		event(40, 100, 3500, 50, 0, 0, 350_000),
		event(60, 100, 3600, 50, 0, 0, 360_000),
	}
	got := Estimate([]domain.MCPCall{mcp("github", 5, 10, 9000)}, events)
	u := find(t, got, "github")
	if u.Basis != domain.MCPBasisMeasuredDelta || u.InjectedTokens != 2400 || u.Uses != 1 || u.SizedCalls != 1 || u.ResponseBytes != 9000 {
		t.Fatalf("usage = %+v", u)
	}
	// 2400 of 2500 uncached tokens; 500/2500 of them were cache writes.
	if *u.CacheWrite != 480 || *u.UncachedInput != 1920 {
		t.Fatalf("split = %d/%d", *u.UncachedInput, *u.CacheWrite)
	}
	// Both later responses re-read all 2400 tokens.
	if *u.CacheRead != 4800 {
		t.Fatalf("cache read = %d", *u.CacheRead)
	}
	// First ingestion: 2400/2500 of 2_500_000. Reads: 2400/3500 of 350_000 and 2400/3600 of 360_000.
	want := int64(2_400_000 + 240_000 + 240_000)
	if u.CostNanos == nil || *u.CostNanos != want || u.CostKind != domain.UsageCostReported {
		t.Fatalf("cost = %v kind %q, want %d", u.CostNanos, u.CostKind, want)
	}
}

func TestSeveralCallsOfTheSameServerSumUp(t *testing.T) {
	events := []domain.MCPUsageEvent{
		event(0, 100, 900, 0, 0, 0, 0),
		event(20, 600, 1000, 0, 0, 600_000, 0),          // +600 after the first call
		event(40, 1000, 1600, 0, 0, 1_000_000, 160_000), // +1000 after the second
	}
	calls := []domain.MCPCall{mcp("db", 5, 10, 100), mcp("db", 25, 30, 100)}
	u := find(t, Estimate(calls, events), "db")
	if u.Uses != 2 || u.SizedCalls != 2 || u.InjectedTokens != 600+1000 || u.Basis != domain.MCPBasisMeasuredDelta {
		t.Fatalf("usage = %+v", u)
	}
}

func TestTwoServersInTheSameTurnShareTheDeltaBySize(t *testing.T) {
	events := []domain.MCPUsageEvent{
		event(0, 0, 1000, 0, 0, 0, 0),
		event(20, 1000, 1000, 0, 0, 1_000_000, 0),
	}
	calls := []domain.MCPCall{mcp("a", 5, 10, 3000), mcp("b", 6, 11, 1000)}
	got := Estimate(calls, events)
	a, b := find(t, got, "a"), find(t, got, "b")
	if a.InjectedTokens != 750 || b.InjectedTokens != 250 {
		t.Fatalf("a=%d b=%d", a.InjectedTokens, b.InjectedTokens)
	}
	if got[0].Server != "a" {
		t.Fatalf("busiest server must come first: %+v", got)
	}
}

func TestNoUsageDataFallsBackToSize(t *testing.T) {
	u := find(t, Estimate([]domain.MCPCall{mcp("figma", 5, 10, 4001)}, nil), "figma")
	if u.Basis != domain.MCPBasisSizeEstimate || u.InjectedTokens != 1001 {
		t.Fatalf("usage = %+v", u)
	}
	if u.UncachedInput != nil || u.CacheWrite != nil || u.CacheRead != nil || u.CostNanos != nil || u.CostKind != "" {
		t.Fatalf("nothing may be invented without usage: %+v", u)
	}
}

func TestSourceWithoutTokenCountsFallsBackToSizeButStillPrices(t *testing.T) {
	events := []domain.MCPUsageEvent{
		{At: at(0)},
		event(20, 1000, 0, 0, 0, 1_000_000, 0),
	}
	events[0].UncachedInput, events[0].CacheRead = nil, nil
	u := find(t, Estimate([]domain.MCPCall{mcp("x", 5, 10, 400)}, events), "x")
	if u.Basis != domain.MCPBasisSizeEstimate || u.InjectedTokens != 100 {
		t.Fatalf("usage = %+v", u)
	}
	if u.CostNanos == nil || *u.CostNanos != 100_000 {
		t.Fatalf("cost = %v", u.CostNanos)
	}
}

func TestOtherCallInTheTurnMakesTheDeltaUntrusted(t *testing.T) {
	events := []domain.MCPUsageEvent{
		event(0, 0, 1000, 0, 0, 0, 0),
		event(20, 5000, 1000, 0, 0, 5_000_000, 0),
	}
	bash := domain.MCPCall{Kind: domain.ToolCallCommand, StartedAt: at(4), EndedAt: ptr(at(12))}
	u := find(t, Estimate([]domain.MCPCall{bash, mcp("x", 5, 10, 400)}, events), "x")
	if u.Basis != domain.MCPBasisSizeEstimate || u.InjectedTokens != 100 {
		t.Fatalf("a command in the same turn must force the size estimate: %+v", u)
	}
}

func ptr[T any](v T) *T { return &v }

func TestMixedBasis(t *testing.T) {
	events := []domain.MCPUsageEvent{
		event(0, 0, 1000, 0, 0, 0, 0),
		event(20, 500, 1000, 0, 0, 500_000, 0),
		event(60, 600, 1500, 0, 0, 100_000, 150_000),
	}
	// The response before the second call did not report its output tokens, so
	// that call is size-estimated while the first one is measured.
	events[1].Output = nil
	calls := []domain.MCPCall{mcp("x", 5, 10, 100), mcp("x", 25, 50, 200)}
	u := find(t, Estimate(calls, events), "x")
	if u.Basis != domain.MCPBasisMixed {
		t.Fatalf("basis = %q", u.Basis)
	}
}

func TestCacheReadsStopAtCompaction(t *testing.T) {
	events := []domain.MCPUsageEvent{
		event(0, 0, 1000, 0, 0, 0, 0),
		event(20, 1000, 1000, 0, 0, 1_000_000, 0),
		event(40, 0, 2000, 0, 0, 0, 200_000),
		event(60, 50, 300, 0, 0, 0, 30_000), // context shrank: compaction
		event(80, 0, 400, 0, 0, 0, 40_000),
	}
	u := find(t, Estimate([]domain.MCPCall{mcp("x", 5, 10, 100)}, events), "x")
	if u.InjectedTokens != 1000 || *u.CacheRead != 1000 {
		t.Fatalf("only the read before the compaction counts: %+v read %d", u, *u.CacheRead)
	}
}

func TestModelWithoutPriceHasNoCost(t *testing.T) {
	events := []domain.MCPUsageEvent{
		event(0, 0, 1000, 0, 0, 0, 0),
		event(20, 1000, 1000, 0, 0, 0, 0),
		event(40, 0, 2000, 0, 0, 0, 0),
	}
	events[1].InputCostNanos, events[2].CachedCostNanos = nil, nil
	u := find(t, Estimate([]domain.MCPCall{mcp("x", 5, 10, 100)}, events), "x")
	if u.InjectedTokens != 1000 || u.CostNanos != nil || u.CostKind != "" {
		t.Fatalf("an unpriced model must give no cost: %+v", u)
	}
	if u.CacheRead == nil || *u.CacheRead != 1000 {
		t.Fatalf("tokens are still reported: %+v", u)
	}
}

func TestCalculatedCostWhenAnyEventIsEstimated(t *testing.T) {
	events := []domain.MCPUsageEvent{
		event(0, 0, 1000, 0, 0, 0, 0),
		event(20, 1000, 1000, 0, 0, 1_000_000, 0),
	}
	events[1].ReportedByAgent = false
	u := find(t, Estimate([]domain.MCPCall{mcp("x", 5, 10, 100)}, events), "x")
	if u.CostKind != domain.UsageCostCalculated {
		t.Fatalf("kind = %q", u.CostKind)
	}
}

func TestSubagentFailedAndUnsizedCallsOnlyCountAsUses(t *testing.T) {
	sub := mcp("x", 5, 10, 400)
	sub.InSubagent = true
	failed := mcp("x", 15, 16, 400)
	failed.Failed = true
	unsized := mcp("x", 25, 26, 0)
	unsized.ResponseBytes = nil
	u := find(t, Estimate([]domain.MCPCall{sub, failed, unsized}, nil), "x")
	if u.Uses != 3 || u.SizedCalls != 0 || u.InjectedTokens != 0 || u.Basis != "" || u.CostNanos != nil {
		t.Fatalf("usage = %+v", u)
	}
}

type fakeSource struct {
	calls  []domain.MCPCall
	events []domain.MCPUsageEvent
	chat   []domain.ToolCall
}

func (f fakeSource) ListMCPUsageCalls(context.Context, domain.SessionID) ([]domain.MCPCall, error) {
	return f.calls, nil
}
func (f fakeSource) ListMCPUsageEvents(context.Context, domain.SessionID) ([]domain.MCPUsageEvent, error) {
	return f.events, nil
}
func (f fakeSource) ListChatToolCalls(context.Context, domain.SessionID, string, time.Time, int) ([]domain.ToolCall, error) {
	return f.chat, nil
}

func TestServiceChatSessionReportsUsesOnly(t *testing.T) {
	s := &Service{Source: fakeSource{chat: []domain.ToolCall{{MCPServer: "linear"}, {MCPServer: "linear"}}}}
	got, err := s.MCPUsage(context.Background(), "s1", domain.SessionModeChat)
	if err != nil || len(got) != 1 || got[0].Uses != 2 || got[0].SizedCalls != 0 || got[0].InjectedTokens != 0 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

// A chat call the driver sized counts as tokens; one it did not size is a use
// only, and a failed or subagent call is never sized.
func TestServiceChatSessionSizesWhatTheDriverMeasured(t *testing.T) {
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	end := at.Add(time.Second)
	n := int64(4000)
	s := &Service{Source: fakeSource{chat: []domain.ToolCall{
		{MCPServer: "github", StartedAt: at.Add(time.Minute), EndedAt: &end, ResponseBytes: &n},
		{MCPServer: "github", StartedAt: at, EndedAt: &end},
		{MCPServer: "github", StartedAt: at, EndedAt: &end, ResponseBytes: &n, Failed: true},
	}}}
	got, err := s.MCPUsage(context.Background(), "s1", domain.SessionModeChat)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v err %v", got, err)
	}
	u := got[0]
	if u.Uses != 3 || u.SizedCalls != 1 || u.ResponseBytes != 4000 || u.InjectedTokens != domain.MCPResponseTokens(4000) || u.CostNanos != nil {
		t.Fatalf("usage = %+v", u)
	}
}

func TestServiceWithoutMCPCallsIsEmptyNotNil(t *testing.T) {
	s := &Service{Source: fakeSource{calls: []domain.MCPCall{{Kind: domain.ToolCallCommand}}}}
	got, err := s.MCPUsage(context.Background(), "s1", domain.SessionModeTUI)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("got %#v err %v", got, err)
	}
}
