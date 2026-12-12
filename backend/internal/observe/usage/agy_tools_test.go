package usage

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/mcpusage"
	usagesvc "github.com/aoagents/agent-orchestrator/backend/internal/service/usage"
)

// The conversation fixture has the table layout of an agy 1.5.27 database
// (steps with metadata and step_payload blobs, gen_metadata, the trajectory
// metadata blob) and invented content.

var agyToolBase = time.Date(2026, 11, 4, 11, 6, 0, 0, time.UTC)

func agyStamp(number uint64, at time.Time) []byte {
	return agyBytes(number, agyConcat(agyVarint(1, uint64(at.Unix())), agyVarint(2, uint64(at.Nanosecond()))))
}

type agyHistory struct {
	state uint64
	at    time.Duration
}

// agyToolMetadata is the metadata of a type-132 step. Times are offsets from
// agyToolBase.
func agyToolMetadata(id, name, args string, created, ended time.Duration, history ...agyHistory) []byte {
	var hist []byte
	var started time.Time
	for _, h := range history {
		hist = append(hist, agyBytes(1, agyConcat(agyVarint(1, h.state), agyStamp(2, agyToolBase.Add(h.at))))...)
		if h.state == 2 {
			started = agyToolBase.Add(h.at)
		}
	}
	out := agyConcat(
		agyStamp(1, agyToolBase.Add(created)), agyVarint(3, 2),
		agyBytes(4, agyConcat(agyBytes(1, []byte(id)), agyBytes(2, []byte(name)), agyBytes(3, []byte(args)))),
		agyStamp(8, agyToolBase.Add(ended)), agyBytes(26, hist),
	)
	if !started.IsZero() {
		out = append(out, agyStamp(32, started)...)
	}
	return out
}

func agyToolPayload(text string, exit *uint64, output string) []byte {
	body := agyBytes(1, []byte(text))
	if exit != nil {
		terminal := agyConcat(agyBytes(1, []byte("cmd")), agyVarint(3, *exit), agyBytes(4, []byte(output)))
		body = append(body, agyBytes(3, agyBytes(10, agyBytes(3, terminal)))...)
	}
	return agyConcat(agyVarint(1, 132), agyBytes(140, agyBytes(2, body)))
}

// agyResponseStep is a model-response step (type 15) finished at the offset.
func agyResponseStep(responseID string, at time.Duration) []byte {
	return agyStep(responseID, agyToolBase.Add(at))
}

type agyToolFixture struct {
	path   string
	insert func(idx int64, data []byte)
	step   func(idx, stepType int64, metadata, payload []byte)
}

func newAgyToolFixture(t *testing.T) agyToolFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), agyTestConversationID+".db")
	writer, err := sql.Open("sqlite", path)
	mustNoError(t, err)
	t.Cleanup(func() { _ = writer.Close() })
	for _, ddl := range []string{
		"CREATE TABLE `gen_metadata` (`idx` integer,`data` blob,`size` integer NOT NULL DEFAULT 0,PRIMARY KEY (`idx`))",
		"CREATE TABLE `steps` (`idx` integer,`step_type` integer NOT NULL DEFAULT 0,`status` integer NOT NULL DEFAULT 0,`has_subtrajectory` numeric NOT NULL DEFAULT false,`metadata` blob,`error_details` blob,`permissions` blob,`task_details` blob,`render_info` blob,`step_payload` blob,`step_format` integer NOT NULL DEFAULT 0,PRIMARY KEY (`idx`))",
		"CREATE TABLE `trajectory_metadata_blob` (`id` text DEFAULT \"main\",`data` blob,PRIMARY KEY (`id`))",
	} {
		_, err = writer.Exec(ddl)
		mustNoError(t, err)
	}
	_, err = writer.Exec(`INSERT INTO trajectory_metadata_blob (id, data) VALUES ('main', ?)`,
		agyBytes(1, agyBytes(1, []byte("file:///work/app"))))
	mustNoError(t, err)
	return agyToolFixture{
		path: path,
		insert: func(idx int64, data []byte) {
			t.Helper()
			_, err := writer.Exec(`INSERT OR REPLACE INTO gen_metadata (idx, data, size) VALUES (?, ?, ?)`, idx, data, len(data))
			mustNoError(t, err)
		},
		step: func(idx, stepType int64, metadata, payload []byte) {
			t.Helper()
			_, err := writer.Exec(`INSERT OR REPLACE INTO steps (idx, step_type, status, metadata, step_payload) VALUES (?, ?, 3, ?, ?)`, idx, stepType, metadata, payload)
			mustNoError(t, err)
		},
	}
}

