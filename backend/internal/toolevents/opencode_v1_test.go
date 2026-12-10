package toolevents

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func part(t *testing.T, o OpenCodeV1, raw string) []domain.ToolEvent {
	t.Helper()
	return o.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: OpenCodePartEvent, Payload: []byte(raw), Cwd: "/repo"})
}

func TestOpenCodeV1ToolParts(t *testing.T) {
	for _, h := range []domain.AgentHarness{domain.HarnessOpenCode, domain.HarnessKilocode} {
		o := OpenCodeV1{For: h}
		if o.Verified() {
			t.Fatal("no OpenCode 1 database was available to verify against")
		}
		sh := part(t, o, `{"type":"tool","callID":"c1","tool":"bash","state":{"status":"completed","input":{"command":"go test ./...","description":"Run tests"},"output":"FAIL","metadata":{"exit":1},"time":{"start":1790000000000,"end":1790000002000}}}`)
		if len(sh) != 1 || sh[0].Harness != h || sh[0].Kind != domain.ToolCallCommand || sh[0].Command != "go test ./..." || sh[0].Status != domain.ToolStatusFailed ||
			sh[0].ExitCode == nil || *sh[0].ExitCode != 1 || sh[0].OutputExcerpt != "FAIL" || sh[0].EndedAt.Sub(*sh[0].StartedAt).Seconds() != 2 {
			t.Fatalf("%s bash = %+v", h, sh)
		}
		run := part(t, o, `{"type":"tool","callID":"c2","tool":"read","state":{"status":"running","input":{"filePath":"/repo/a.go"},"time":{"start":1790000000000}}}`)
		if len(run) != 1 || run[0].Status != domain.ToolStatusRunning || run[0].EndedAt != nil || run[0].FilePath() != "a.go" {
			t.Fatalf("running read = %+v", run)
		}
		mcp := part(t, o, `{"type":"tool","callID":"c3","tool":"github_create_issue","state":{"status":"completed","input":{"title":"INVENTED TITLE"},"output":"INVENTED RESULT 123","time":{"start":1790000000000,"end":1790000001000}}}`)
		b, _ := json.Marshal(mcp)
		if len(mcp) != 1 || mcp[0].Kind != domain.ToolCallMCP || mcp[0].MCPServer != "github" || mcp[0].MCPTool != "create_issue" || *mcp[0].ResponseBytes != int64(len("INVENTED RESULT 123")) || strings.Contains(string(b), "INVENTED") {
			t.Fatalf("mcp = %s", b)
		}
		if got := part(t, o, `{"type":"text","text":"hi"}`); got != nil {
			t.Fatalf("a text part recorded %+v", got)
		}
	}
}
