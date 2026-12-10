package usage

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/mcpusage"
	usagesvc "github.com/aoagents/agent-orchestrator/backend/internal/service/usage"
)

const openCodeV2Root = "ses_fixture0000000000000000001"

// openCodeV2FixtureDB creates an OpenCode 2.5 shaped database (session_v2 and
// session_message, columns as a real one has them) with invented rows.
func openCodeV2FixtureDB(t *testing.T) (string, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "opencode", "opencode.db")
	mustNoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	writer, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)")
	mustNoError(t, err)
	writer.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = writer.Close() })
	_, err = writer.Exec(`
CREATE TABLE session_v2 (id text PRIMARY KEY, parent_id text, directory text NOT NULL DEFAULT '/repo');
CREATE TABLE session_message (
    id text PRIMARY KEY, session_id text NOT NULL, type text NOT NULL, seq integer NOT NULL,
    time_created integer NOT NULL, time_updated integer NOT NULL, data text NOT NULL);
INSERT INTO session_v2 (id, parent_id) VALUES ('` + openCodeV2Root + `', NULL), ('ses_child', '` + openCodeV2Root + `'), ('ses_other', NULL);`)
	mustNoError(t, err)
	return path, writer
}

func insertOpenCodeV2Row(t *testing.T, writer *sql.DB, id, session string, seq int, updated int64, data string) {
	t.Helper()
	_, err := writer.Exec(`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES (?, ?, 'assistant', ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET time_updated = excluded.time_updated, data = excluded.data`, id, session, seq, updated-1000, updated, data)
	mustNoError(t, err)
}

// openCodeV2Message builds an assistant message the way opencode 2.5 writes it.
func openCodeV2Message(created, completed int64, input, output int64, tools ...string) string {
	time := fmt.Sprintf(`{"created":%d}`, created)
	tokens := ""
	if completed > 0 {
		time = fmt.Sprintf(`{"completed":%d,"created":%d,"streamed":%d}`, completed, created, completed-5)
		tokens = fmt.Sprintf(`,"finish":"tool-calls","cost":0,"tokens":{"cache":{"read":0,"write":0},"input":%d,"output":%d,"reasoning":0}`, input, output)
	}
	return fmt.Sprintf(`{"agent":"build","content":[%s],"model":{"id":"glm-4.5","providerID":"zai","variant":"default"},"time":%s%s}`,
		strings.Join(tools, ","), time, tokens)
}

func openCodeV2Tool(id, name, input, state string, created, ran, completed int64) string {
	return fmt.Sprintf(`{"executed":false,"id":%q,"name":%q,"state":{"input":%s,%s},"time":{"completed":%d,"created":%d,"ran":%d},"type":"tool"}`,
		id, name, input, state, completed, created, ran)
}

func openCodeV2Ingestor(t *testing.T, path string, now time.Time) (*Ingestor, domain.SessionID, int64, func(t *testing.T) []domain.ToolCall) {
	t.Helper()
	ctx := context.Background()
	store, session := seedUsageTestSession(t, t.TempDir(), "usage", domain.HarnessOpenCodeV2, domain.ActivityActive, openCodeV2Root, now)
	binding := seedUsageTestBinding(t, store, session, openCodeV2Root, domain.UsageBindingActive, now)
	identity, err := usagesvc.SourceIdentity(ctx, path)
	mustNoError(t, err)
	source, err := store.InsertUsageSource(ctx, domain.UsageSourceRecord{
		BindingID: binding.ID, Kind: domain.UsageSourceOpenCodeV2DB, NativeSessionID: openCodeV2Root,
		ArtifactPath: path, FileIdentity: identity, State: domain.UsageSourcePending, UpdatedAt: now,
	})
	mustNoError(t, err)
	ingestor := NewIngestor(store, IngestorConfig{Clock: func() time.Time { return now }, ToolCalls: store})
	calls := func(t *testing.T) []domain.ToolCall {
		t.Helper()
		all, err := store.ListToolCalls(ctx, session.ID, "", time.Time{}, 100)
		mustNoError(t, err)
		files, err := store.ListFileToolCalls(ctx, session.ID, time.Time{}, 100)
		mustNoError(t, err)
		return append(all, files...)
	}
	_ = calls
	return ingestor, session.ID, source.ID, calls
}

