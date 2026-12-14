package toolevents

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func copilotFixture(t *testing.T, pairs *CallPairs) []domain.ToolEvent {
	t.Helper()
	f, err := os.Open("testdata/copilot_events.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []domain.ToolEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		out = append(out, pairs.Events(sc.Bytes())...)
	}
	return out
}

func TestCopilotPairsStartAndCompleteEvents(t *testing.T) {
	if (Copilot{}).Verified() {
		t.Fatal("no real Copilot event log was available")
	}
	call, end := piByID(copilotFixture(t, NewCopilotCalls()))
	c := call["tc-bash"]
	if c.Kind != domain.ToolCallCommand || c.Command != "go test ./..." || c.Summary != "Run tests" || c.StartedAt == nil ||
		c.StartedAt.UnixMilli() != 1790848805000 || c.Harness != domain.HarnessCopilot || c.TimeOrigin != domain.ToolTimeHarness {
		t.Fatalf("bash call = %+v", c)
	}
	e := end["tc-bash"]
	if e.Status != domain.ToolStatusOK || e.OutputExcerpt != "ok  app 0.4s" || e.EndedAt == nil || e.EndedAt.UnixMilli() != 1790848807500 || e.Command != "" {
		t.Fatalf("bash end = %+v", e)
	}
	if v := end["tc-view"]; v.Kind != domain.ToolCallRead || v.FilePath() != "main.go" || v.OutputExcerpt != "" {
		t.Fatalf("view end = %+v", v)
	}
	if ed := end["tc-edit"]; ed.Kind != domain.ToolCallEdit || ed.Status != domain.ToolStatusFailed || ed.FilePath() != "main.go" {
		t.Fatalf("edit end = %+v", ed)
	}
	m := end["tc-mcp"]
	if m.Kind != domain.ToolCallMCP || m.MCPServer != "github" || m.MCPTool != "create_issue" || m.ResponseBytes == nil || *m.ResponseBytes != int64(len("INVENTED RESULT 123")) {
		t.Fatalf("mcp end = %+v", m)
	}
	if s := call["tc-sub"]; !s.Subagent {
		t.Fatalf("a call with a parent call is a subagent's: %+v", s)
	}
	for _, id := range []string{"tc-intent", "tc-orphan"} {
		if _, ok := call[id]; ok {
			t.Errorf("%s recorded as a call", id)
		}
		if _, ok := end[id]; ok {
			t.Errorf("%s recorded as a result", id)
		}
	}
}

func TestCopilotNeverCarriesInputsOrOutputsOfNonCommands(t *testing.T) {
	for _, e := range copilotFixture(t, NewCopilotCalls()) {
		b, _ := json.Marshal(e)
		for _, secret := range []string{"INVENTED OLD", "INVENTED NEW", "INVENTED FILE CONTENT", "INVENTED TITLE", "INVENTED RESULT", "INVENTED INTENT", "invented request"} {
			if strings.Contains(string(b), secret) {
				t.Errorf("event %s leaks %q", e.ID, secret)
			}
		}
	}
	// A complete event read on its own, without its call, carries nothing to keep.
	got := Copilot{}.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: CopilotRecordEvent,
		Payload: []byte(`{"type":"tool.execution_complete","timestamp":"2026-10-01T10:00:07Z","data":{"toolCallId":"x","success":true,"result":{"content":"SECRET OUT"}}}`)})
	if len(got) != 1 || got[0].Kind != "" || got[0].OutputExcerpt != "" || got[0].ResponseBytes != nil {
		t.Fatalf("lone complete = %+v", got)
	}
}