func agyHist(states ...any) []agyHistory {
	var out []agyHistory
	for i := 0; i < len(states); i += 2 {
		out = append(out, agyHistory{uint64(states[i].(int)), states[i+1].(time.Duration)})
	}
	return out
}

func u64(v uint64) *uint64 { return &v }

// agyConversation lays out three model responses with the tool calls each asked
// for between its step and the next response's, the way agy writes them.
func agyConversation(f agyToolFixture) {
	s := time.Second
	// Response 0 asks for an MCP call that returns 1000 bytes.
	f.insert(0, agyGeneration(1318, 1000, 50, 0, 10, "resp0", "gemini-3.8-flash-high"))
	f.step(0, 15, agyResponseStep("resp0", 0), nil)
	f.step(1, 132, agyToolMetadata("aa11_mcp001", "call_mcp_tool",
		`{"ServerName":"docs","ToolName":"search","Arguments":"{\"q\":\"SECRET-ARG\"}"}`, 0, 3*s,
		agyHist(1, 0*s, 2, 1*s, 3, 3*s)...), agyToolPayload(strings.Repeat("r", 1000), nil, ""))
	// Response 1 re-reads the first context (1000 cached) and the MCP result
	// added 250 tokens.
	f.insert(1, agyGeneration(1318, 300, 30, 1000, 5, "resp1", ""))
	f.step(2, 15, agyResponseStep("resp1", 5*s), nil)
	f.step(3, 132, agyToolMetadata("aa11_cmd001", "run_command",
		`{"CommandLine":"go test ./...","toolSummary":"Run the tests","WaitMsBeforeAsync":5000}`, 5*s, 7*s,
		agyHist(1, 5*s, 2, 6*s, 3, 7*s)...), agyToolPayload("ran", u64(1), "FAIL\n"))
	// Response 2 follows the command; it asked for an edit.
	f.insert(2, agyGeneration(1318, 100, 20, 1500, 5, "resp2", ""))
	f.step(4, 15, agyResponseStep("resp2", 9*s), nil)
	f.step(5, 132, agyToolMetadata("aa11_edit01", "edit_file",
		`{"Path":"/work/app/main.go","Target":"SECRET-OLD","Replacement":"SECRET-NEW"}`, 9*s, 10*s,
		agyHist(1, 9*s, 2, 9*s+500*time.Millisecond, 3, 10*s)...), agyToolPayload("SECRET-RESULT", nil, ""))
}