// A fixture row of the toolevents package, replayed through the real reader.
func TestIngestorRecordsOpenCodeV2ToolCallsOnceFromTheDatabase(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1790100000, 0).UTC()
	path, writer := openCodeV2FixtureDB(t)
	f, err := os.Open("../../toolevents/testdata/opencode_session_message_2_5.jsonl")
	mustNoError(t, err)
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var seq int
	for sc.Scan() {
		var row struct {
			ID          string          `json:"id"`
			TimeUpdated int64           `json:"time_updated"`
			Data        json.RawMessage `json:"data"`
		}
		mustNoError(t, json.Unmarshal(sc.Bytes(), &row))
		seq++
		insertOpenCodeV2Row(t, writer, row.ID, openCodeV2Root, seq, row.TimeUpdated, string(row.Data))
	}
	// A subagent's own session.
	insertOpenCodeV2Row(t, writer, "msg_child", "ses_child", 1, 1790000009000, openCodeV2Message(1790000008000, 1790000009000, 10, 2,
		openCodeV2Tool("call_child_read", "read", `{"path":"/repo/sub/child.go"}`, `"status":"completed","content":[{"type":"text","text":"x"}]`, 1790000008100, 1790000008200, 1790000008300)))
	// A session of another worker must not be read.
	insertOpenCodeV2Row(t, writer, "msg_other", "ses_other", 1, 1790000009500, openCodeV2Message(1790000008000, 1790000009000, 10, 2,
		openCodeV2Tool("call_other", "read", `{"path":"/elsewhere/a.go"}`, `"status":"completed"`, 1, 2, 3)))

	ingestor, sessionID, sourceID, listCalls := openCodeV2Ingestor(t, path, now)
	if _, err := ingestor.Ingest(ctx, sourceID); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	calls := listCalls(t)
	byID := map[string]domain.ToolCall{}
	for _, c := range calls {
		byID[c.ToolUseID] = c
	}
	// Listed: 3 commands, 2 MCP calls and the running command; 3 file calls
	// and the child's read. Search calls are recorded but not listed.
	if len(calls) != 10 {
		t.Fatalf("%d calls listed: %+v", len(calls), calls)
	}
	ok := byID["call_cmd_ok"]
	if ok.Command != "go test ./..." ||
		ok.ExitCode == nil || *ok.ExitCode != 0 || ok.Failed || ok.InSubagent || ok.EndedAt == nil || ok.EndedAt.Sub(ok.StartedAt) != 1250*time.Millisecond {
		t.Fatalf("command = %+v", ok)
	}
	if bad := byID["call_cmd_fail"]; !bad.Failed || bad.ExitCode == nil || *bad.ExitCode != 2 {
		t.Fatalf("failed command = %+v", bad)
	}
	mcp := byID["call_mcp_ok"]
	if mcp.Kind != domain.ToolCallMCP || mcp.MCPServer != "acme" || mcp.Name != "lookup_item" {
		t.Fatalf("mcp = %+v", mcp)
	}
	if read := byID["call_read_ok"]; read.FilePath != "internal/app/main.go" || read.Kind != domain.ToolCallRead {
		t.Fatalf("read = %+v", read)
	}
	if child := byID["call_child_read"]; child.FilePath != "sub/child.go" {
		t.Fatalf("child call = %+v", child)
	}
	if _, seen := byID["call_other"]; seen {
		t.Fatal("recorded a call of another session")
	}
	if running := byID["call_cmd_running"]; running.EndedAt != nil {
		t.Fatalf("running = %+v", running)
	}
	before := len(calls)

	// OpenCode finishes the running call in place, and a restart reads
	// everything again: no row is added, the call moves from running to ok.
	insertOpenCodeV2Row(t, writer, "msg_fix0003", openCodeV2Root, 5, 1790000012000, openCodeV2Message(1790000003000, 1790000012000, 5, 1,
		openCodeV2Tool("call_cmd_running", "shell", `{"command":"sleep 600"}`, `"status":"completed","content":[{"type":"text","text":"done"}],"metadata":{"exit":0,"status":"completed"}`, 1790000003000, 1790000003010, 1790000011000)))
	if _, err := ingestor.Ingest(ctx, sourceID); err != nil {
		t.Fatalf("ingest again: %v", err)
	}
	after := listCalls(t)
	if len(after) != before {
		t.Fatalf("a re-read row changed the row count: %d -> %d", before, len(after))
	}
	for _, c := range after {
		if c.ToolUseID == "call_cmd_running" && (c.EndedAt == nil || c.OutputExcerpt != "done") {
			t.Fatalf("finished call = %+v", c)
		}
	}
	_ = sessionID
}

