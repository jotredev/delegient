package toolevents

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// piFixture feeds the invented session in testdata through the pairing, the way
// the usage reader does, and returns every event in order.
func piFixture(t *testing.T, calls *CallPairs) []domain.ToolEvent {
	t.Helper()
	f, err := os.Open("testdata/pi_session_v3.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []domain.ToolEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		out = append(out, calls.Events(sc.Bytes())...)
	}
	return out
}

// piByID keeps the last event of each call and the first (the call itself).
func piByID(events []domain.ToolEvent) (call, end map[string]domain.ToolEvent) {
	call, end = map[string]domain.ToolEvent{}, map[string]domain.ToolEvent{}
	for _, e := range events {
		if e.Status == domain.ToolStatusRunning {
			call[e.ID] = e
		} else {
			end[e.ID] = e
		}
	}
	return call, end
}

func TestPiCallAndResultMergeFacts(t *testing.T) {
	call, end := piByID(piFixture(t, NewPiCalls(Pi{For: domain.HarnessPi})))

	c := call["call_bash_ok"]
	if c.Kind != domain.ToolCallCommand || c.ToolName != "bash" || c.Command != "go test ./..." || c.Harness != domain.HarnessPi ||
		c.Source != domain.ToolSourceTranscript || c.TimeOrigin != domain.ToolTimeHarness ||
		c.StartedAt == nil || c.StartedAt.UnixMilli() != 1790848805000 {
		t.Fatalf("call = %+v", c)
	}
	e := end["call_bash_ok"]
	if e.Status != domain.ToolStatusOK || e.Command != "" || !strings.HasPrefix(e.OutputExcerpt, "ok  ") || e.ExitCode != nil ||
		e.EndedAt == nil || e.EndedAt.UnixMilli() != 1790848807000 {
		t.Fatalf("end = %+v", e)
	}

	f := end["call_bash_fail"]
	if f.Status != domain.ToolStatusFailed || f.ExitCode == nil || *f.ExitCode != 2 || !f.Failed() {
		t.Fatalf("failed command = %+v", f)
	}
	// The harness's own duration places the start before the end.
	if f.StartedAt == nil || f.EndedAt.Sub(*f.StartedAt).Milliseconds() != 1500 {
		t.Fatalf("duration = %v..%v", f.StartedAt, f.EndedAt)
	}
}

func TestPiFileToolsKeepOnlyPathsAndTakeThemFromTheCall(t *testing.T) {
	events := piFixture(t, NewPiCalls(Pi{For: domain.HarnessPi}))
	call, end := piByID(events)
	if got := call["call_read"]; got.Kind != domain.ToolCallRead || got.FilePath() != "src/main.go" {
		t.Fatalf("read call = %+v", got)
	}
	// The result names no path; it takes the call's.
	if got := end["call_read"]; got.Kind != domain.ToolCallRead || got.FilePath() != "src/main.go" || got.Status != domain.ToolStatusOK {
		t.Fatalf("read end = %+v", got)
	}
	if got := end["call_edit"]; got.Kind != domain.ToolCallEdit || got.Status != domain.ToolStatusFailed || got.FilePath() != "src/main.go" {
		t.Fatalf("edit end = %+v", got)
	}
	if got := call["call_write"]; got.Kind != domain.ToolCallEdit || got.FilePath() != "notes.txt" || got.ToolName != "write" {
		t.Fatalf("write call = %+v", got)
	}
	// A result whose call was never seen has no path to record.
	if _, ok := end["call_orphan_read"]; ok {
		t.Fatal("an orphan read result must be dropped")
	}
}

func TestPiSearchMCPAndUnknownTools(t *testing.T) {
	events := piFixture(t, NewPiCalls(Pi{For: domain.HarnessPi}))
	call, end := piByID(events)
	if g := call["call_grep"]; g.Kind != domain.ToolCallSearch || g.Command != "" || len(g.FilePaths) != 0 {
		t.Fatalf("grep = %+v", g)
	}
	m := end["call_mcp"]
	if m.Kind != domain.ToolCallMCP || m.MCPServer != "github" || m.MCPTool != "create_issue" || m.ResponseBytes == nil || *m.ResponseBytes != int64(len("INVENTED RESULT 123")) {
		t.Fatalf("mcp = %+v", m)
	}
	if _, ok := call["call_unknown"]; ok {
		t.Fatal("an unclassified tool must not be recorded")
	}
	if _, ok := end["call_unknown"]; ok {
		t.Fatal("an unclassified tool result must not be recorded")
	}
}

func TestPiNeverCarriesInputsOrOutputsOfNonCommands(t *testing.T) {
	for _, e := range piFixture(t, NewPiCalls(Pi{For: domain.HarnessPi})) {
		b, _ := json.Marshal(e)
		for _, secret := range []string{"INVENTED OLD", "INVENTED NEW", "INVENTED FILE BODY", "INVENTED FILE CONTENT", "INVENTED DIFF", "INVENTED PATCH", "INVENTED TITLE", "INVENTED RESULT", "INVENTED MATCHES", "SECRET_PATTERN", "invented request"} {
			if strings.Contains(string(b), secret) {
				t.Errorf("event %s leaks %q: %s", e.ID, secret, b)
			}
		}
		if e.Kind != domain.ToolCallCommand && (e.Command != "" || e.OutputExcerpt != "") {
			t.Errorf("non-command %s carries command or output: %+v", e.ID, e)
		}
	}
}

func TestPiReadingTheFileTwiceGivesTheSameEvents(t *testing.T) {
	calls := NewPiCalls(Pi{For: domain.HarnessPi})
	first := piFixture(t, calls)
	second := piFixture(t, calls)
	if len(first) != len(second) || len(first) == 0 {
		t.Fatalf("first read %d events, second %d", len(first), len(second))
	}
}

func TestPiFamilyAdaptersAreVerifiedOnlyForPi(t *testing.T) {
	if !(Pi{For: domain.HarnessPi}).Verified() {
		t.Fatal("pi is verified against real sessions")
	}
	for _, h := range []domain.AgentHarness{domain.HarnessOMP, domain.HarnessPrimeAgent} {
		if (Pi{For: h}).Verified() {
			t.Errorf("%s has no real session to verify against", h)
		}
	}
}