func TestReadAgyConversationRecordsToolStepsWithTheUsageCursor(t *testing.T) {
	f := newAgyToolFixture(t)
	agyConversation(f)
	ctx := context.Background()
	db, err := openSQLiteUsageDB(ctx, f.path)
	mustNoError(t, err)
	defer func() { _ = db.Close() }()

	records, err := readAgyGenerations(ctx, db, agyTestConversationID, 0, 10)
	mustNoError(t, err)
	var usageRows, toolRows int
	for _, r := range records {
		if strings.HasPrefix(string(r.Data), `{"tool":`) {
			toolRows++
			if r.Offset != 3 {
				t.Fatalf("tool record at offset %d, want the last usage row's (3)", r.Offset)
			}
			continue
		}
		usageRows++
	}
	if usageRows != 3 || toolRows != 3 {
		t.Fatalf("records = %d usage, %d tool", usageRows, toolRows)
	}
	source := usageSource(domain.UsageSourceAgyConversation)
	source.NativeRootID = agyTestConversationID
	result := parseRecords(source, records, 3, time.Now())
	if result.err != nil || len(result.Events) != 3 || result.Cursor.AnomalyCount != 0 || len(result.ToolEvents) != 3 {
		t.Fatalf("result = %+v", result)
	}
	byID := map[string]domain.ToolEvent{}
	for _, e := range result.ToolEvents {
		byID[e.ID] = e
	}
	mcp, cmd, edit := byID["aa11_mcp001"], byID["aa11_cmd001"], byID["aa11_edit01"]
	if mcp.Kind != domain.ToolCallMCP || mcp.MCPServer != "docs" || mcp.ResponseBytes == nil || *mcp.ResponseBytes != 1000 ||
		mcp.Harness != domain.HarnessAgy || mcp.TimeOrigin != domain.ToolTimeHarness {
		t.Fatalf("mcp = %+v", mcp)
	}
	if cmd.Kind != domain.ToolCallCommand || !cmd.Failed() || cmd.ExitCode == nil || *cmd.ExitCode != 1 || cmd.OutputExcerpt != "FAIL\n" ||
		cmd.StartedAt.UnixMilli() != agyToolBase.Add(6*time.Second).UnixMilli() {
		t.Fatalf("command = %+v", cmd)
	}
	// The workspace the reader found makes the path relative.
	if edit.Kind != domain.ToolCallEdit || edit.FilePath() != "main.go" || edit.Subagent {
		t.Fatalf("edit = %+v", edit)
	}

	// The next read starts after the first two rows: it re-reads the calls of
	// the response before its first new one (which may have been in flight) but
	// not the older ones.
	next, err := readAgyGenerations(ctx, db, agyTestConversationID, 2, 10)
	mustNoError(t, err)
	nextResult := parseRecords(source, next, 3, time.Now())
	if len(nextResult.Events) != 1 || len(nextResult.ToolEvents) != 2 {
		t.Fatalf("second read = %d usage events, %d tool events", len(nextResult.Events), len(nextResult.ToolEvents))
	}
	for _, e := range nextResult.ToolEvents {
		if e.ID == "aa11_mcp001" {
			t.Fatal("re-read a call of a response that is two behind the cursor")
		}
	}
}

func TestAgyToolStepsNeverCarryArgumentsOrResults(t *testing.T) {
	f := newAgyToolFixture(t)
	agyConversation(f)
	ctx := context.Background()
	db, err := openSQLiteUsageDB(ctx, f.path)
	mustNoError(t, err)
	defer func() { _ = db.Close() }()
	records, err := readAgyGenerations(ctx, db, agyTestConversationID, 0, 10)
	mustNoError(t, err)
	for _, r := range records {
		if strings.Contains(string(r.Data), "SECRET") || strings.Contains(string(r.Data), "rrrrrrrr") {
			t.Fatalf("a record carries content: %s", r.Data)
		}
	}
}

func TestAgyUsageSurvivesADatabaseWithoutToolTables(t *testing.T) {
	path, insert := agyFixtureDB(t) // steps without step_payload, no trajectory blob
	insert(0, agyGeneration(1318, 8214, 532, 0, 485, "yFLbauGaL", "gemini-3.8-flash-high"))
	ctx := context.Background()
	db, err := openSQLiteUsageDB(ctx, path)
	mustNoError(t, err)
	defer func() { _ = db.Close() }()
	records, err := readAgyGenerations(ctx, db, agyTestConversationID, 0, 10)
	if err != nil || len(records) != 1 {
		t.Fatalf("records = %+v err = %v", records, err)
	}
}