func TestIngestorReadsOpenCodeV2UsageOnlyFromFinishedResponsesAndFeedsTheMCPEstimate(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1790100000, 0).UTC()
	path, writer := openCodeV2FixtureDB(t)
	t0 := int64(1790000000000)
	mcpText := strings.Repeat("x", 1200)
	// First response: 1000 tokens in, 50 out, one MCP call (ended before it finished).
	insertOpenCodeV2Row(t, writer, "msg_1", openCodeV2Root, 1, t0+2000, openCodeV2Message(t0, t0+2000, 1000, 50,
		openCodeV2Tool("call_mcp", "acme_lookup_item", `{"id":"private"}`, `"status":"completed","content":[{"type":"text","text":"`+mcpText+`"}]`, t0+100, t0+200, t0+900)))
	// Second response still streaming: no usage yet.
	insertOpenCodeV2Row(t, writer, "msg_2", openCodeV2Root, 2, t0+3000, openCodeV2Message(t0+2500, 0, 0, 0))

	store, session := seedUsageTestSession(t, t.TempDir(), "usage", domain.HarnessOpenCodeV2, domain.ActivityActive, openCodeV2Root, now)
	binding := seedUsageTestBinding(t, store, session, openCodeV2Root, domain.UsageBindingActive, now)
	identity, err := usagesvc.SourceIdentity(ctx, path)
	mustNoError(t, err)
	source, err := store.InsertUsageSource(ctx, domain.UsageSourceRecord{
		BindingID: binding.ID, Kind: domain.UsageSourceOpenCodeV2DB, NativeSessionID: openCodeV2Root,
		ArtifactPath: path, FileIdentity: identity, State: domain.UsageSourcePending, UpdatedAt: now,
	})
	mustNoError(t, err)
	ingestor := NewIngestor(store, IngestorConfig{Clock: func() time.Time { return now }, ToolCalls: store})
	_, err = ingestor.Ingest(ctx, source.ID)
	mustNoError(t, err)
	assertTokenAggregate(t, store, session.ID, 1050)

	// The streaming response finishes: it carries the MCP result (300 more
	// tokens of context than the first response plus its own 50 output).
	insertOpenCodeV2Row(t, writer, "msg_2", openCodeV2Root, 2, t0+6000, openCodeV2Message(t0+2500, t0+6000, 1350, 40))
	_, err = ingestor.Ingest(ctx, source.ID)
	mustNoError(t, err)
	assertTokenAggregate(t, store, session.ID, 1050+1390)
	// Reading the finished responses again changes nothing.
	_, err = ingestor.Ingest(ctx, source.ID)
	mustNoError(t, err)
	assertTokenAggregate(t, store, session.ID, 1050+1390)

	mcpCalls, err := store.ListMCPUsageCalls(ctx, session.ID)
	mustNoError(t, err)
	events, err := store.ListMCPUsageEvents(ctx, session.ID)
	mustNoError(t, err)
	usage := mcpusage.Estimate(mcpCalls, events)
	if len(usage) != 1 || usage[0].Server != "acme" || usage[0].ResponseBytes != 1200 {
		t.Fatalf("usage = %+v", usage)
	}
	if usage[0].Basis != domain.MCPBasisMeasuredDelta || usage[0].InjectedTokens != 300 {
		t.Fatalf("basis = %q injected = %d, want measured_delta 300", usage[0].Basis, usage[0].InjectedTokens)
	}
}

