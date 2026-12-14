package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// legacyStored is what the recorder stored before the tool-event contract, for
// the fields any consumer reads.
type legacyStored struct {
	Kind, Name, MCPServer, Summary, Command, FilePath, OutputExcerpt string
	ExitCode                                                         *int
	Failed                                                           bool
	ResponseBytes                                                    *int64
	InSubagent                                                       bool
	StartedAt                                                        time.Time
	EndedAt                                                          *time.Time
}

func legacyOf(c domain.ToolCall) legacyStored {
	kind := c.Kind
	if kind == domain.ToolCallRead || kind == domain.ToolCallEdit {
		kind = domain.ToolCallTool
	}
	return legacyStored{kind, c.Name, c.MCPServer, c.Summary, c.Command, c.FilePath, c.OutputExcerpt, c.ExitCode, c.Failed, c.ResponseBytes, c.InSubagent, c.StartedAt, c.EndedAt}
}

// A contract-shaped fact must store exactly what the legacy-shaped fact of the
// same call stored: the contract adds columns, it changes none of the old ones.
func TestRecordToolCallStoresTheSameLegacyFieldsForContractFacts(t *testing.T) {
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	code, size := 1, int64(42)
	cases := map[string][2]SessionToolCallFacts{
		"command": {
			{Kind: "command", Name: "Bash", Command: "go test", Summary: "Run", OutputExcerpt: "FAIL", ExitCode: &code, Failed: true},
			{Kind: "command", Name: "Bash", Command: "go test", Summary: "Run", OutputExcerpt: "FAIL", ExitCode: &code, Failed: true,
				ToolName: "Bash", Harness: "claude-code", Source: "hook", Status: "failed", TimeOrigin: "received"},
		},
		"mcp": {
			{Kind: "mcp", Name: "get", MCPServer: "figma", ResponseBytes: &size, Subagent: true},
			{Kind: "mcp", Name: "get", MCPServer: "figma", ResponseBytes: &size, Subagent: true,
				ToolName: "mcp__figma__get", MCPTool: "get", Harness: "claude-code", Source: "hook", Status: "ok"},
		},
		"skill": {
			{Kind: "skill", Name: "brainstorming"},
			{Kind: "skill", Name: "brainstorming", ToolName: "Skill", Harness: "claude-code", Source: "hook"},
		},
		"file edit": {
			{Kind: "tool", Name: "Edit", FilePath: "src/a.go"},
			{Kind: "edit", Name: "Edit", FilePath: "src/a.go", ToolName: "Edit", Harness: "claude-code", Source: "hook"},
		},
		"file read": {
			{Kind: "tool", Name: "Read", FilePath: "src/a.go"},
			{Kind: "read", Name: "Read", FilePath: "src/a.go", ToolName: "Read", Harness: "claude-code", Source: "hook"},
		},
	}
	for name, pair := range cases {
		for _, event := range []string{"pre-tool-use", "post-tool-use"} {
			old, now := &captureRecorder{}, &captureRecorder{}
			recordToolCall(context.Background(), old, "s1", event, "t1", at, &pair[0])
			recordToolCall(context.Background(), now, "s1", event, "t1", at, &pair[1])
			if len(old.calls) != 1 || len(now.calls) != 1 {
				t.Fatalf("%s %s: stored %d legacy and %d contract calls", name, event, len(old.calls), len(now.calls))
			}
			if a, b := legacyOf(old.calls[0]), legacyOf(now.calls[0]); !jsonEqual(a, b) {
				t.Errorf("%s %s:\n legacy   %+v\n contract %+v", name, event, a, b)
			}
		}
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestRecordToolCallStoresTheContractFields(t *testing.T) {
	rec := &captureRecorder{}
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	recordToolCall(context.Background(), rec, "s1", "pre-tool-use", "t1", at, &SessionToolCallFacts{
		Kind: "mcp", Name: "get", MCPServer: "figma", ToolName: "mcp__figma__get", MCPTool: "get", Harness: "claude-code", Source: "hook",
	})
	recordToolCall(context.Background(), rec, "s1", "post-tool-use", "t2", at, &SessionToolCallFacts{Kind: "search", Name: "Grep", Command: "leak", OutputExcerpt: "leak", FilePath: "leak"})
	recordToolCall(context.Background(), rec, "s1", "post-tool-use", "t3", at, &SessionToolCallFacts{Kind: "web", Name: "WebFetch", Harness: "not-a-harness", Source: "elsewhere", Status: "bogus"})
	if len(rec.calls) != 3 {
		t.Fatalf("calls = %+v", rec.calls)
	}
	mcp := rec.calls[0]
	if mcp.Harness != domain.HarnessClaudeCode || mcp.Source != "hook" || mcp.ToolName != "mcp__figma__get" || mcp.MCPTool != "get" ||
		mcp.Status != "running" || mcp.TimeOrigin != "received" {
		t.Fatalf("mcp = %+v", mcp)
	}
	search := rec.calls[1]
	if search.Kind != "search" || search.Name != "Grep" || search.Command != "" || search.OutputExcerpt != "" || search.FilePath != "" || search.Status != "ok" {
		t.Fatalf("a search keeps its name only: %+v", search)
	}
	web := rec.calls[2]
	if web.Harness != "" || web.Source != "" || web.Status != "ok" {
		t.Fatalf("unknown harness, source and status must not be stored: %+v", web)
	}
}

func TestRecordToolCallPrefersTheHarnessClock(t *testing.T) {
	rec := &captureRecorder{}
	received := time.Date(2026, 12, 10, 9, 0, 5, 0, time.UTC)
	started := received.Add(-3 * time.Second)
	ended := received.Add(-time.Second)
	recordToolCall(context.Background(), rec, "s1", "post-tool-use", "t1", received, &SessionToolCallFacts{
		Kind: "command", Name: "exec", Command: "ls", StartedAt: &started, EndedAt: &ended,
	})
	c := rec.calls[0]
	if !c.StartedAt.Equal(started) || c.EndedAt == nil || !c.EndedAt.Equal(ended) || c.TimeOrigin != "harness" {
		t.Fatalf("call = %+v", c)
	}
}

func TestRecordToolCallsStoresFurtherCallsUnderTheirOwnIDs(t *testing.T) {
	rec := &captureRecorder{}
	at := time.Now().UTC()
	more := []SessionToolCallFacts{{Kind: "search", Name: "Grep", ToolUseID: "b"}, {Kind: "search", Name: "Glob"}}
	recordToolCalls(context.Background(), rec, "s1", "pre-tool-use", "a", at, &SessionToolCallFacts{Kind: "search", Name: "Grep", ToolUseID: "ignored"}, &more)
	if len(rec.calls) != 2 || rec.calls[0].ToolUseID != "a" || rec.calls[1].ToolUseID != "b" {
		t.Fatalf("calls = %+v: the first uses the signal's id, a further call without an id is dropped", rec.calls)
	}
}

// The tool-calls API lists commands, skills and MCP calls only. A kind the
// contract adds must not appear unless asked for, and it cannot be asked for.
func TestToolCallsAPIStillAcceptsOnlyItsOriginalKinds(t *testing.T) {
	log := &fakeActivityLog{mode: domain.SessionModeTUI, known: true}
	h := activityRouter(log)
	for _, kind := range []string{"read", "edit", "search", "web", "subagent", "other", "tool"} {
		if rec := getJSON(h, "/api/v1/sessions/s1/tool-calls?kind="+kind); rec.Code != http.StatusBadRequest {
			t.Errorf("kind=%s: status %d, want 400", kind, rec.Code)
		}
	}
	for _, kind := range []string{"", "command", "skill", "mcp"} {
		path := "/api/v1/sessions/s1/tool-calls"
		if kind != "" {
			path += "?kind=" + kind
		}
		if rec := getJSON(h, path); rec.Code != http.StatusOK || log.lastKind != kind {
			t.Errorf("kind=%q: status %d, asked the store for %q", kind, rec.Code, log.lastKind)
		}
	}
}

func TestToolCapabilitiesEndpointDeclaresEveryAgent(t *testing.T) {
	rec := getJSON(activityRouter(&fakeActivityLog{}), "/api/v1/agents/tool-capabilities")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var out ListToolCapabilitiesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Agents) != len(domain.AllHarnesses) {
		t.Fatalf("%d agents declared, want %d", len(out.Agents), len(domain.AllHarnesses))
	}
	by := map[string]AgentToolCapabilities{}
	for _, a := range out.Agents {
		by[a.Agent] = a
	}
	claude, codex, grok, cline, stakpak := by["claude-code"], by["codex"], by["grok"], by["cline"], by["stakpak"]
	if claude.Status != "provided" || codex.Status != "provided" || grok.Status != "provided" || cline.Status != "not_yet" || stakpak.Status != "not_available" {
		t.Fatalf("statuses: claude=%s codex=%s grok=%s cline=%s stakpak=%s", claude.Status, codex.Status, grok.Status, cline.Status, stakpak.Status)
	}
	for _, f := range codex.Fields {
		if f.Status != "provided" || f.Source != "transcript" {
			t.Fatalf("codex field %+v must come from the rollout", f)
		}
	}
	for _, f := range cline.Fields {
		if f.Status != "not_yet" || f.Reason == "" {
			t.Fatalf("cline field %+v must say why it is missing", f)
		}
	}
	// Grok has a chat driver only: what it gives comes from chat, and what it
	// cannot give says why.
	for _, f := range grok.Fields {
		switch f.Status {
		case "provided":
			if f.Source != "chat" {
				t.Fatalf("grok field %+v must come from chat", f)
			}
		default:
			if f.Reason == "" {
				t.Fatalf("grok field %+v must say why it is missing", f)
			}
		}
	}
	if !strings.Contains(rec.Body.String(), `"fields"`) {
		t.Fatal("fields missing from the response")
	}
}

// The tool-calls response keeps exactly its pre-contract fields: the contract's
// new columns are stored, never served here.
func TestToolCallsResponseKeepsItsPreContractShape(t *testing.T) {
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	log := &fakeActivityLog{mode: domain.SessionModeTUI, known: true, tui: []domain.ToolCall{{
		ID: "7", SessionID: "s1", ToolUseID: "t", Kind: domain.ToolCallCommand, Name: "Bash", Command: "go test ./...", StartedAt: at,
		Harness: domain.HarnessClaudeCode, Source: "hook", ToolName: "Bash", MCPTool: "x", Status: "ok", TimeOrigin: "received",
	}}}
	rec := getJSON(activityRouter(log), "/api/v1/sessions/s1/tool-calls")
	var out struct {
		ToolCalls []map[string]json.RawMessage `json:"toolCalls"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.ToolCalls) != 1 {
		t.Fatalf("body %s err=%v", rec.Body, err)
	}
	want := []string{"category", "command", "durationMs", "endedAt", "exitCode", "failed", "id", "kind", "mcpServer", "name", "output", "outputTruncated", "startedAt", "summary"}
	var got []string
	for k := range out.ToolCalls[0] {
		got = append(got, k)
	}
	sortStrings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("fields = %v, want %v", got, want)
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
