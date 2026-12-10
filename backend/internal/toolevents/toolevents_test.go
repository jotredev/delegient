package toolevents

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type stubAdapter struct {
	harness  domain.AgentHarness
	verified bool
}

func (s stubAdapter) Harness() domain.AgentHarness { return s.harness }
func (s stubAdapter) Verified() bool               { return s.verified }
func (s stubAdapter) Extract(domain.ToolEventInput) []domain.ToolEvent {
	return []domain.ToolEvent{{ID: "x", Kind: domain.ToolCallOther}}
}

func hook(event, payload string) domain.ToolEventInput {
	return domain.ToolEventInput{Source: domain.ToolSourceHook, Event: event, Payload: []byte(payload)}
}

func TestRegistryUsesOnlyRegisteredVerifiedAdapters(t *testing.T) {
	r := NewRegistry()
	r.Register(stubAdapter{harness: domain.HarnessCodex, verified: false})
	r.Register(stubAdapter{harness: domain.HarnessGrok, verified: true})
	if _, ok := r.Lookup(domain.HarnessCodex); ok {
		t.Fatal("an unverified adapter must not be used")
	}
	if got := r.Extract(domain.HarnessCodex, hook("post-tool-use", "{}")); got != nil {
		t.Fatalf("an unverified adapter recorded %+v", got)
	}
	if got := r.Extract(domain.HarnessGemini, hook("post-tool-use", "{}")); got != nil {
		t.Fatalf("a harness with no adapter recorded %+v", got)
	}
	if got := r.Extract(domain.HarnessGrok, hook("post-tool-use", "{}")); len(got) != 1 {
		t.Fatalf("a verified adapter must be used: %+v", got)
	}
}

func TestDefaultRegistryShipsTheVerifiedAdapters(t *testing.T) {
	r := Default()
	for _, h := range domain.AllHarnesses {
		_, ok := r.Lookup(h)
		if want := h == domain.HarnessClaudeCode || h == domain.HarnessCodex || h == domain.HarnessOpenCodeV2 || h == domain.HarnessAgy || h == domain.HarnessPi; ok != want {
			t.Errorf("%s: adapter registered = %v, want %v", h, ok, want)
		}
	}
}

func TestClaudeCodeKindsAndFields(t *testing.T) {
	a := ClaudeCode{}
	one := func(event, payload string) domain.ToolEvent {
		t.Helper()
		got := a.Extract(hook(event, payload))
		if len(got) != 1 {
			t.Fatalf("%s %s: %d events", event, payload, len(got))
		}
		return got[0]
	}

	cmd := one("post-tool-use", `{"tool_name":"Bash","tool_use_id":"c1","tool_input":{"command":"ls"},"tool_response":{"stdout":"a","exit_code":2}}`)
	if cmd.ID != "c1" || cmd.Harness != domain.HarnessClaudeCode || cmd.Source != domain.ToolSourceHook || cmd.Kind != domain.ToolCallCommand ||
		cmd.ToolName != "Bash" || cmd.Command != "ls" || cmd.OutputExcerpt != "a" || cmd.Status != domain.ToolStatusFailed ||
		cmd.ExitCode == nil || *cmd.ExitCode != 2 || cmd.TimeOrigin != domain.ToolTimeReceived || cmd.StartedAt != nil || cmd.EndedAt != nil {
		t.Fatalf("command = %+v", cmd)
	}

	mcp := one("post-tool-use", `{"tool_name":"mcp__github__create_issue","tool_use_id":"m1","agent_id":"s","tool_input":{"title":"private"},"tool_response":"abc"}`)
	if mcp.Kind != domain.ToolCallMCP || mcp.MCPServer != "github" || mcp.MCPTool != "create_issue" || mcp.ToolName != "mcp__github__create_issue" ||
		mcp.ResponseBytes == nil || *mcp.ResponseBytes != 3 || !mcp.Subagent || mcp.Status != domain.ToolStatusOK || mcp.Command != "" {
		t.Fatalf("mcp = %+v", mcp)
	}

	if pre := one("pre-tool-use", `{"tool_name":"Skill","tool_use_id":"s1","tool_input":{"skill":"x"}}`); pre.Kind != domain.ToolCallSkill ||
		pre.SkillName != "x" || pre.Status != domain.ToolStatusRunning || pre.DisplayName() != "x" {
		t.Fatalf("skill = %+v", pre)
	}

	for tool, kind := range map[string]string{
		"Grep": domain.ToolCallSearch, "Glob": domain.ToolCallSearch,
		"WebFetch": domain.ToolCallWeb, "WebSearch": domain.ToolCallWeb,
		"Task": domain.ToolCallSubagent, "Agent": domain.ToolCallSubagent,
	} {
		e := one("pre-tool-use", `{"tool_name":"`+tool+`","tool_use_id":"n1","tool_input":{"pattern":"TOPSECRET","prompt":"TOPSECRET","url":"TOPSECRET"}}`)
		if e.Kind != kind || e.ToolName != tool || e.Command != "" || e.OutputExcerpt != "" || len(e.FilePaths) != 0 {
			t.Errorf("%s = %+v", tool, e)
		}
	}
	for tool, kind := range map[string]string{"Read": domain.ToolCallRead, "Edit": domain.ToolCallEdit, "Write": domain.ToolCallEdit, "MultiEdit": domain.ToolCallEdit} {
		e := one("post-tool-use", `{"tool_name":"`+tool+`","tool_use_id":"f1","cwd":"/ws","tool_input":{"file_path":"/ws/a.go","content":"TOPSECRET"}}`)
		if e.Kind != kind || e.FilePath() != "a.go" || e.OutputExcerpt != "" {
			t.Errorf("%s = %+v", tool, e)
		}
	}
	if e := one("post-tool-use-failure", `{"tool_name":"NotebookEdit","tool_use_id":"f2","tool_input":{"notebook_path":"/n.ipynb"}}`); e.Kind != domain.ToolCallEdit || !e.Failed() {
		t.Fatalf("notebook = %+v", e)
	}
}