func TestOpenCodeV2UsagePersistsNoMessageContent(t *testing.T) {
	now := time.Unix(1790100000, 0).UTC()
	source := openCodeTestSource(domain.UsageSourceOpenCodeV2DB)
	source.NativeRootID = openCodeV2Root
	message := openCodeV2Message(1000, 2000, 10, 5,
		openCodeV2Tool("call_1", "shell", `{"command":"echo private-command-text"}`, `"status":"completed","content":[{"type":"text","text":"private-output-text"}]`, 1, 2, 3))
	data, _ := json.Marshal(openCodeV2Row{MessageID: "msg_1", SessionID: openCodeV2Root, Directory: "/repo", Message: json.RawMessage(message)})
	result := parseRecords(source, []jsonlRecord{{Data: data}}, 5, now)
	if result.err != nil || len(result.Events) != 1 || len(result.ToolEvents) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if encoded, _ := json.Marshal(result.Events); strings.Contains(string(encoded), "private") {
		t.Fatalf("usage event kept message content: %s", encoded)
	}
	if got := result.Events[0].CreatedAt; got.UnixMilli() != 1000 {
		t.Fatalf("usage sits at %v, want the response start", got)
	}
}

func TestReadOpenCodeV2MessagesOrdersByUpdateAndWalksTheSessionTree(t *testing.T) {
	ctx := context.Background()
	path, writer := openCodeV2FixtureDB(t)
	insertOpenCodeV2Row(t, writer, "msg_a", openCodeV2Root, 1, 5000, openCodeV2Message(1, 2, 1, 1))
	insertOpenCodeV2Row(t, writer, "msg_b", "ses_child", 1, 6000, openCodeV2Message(1, 2, 1, 1))
	insertOpenCodeV2Row(t, writer, "msg_x", "ses_other", 1, 5500, openCodeV2Message(1, 2, 1, 1))
	_, err := writer.Exec(`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES ('msg_idle', ?, 'idle', 2, 1, 9000, '{}')`, openCodeV2Root)
	mustNoError(t, err)
	db, err := openSQLiteUsageDB(ctx, path)
	mustNoError(t, err)
	defer db.Close()
	records, err := readOpenCodeV2Messages(ctx, db, openCodeV2Root, 0, 10)
	mustNoError(t, err)
	if len(records) != 2 || records[0].Offset >= records[1].Offset {
		t.Fatalf("records = %d", len(records))
	}
	var first, second openCodeV2Row
	mustNoError(t, json.Unmarshal(records[0].Data, &first))
	mustNoError(t, json.Unmarshal(records[1].Data, &second))
	if first.MessageID != "msg_a" || first.Child || second.MessageID != "msg_b" || !second.Child {
		t.Fatalf("rows = %+v %+v", first, second)
	}
	// A subagent's calls are flagged; the main session's are not.
	parsed := parseRecords(openCodeTestSource(domain.UsageSourceOpenCodeV2DB), records, records[1].Offset, time.Unix(1700000000, 0).UTC())
	if parsed.err != nil || len(parsed.Events) != 2 {
		t.Fatalf("parsed = %+v", parsed)
	}
	// A row rewritten in place is read again after the cursor.
	insertOpenCodeV2Row(t, writer, "msg_a", openCodeV2Root, 1, 7000, openCodeV2Message(1, 2, 2, 2))
	newer, err := readOpenCodeV2Messages(ctx, db, openCodeV2Root, records[1].Offset, 10)
	mustNoError(t, err)
	if len(newer) != 1 {
		t.Fatalf("rewritten rows = %d, want 1", len(newer))
	}
}

func TestParseOpenCodeV2ToolEventsFlagASubagentSessionAndKeepTheWorkspace(t *testing.T) {
	source := openCodeTestSource(domain.UsageSourceOpenCodeV2DB)
	message := openCodeV2Message(1000, 2000, 10, 5,
		openCodeV2Tool("call_1", "read", `{"path":"/repo/a/b.go"}`, `"status":"completed"`, 1, 2, 3))
	data, _ := json.Marshal(openCodeV2Row{MessageID: "msg_1", SessionID: "ses_child", Child: true, Directory: "/repo", Message: json.RawMessage(message)})
	result := parseRecords(source, []jsonlRecord{{Data: data}}, 5, time.Unix(1700000000, 0).UTC())
	if result.err != nil || len(result.ToolEvents) != 1 || !result.ToolEvents[0].Subagent || result.ToolEvents[0].FilePath() != "a/b.go" ||
		result.ToolEvents[0].Harness != domain.HarnessOpenCodeV2 {
		t.Fatalf("tool events = %+v", result.ToolEvents)
	}
}
