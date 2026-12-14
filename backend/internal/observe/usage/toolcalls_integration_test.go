package usage

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/mcpusage"
)

var toolCallsBase = time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)

// codexItemLine is an item_completed record the way Codex 0.175 writes it, with
// invented content. start and end are offsets from toolCallsBase.
func codexItemLine(start, end time.Duration, item string) string {
	return fmt.Sprintf(`{"timestamp":%q,"ordinal":1,"type":"event_msg","payload":{"type":"item_completed","thread_id":"t","turn_id":"u","item":%s,"started_at_ms":%d,"completed_at_ms":%d}}`,
		toolCallsBase.Add(end).Format("2006-01-02T15:04:05.000Z"), item, toolCallsBase.Add(start).UnixMilli(), toolCallsBase.Add(end).UnixMilli())
}

func codexTotalLine(at time.Duration, input, cached, output int64) string {
	return string(codexTokenLine(toolCallsBase.Add(at).Format("2006-01-02T15:04:05.000Z"), input, cached, 0, output, 0))
}

func appendFile(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	mustNoError(t, err)
	_, err = f.WriteString(text)
	mustNoError(t, err)
	mustNoError(t, f.Close())
}

func TestIngestorRecordsCodexToolCallsOnceAndFeedsTheMCPEstimate(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	store, source, path, now := seedCodexIngestionSource(t, dataDir)
	sessionID := sourceSessionID(t, store, source.ID)
	ingestor := NewIngestor(store, IngestorConfig{Clock: func() time.Time { return now }, ToolCalls: store})

	mcpText := strings.Repeat("x", 1000)
	lines := []string{
		`{"timestamp":"2026-10-01T09:59:59.000Z","type":"session_meta","payload":{"model_provider":"openai","cwd":"/repo"}}`,
		`{"timestamp":"2026-10-01T09:59:59.500Z","type":"turn_context","payload":{"model":"gpt-5.6","cwd":"/repo"}}`,
		codexTotalLine(0, 1000, 0, 50),
		codexItemLine(time.Second, time.Second+500*time.Millisecond,
			`{"type":"McpToolCall","id":"mcp-1","server":"context7","tool":"query-docs","arguments":{"query":"routing"},"status":"completed","result":{"content":[{"type":"text","text":"`+mcpText+`"}]},"duration":{"secs":0,"nanos":500000000}}`),
		codexItemLine(1600*time.Millisecond, 1700*time.Millisecond,
			`{"type":"CommandExecution","id":"cmd-1","command":["zsh","-lc","go test ./..."],"cwd":"/repo","parsed_cmd":[],"source":"agent","status":"failed","aggregated_output":"FAIL","exit_code":1,"duration":{"secs":0,"nanos":100000000}}`),
		codexItemLine(1800*time.Millisecond, 1850*time.Millisecond,
			`{"type":"FileChange","id":"fc-1","changes":{"/repo/main.go":{"type":"update","unified_diff":"-a\n+b","move_path":null}},"status":"completed","stdout":"","stderr":""}`),
		// The model's next response: it re-read the first context (1000 cached)
		// plus its own output (50) plus what the MCP result added.
		codexTotalLine(3*time.Second, 1000+1300, 1000, 50+30),
	}
	mustNoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	if _, err := ingestor.Ingest(ctx, source.ID); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	calls, err := store.ListToolCalls(ctx, sessionID, "", time.Time{}, 50)
	mustNoError(t, err)
	if len(calls) != 2 { // the edit is listed apart, as for Claude
		t.Fatalf("tool calls = %+v", calls)
	}
	byKind := map[string]domain.ToolCall{}
	for _, c := range calls {
		byKind[c.Kind] = c
	}
	cmd := byKind[domain.ToolCallCommand]
	if cmd.Command != "go test ./..." || !cmd.Failed || cmd.ExitCode == nil || *cmd.ExitCode != 1 || cmd.OutputExcerpt != "FAIL" ||
		cmd.EndedAt == nil || cmd.EndedAt.Sub(cmd.StartedAt) != 100*time.Millisecond {
		t.Fatalf("command = %+v", cmd)
	}
	mcp := byKind[domain.ToolCallMCP]
	if mcp.MCPServer != "context7" || mcp.Name != "query-docs" {
		t.Fatalf("mcp = %+v", mcp)
	}
	files, err := store.ListFileToolCalls(ctx, sessionID, time.Time{}, 50)
	mustNoError(t, err)
	if len(files) != 1 || files[0].Kind != domain.ToolCallEdit || files[0].FilePath != "main.go" {
		t.Fatalf("file calls = %+v", files)
	}

	// The same records again (a restart that re-reads, or Codex rewriting a
	// line) must not add rows.
	appendFile(t, path, strings.Join(lines[3:6], "\n")+"\n")
	if _, err := ingestor.Ingest(ctx, source.ID); err != nil {
		t.Fatalf("ingest again: %v", err)
	}
	again, err := store.ListToolCalls(ctx, sessionID, "", time.Time{}, 50)
	mustNoError(t, err)
	filesAgain, err := store.ListFileToolCalls(ctx, sessionID, time.Time{}, 50)
	mustNoError(t, err)
	if len(again) != 2 || len(filesAgain) != 1 {
		t.Fatalf("a repeated record duplicated rows: %d calls, %d files", len(again), len(filesAgain))
	}

	// The MCP estimate reads the same rollout's usage around the call.
	mcpCalls, err := store.ListMCPUsageCalls(ctx, sessionID)
	mustNoError(t, err)
	events, err := store.ListMCPUsageEvents(ctx, sessionID)
	mustNoError(t, err)
	usage := mcpusage.Estimate(mcpCalls, events)
	if len(usage) != 1 || usage[0].Server != "context7" || usage[0].Uses != 1 || usage[0].ResponseBytes != 1000 {
		t.Fatalf("usage = %+v", usage)
	}
	// 1300 tokens entered the context, minus the 1000 already there and the
	// 50 the model wrote: 250 attributable to the MCP result.
	if usage[0].Basis != domain.MCPBasisMeasuredDelta || usage[0].InjectedTokens != 250 {
		t.Fatalf("basis = %q injected = %d, want measured_delta 250", usage[0].Basis, usage[0].InjectedTokens)
	}
}

func TestParseCodexToolEventsFlagsASubagentRolloutAndKeepsTheWorkspace(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	source := usageSource(domain.UsageSourceCodexRollout)
	const child = "22222222-2222-4222-8222-222222222222"
	source.Source.NativeSessionID, source.Source.SubagentID = child, child
	source.Source.ParserStateJSON = `{"version":1,"source_kind":"codex_rollout","codex":{"baseline":{},"native_session_id":"` + child +
		`","direct_parent_id":"11111111-1111-4111-8111-111111111111","pending_spawn_call_ids":[],"discovered_child_ids":[]}}`
	records := []jsonlRecord{
		{Data: []byte(`{"type":"session_meta","payload":{"cwd":"/repo"}}`)},
		{Data: []byte(codexItemLine(0, time.Second, `{"type":"FileChange","id":"fc-1","changes":{"/repo/a/b.go":{"type":"add","content":"x"}},"status":"completed"}`))},
	}
	result := parseRecords(source, records, 10, now)
	if result.err != nil {
		t.Fatalf("parse: %v", result.err)
	}
	if len(result.ToolEvents) != 1 || !result.ToolEvents[0].Subagent || result.ToolEvents[0].FilePath() != "a/b.go" {
		t.Fatalf("tool events = %+v", result.ToolEvents)
	}
}