func TestClaudeCodeRecordsNothingForOtherInput(t *testing.T) {
	a := ClaudeCode{}
	for name, in := range map[string]domain.ToolEventInput{
		"unmapped tool":   hook("pre-tool-use", `{"tool_name":"TodoWrite","tool_use_id":"x"}`),
		"other event":     hook("stop", `{"tool_name":"Bash","tool_use_id":"x"}`),
		"bad json":        hook("pre-tool-use", `{`),
		"no tool name":    hook("pre-tool-use", `{"tool_use_id":"x"}`),
		"malformed mcp":   hook("pre-tool-use", `{"tool_name":"mcp__only"}`),
		"transcript feed": {Source: domain.ToolSourceTranscript, Event: "pre-tool-use", Payload: []byte(`{"tool_name":"Bash"}`)},
	} {
		if got := a.Extract(in); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestClaudeCodeNeverCarriesInputsOrOutputsOfNonCommands(t *testing.T) {
	payloads := []string{
		`{"tool_name":"mcp__a__b","tool_use_id":"1","tool_input":{"q":"TOPSECRET"},"tool_response":{"content":[{"type":"text","text":"TOPSECRET"}]}}`,
		`{"tool_name":"Write","tool_use_id":"2","tool_input":{"file_path":"/a","content":"TOPSECRET"},"tool_response":"TOPSECRET"}`,
		`{"tool_name":"Task","tool_use_id":"3","tool_input":{"prompt":"TOPSECRET"},"tool_response":"TOPSECRET"}`,
		`{"tool_name":"WebFetch","tool_use_id":"4","tool_input":{"url":"TOPSECRET"},"tool_response":"TOPSECRET"}`,
		`{"tool_name":"Skill","tool_use_id":"5","tool_input":{"skill":"s","args":"TOPSECRET"},"tool_response":"TOPSECRET"}`,
	}
	for _, p := range payloads {
		for _, e := range (ClaudeCode{}).Extract(hook("post-tool-use", p)) {
			blob := strings.Join([]string{e.Command, e.OutputExcerpt, e.Summary, e.ToolName, e.MCPServer, e.MCPTool, e.SkillName, strings.Join(e.FilePaths, "|")}, "|")
			if strings.Contains(blob, "TOPSECRET") {
				t.Errorf("%s leaked: %+v", e.ToolName, e)
			}
		}
	}
}

// An adapter written without a real sample of its harness's data is registered
// but never used, and its declaration says why.
func TestUnverifiedAdaptersAreRegisteredButRecordNothing(t *testing.T) {
	r := Default()
	unverified := []domain.AgentHarness{
		domain.HarnessCursor, domain.HarnessGemini, domain.HarnessCopilot, domain.HarnessOpenCode, domain.HarnessKilocode,
		domain.HarnessOMP, domain.HarnessPrimeAgent,
	}
	caps := map[domain.AgentHarness]Capabilities{}
	for _, c := range All() {
		caps[c.Harness] = c
	}
	for _, h := range unverified {
		if _, ok := r.adapters[h]; !ok {
			t.Errorf("%s has no registered adapter", h)
		}
		if _, ok := r.Lookup(h); ok {
			t.Errorf("%s is used although unverified", h)
		}
		found := false
		for _, s := range caps[h].Sources {
			if s.Status == SupportNotYet && strings.Contains(s.Reason, reasonAdapterReady) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s does not say its adapter is waiting for a real sample: %+v", h, caps[h].Sources)
		}
	}
}