func TestIngestorRecordsAgyToolCallsOnceAndFeedsTheMCPEstimate(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	f := newAgyToolFixture(t)
	s := time.Second
	// The conversation as the first read sees it: two responses, the command
	// still running.
	f.insert(0, agyGeneration(1318, 1000, 50, 0, 10, "resp0", "gemini-3.8-flash-high"))
	f.step(0, 15, agyResponseStep("resp0", 0), nil)
	f.step(1, 132, agyToolMetadata("aa11_mcp001", "call_mcp_tool", `{"ServerName":"docs","ToolName":"search","Arguments":"{}"}`, 0, 3*s,
		agyHist(1, 0*s, 2, 1*s, 3, 3*s)...), agyToolPayload(strings.Repeat("r", 1000), nil, ""))
	f.insert(1, agyGeneration(1318, 300, 30, 1000, 5, "resp1", ""))
	f.step(2, 15, agyResponseStep("resp1", 5*s), nil)
	f.step(3, 132, agyToolMetadata("aa11_cmd001", "run_command", `{"CommandLine":"go test ./...","toolSummary":"Run the tests"}`, 5*s, 6*s,
		agyHist(1, 5*s, 2, 6*s)...), nil)

	store, session := seedUsageTestSession(t, t.TempDir(), "usage", domain.HarnessAgy, domain.ActivityActive, agyTestConversationID, now)
	binding := seedUsageTestBinding(t, store, session, agyTestConversationID, domain.UsageBindingActive, now)
	identity, err := usagesvc.SourceIdentity(ctx, f.path)
	mustNoError(t, err)
	source, err := store.InsertUsageSource(ctx, domain.UsageSourceRecord{
		BindingID: binding.ID, Kind: domain.UsageSourceAgyConversation, NativeSessionID: agyTestConversationID,
		ArtifactPath: f.path, FileIdentity: identity, State: domain.UsageSourcePending, UpdatedAt: now,
	})
	mustNoError(t, err)
	ingestor := NewIngestor(store, IngestorConfig{Clock: func() time.Time { return now }, ToolCalls: store})
	list := func() []domain.ToolCall {
		t.Helper()
		all, err := store.ListToolCalls(ctx, session.ID, "", time.Time{}, 100)
		mustNoError(t, err)
		files, err := store.ListFileToolCalls(ctx, session.ID, time.Time{}, 100)
		mustNoError(t, err)
		return append(all, files...)
	}

	_, err = ingestor.Ingest(ctx, source.ID)
	mustNoError(t, err)
	first := list()
	if len(first) != 2 {
		t.Fatalf("first read recorded %+v", first)
	}
	for _, c := range first {
		if c.ToolUseID == "aa11_cmd001" && (c.EndedAt != nil || c.Command != "go test ./...") {
			t.Fatalf("running command = %+v", c)
		}
	}

	// agy finishes the command in place and writes the next response and an
	// edit. The re-read must update the command, not add a row.
	f.step(3, 132, agyToolMetadata("aa11_cmd001", "run_command", `{"CommandLine":"go test ./...","toolSummary":"Run the tests"}`, 5*s, 7*s,
		agyHist(1, 5*s, 2, 6*s, 3, 7*s)...), agyToolPayload("ran", u64(0), "ok\n"))
	f.insert(2, agyGeneration(1318, 100, 20, 1500, 5, "resp2", ""))
	f.step(4, 15, agyResponseStep("resp2", 9*s), nil)
	f.step(5, 132, agyToolMetadata("aa11_edit01", "edit_file", `{"Path":"/work/app/main.go"}`, 9*s, 10*s,
		agyHist(1, 9*s, 2, 9*s+500*time.Millisecond, 3, 10*s)...), agyToolPayload("x", nil, ""))
	_, err = ingestor.Ingest(ctx, source.ID)
	mustNoError(t, err)
	after := list()
	if len(after) != 3 {
		t.Fatalf("second read: %d rows, want 3: %+v", len(after), after)
	}
	for _, c := range after {
		switch c.ToolUseID {
		case "aa11_cmd001":
			if c.EndedAt == nil || c.Failed || c.ExitCode == nil || *c.ExitCode != 0 || c.OutputExcerpt != "ok\n" || c.InSubagent {
				t.Fatalf("finished command = %+v", c)
			}
		case "aa11_edit01":
			if c.FilePath != "main.go" {
				t.Fatalf("edit = %+v", c)
			}
		}
	}

	// A third read of an unchanged database adds nothing.
	_, err = ingestor.Ingest(ctx, source.ID)
	mustNoError(t, err)
	if again := list(); len(again) != 3 {
		t.Fatalf("an unchanged read changed the rows: %d", len(again))
	}

	// The MCP estimate reads the same conversation's usage around the call: the
	// context grew by 300+1000-1000-50 = 250 tokens when the next response
	// carried the 1000-byte result.
	mcpCalls, err := store.ListMCPUsageCalls(ctx, session.ID)
	mustNoError(t, err)
	events, err := store.ListMCPUsageEvents(ctx, session.ID)
	mustNoError(t, err)
	usage := mcpusage.Estimate(mcpCalls, events)
	if len(usage) != 1 || usage[0].Server != "docs" || usage[0].Uses != 1 || usage[0].ResponseBytes != 1000 {
		t.Fatalf("usage = %+v", usage)
	}
	if usage[0].Basis != domain.MCPBasisMeasuredDelta || usage[0].InjectedTokens != 250 {
		t.Fatalf("basis = %q injected = %d, want measured_delta 250", usage[0].Basis, usage[0].InjectedTokens)
	}
}
