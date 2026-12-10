package cli

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

var updateToolCallGolden = flag.Bool("update-tool-call-golden", false, "rewrite testdata/tool_call_facts_golden.json")

// toolCallGoldenCases is the corpus of Claude Code tool-use hook payloads whose
// recorded facts must never change. The golden file was generated from the
// hook parser as it was before the tool-event adapter seam (#51 step 0), so a
// match proves the adapter records exactly what the old path recorded.
var toolCallGoldenCases = []struct{ name, event, payload string }{
	{"bash pre", "pre-tool-use", `{"tool_name":"Bash","tool_use_id":"tu1","tool_input":{"command":"go test ./...","description":"Run the tests"}}`},
	{"bash post object", "post-tool-use", `{"tool_name":"Bash","tool_use_id":"tu1","tool_input":{"command":"go test ./..."},"tool_response":{"stdout":"ok","stderr":"warn","exit_code":0}}`},
	{"bash post exit 1", "post-tool-use", `{"tool_name":"Bash","tool_use_id":"tu2","tool_input":{"command":"false"},"tool_response":{"stdout":"","exit_code":1}}`},
	{"bash post camel exit", "post-tool-use", `{"tool_name":"Bash","tool_use_id":"tu2","tool_input":{"command":"x"},"tool_response":{"stdout":"a","exitCode":2}}`},
	{"bash post string", "post-tool-use", `{"tool_name":"Bash","tool_use_id":"tu2","tool_input":{"command":"ls"},"tool_response":"file.txt"}`},
	{"bash post no response", "post-tool-use", `{"tool_name":"Bash","tool_use_id":"tu2","tool_input":{"command":"ls"}}`},
	{"bash failure", "post-tool-use-failure", `{"tool_name":"Bash","tool_use_id":"tu3","tool_input":{"command":"x"},"error":"Command failed"}`},
	{"bash argv", "pre-tool-use", `{"tool_name":"Bash","tool_use_id":"tu5","tool_input":{"command":["git","status"]}}`},
	{"bash huge", "post-tool-use", `{"tool_name":"Bash","tool_use_id":"tu6","tool_input":{"command":"` + strings.Repeat("c", 6000) + `"},"tool_response":{"stdout":"` + strings.Repeat("o", 40000) + `"}}`},
	{"bash BOM", "pre-tool-use", "\xef\xbb\xbf" + `{"tool_name":"Bash","tool_use_id":"tu7","tool_input":{"command":"pwd"}}`},
	{"bash subagent", "pre-tool-use", `{"tool_name":"Bash","tool_use_id":"tu8","agent_id":"sub-1","tool_input":{"command":"pwd"}}`},
	{"skill pre", "pre-tool-use", `{"tool_name":"Skill","tool_use_id":"s1","tool_input":{"skill":"brainstorming","args":"private"}}`},
	{"skill unnamed", "pre-tool-use", `{"tool_name":"Skill","tool_use_id":"s2","tool_input":{}}`},
	{"skill post", "post-tool-use", `{"tool_name":"Skill","tool_use_id":"s3","tool_input":{"skill":"x"},"tool_response":"private"}`},
	{"mcp post no size", "post-tool-use", `{"tool_name":"mcp__github__create_issue","tool_use_id":"m1","tool_input":{"title":"private"},"tool_response":{"content":"private"}}`},
	{"mcp blocks", "post-tool-use", `{"tool_name":"mcp__figma__get_design","tool_use_id":"m1","tool_input":{"id":"private-in"},"tool_response":[{"type":"text","text":"private-out-1"},{"type":"image","source":{"data":"AAAA"}},{"type":"text","text":"xy"}]}`},
	{"mcp wrapped subagent", "post-tool-use", `{"tool_name":"mcp__db__q","tool_use_id":"m2","agent_id":"sub-1","tool_response":{"content":[{"type":"text","text":"12345"}]}}`},
	{"mcp plain string", "post-tool-use", `{"tool_name":"mcp__db__q","tool_use_id":"m3","tool_response":"abcdef"}`},
	{"mcp pre", "pre-tool-use", `{"tool_name":"mcp__db__q","tool_use_id":"m4","tool_input":{}}`},
	{"mcp failure", "post-tool-use-failure", `{"tool_name":"mcp__db__q","tool_use_id":"m5","error":"boom"}`},
	{"mcp no response", "post-tool-use", `{"tool_name":"mcp__db__q","tool_use_id":"m6"}`},
	{"mcp malformed name", "post-tool-use", `{"tool_name":"mcp__only","tool_use_id":"m7"}`},
	{"mcp tool with underscores", "post-tool-use", `{"tool_name":"mcp__my_server__do__thing","tool_use_id":"m8","tool_response":"ab"}`},
	{"edit pre relative", "pre-tool-use", `{"tool_name":"Edit","tool_use_id":"e1","cwd":"/ws/repo","tool_input":{"file_path":"/ws/repo/src/a.go","old_string":"TOPSECRET","new_string":"x"}}`},
	{"read post outside cwd", "post-tool-use", `{"tool_name":"Read","tool_use_id":"r1","cwd":"/ws/repo","tool_input":{"file_path":"/elsewhere/x.txt"},"tool_response":{"file":{"content":"TOPSECRET"}}}`},
	{"write failure", "post-tool-use-failure", `{"tool_name":"Write","tool_use_id":"w1","tool_input":{"file_path":"/ws/repo/b.go","content":"TOPSECRET"},"error":"denied"}`},
	{"multiedit", "pre-tool-use", `{"tool_name":"MultiEdit","tool_use_id":"m1","tool_input":{"file_path":"/ws/c.go","edits":[{"old_string":"TOPSECRET"}]}}`},
	{"notebook edit", "pre-tool-use", `{"tool_name":"NotebookEdit","tool_use_id":"n1","tool_input":{"notebook_path":"/ws/n.ipynb","new_source":"TOPSECRET"}}`},
	{"edit without path", "pre-tool-use", `{"tool_name":"Edit","tool_use_id":"e2","tool_input":{}}`},
	{"read blank path", "pre-tool-use", `{"tool_name":"Read","tool_use_id":"r2","tool_input":{"file_path":"  "}}`},
	{"empty tool name", "pre-tool-use", `{"tool_use_id":"x1"}`},
	{"bad json", "pre-tool-use", `{`},
	{"other event", "stop", `{"tool_name":"Bash","tool_use_id":"x2","tool_input":{"command":"ls"}}`},
	{"notification event", "notification", `{"tool_name":"Bash","tool_use_id":"x3"}`},
	// Tools that were never recorded and still are not when they carry no
	// recordable kind for old consumers (see legacyToolCallView).
	{"todowrite", "pre-tool-use", `{"tool_name":"TodoWrite","tool_use_id":"o1","tool_input":{"todos":[]}}`},
	{"grep", "pre-tool-use", `{"tool_name":"Grep","tool_use_id":"g1","tool_input":{"pattern":"x"}}`},
	{"glob", "pre-tool-use", `{"tool_name":"Glob","tool_use_id":"g2","tool_input":{"pattern":"*.go"}}`},
	{"webfetch", "pre-tool-use", `{"tool_name":"WebFetch","tool_use_id":"w2","tool_input":{"url":"https://x"}}`},
	{"websearch", "pre-tool-use", `{"tool_name":"WebSearch","tool_use_id":"w3","tool_input":{"query":"q"}}`},
	{"task", "pre-tool-use", `{"tool_name":"Task","tool_use_id":"t1","tool_input":{"prompt":"private"}}`},
	{"agent", "pre-tool-use", `{"tool_name":"Agent","tool_use_id":"t2","tool_input":{"prompt":"private"}}`},
}

// legacyToolCallView is what a consumer that predates the tool-event contract
// sees of a recorded call: the original four kinds (file reads and edits
// are the old "tool" kind) and the original fields. A call of a kind added
// later is not part of that view, so nothing new leaks into it.
type legacyToolCallView struct {
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	MCPServer     string `json:"mcpServer,omitempty"`
	Summary       string `json:"summary,omitempty"`
	Command       string `json:"command,omitempty"`
	FilePath      string `json:"filePath,omitempty"`
	OutputExcerpt string `json:"outputExcerpt,omitempty"`
	ExitCode      *int   `json:"exitCode,omitempty"`
	Failed        bool   `json:"failed,omitempty"`
	ResponseBytes *int64 `json:"responseBytes,omitempty"`
	Subagent      bool   `json:"subagent,omitempty"`
}

func legacyToolCallViewOf(f *toolCallHookFacts) *legacyToolCallView {
	if f == nil {
		return nil
	}
	kind := f.Kind
	switch kind {
	case domain.ToolCallRead, domain.ToolCallEdit:
		kind = domain.ToolCallTool
	case domain.ToolCallCommand, domain.ToolCallSkill, domain.ToolCallMCP, domain.ToolCallTool:
	default:
		return nil
	}
	v := &legacyToolCallView{
		Kind: kind, Name: f.Name, MCPServer: f.MCPServer, Summary: f.Summary, Command: f.Command, FilePath: f.FilePath,
		OutputExcerpt: f.OutputExcerpt, ExitCode: f.ExitCode, Failed: f.Failed, ResponseBytes: f.ResponseBytes,
	}
	// The daemon records the subagent flag of MCP calls only.
	if kind == domain.ToolCallMCP {
		v.Subagent = f.Subagent
	}
	return v
}

func claudeToolCallFacts(event, payload string) *toolCallHookFacts {
	facts := hookToolCallFacts(domain.HarnessClaudeCode, event, []byte(payload))
	if len(facts) == 0 {
		return nil
	}
	return &facts[0]
}

func TestHookToolCallFactsMatchTheGoldenOfThePreAdapterParser(t *testing.T) {
	got := map[string]*legacyToolCallView{}
	for _, tc := range toolCallGoldenCases {
		got[tc.name] = legacyToolCallViewOf(claudeToolCallFacts(tc.event, tc.payload))
	}
	path := filepath.Join("testdata", "tool_call_facts_golden.json")
	if *updateToolCallGolden {
		raw, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]*legacyToolCallView
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(got))
	for name := range got {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		g, _ := json.Marshal(got[name])
		w, _ := json.Marshal(want[name])
		if string(g) != string(w) {
			t.Errorf("%s:\n got  %s\n want %s", name, g, w)
		}
	}
	if len(want) != len(got) {
		t.Fatalf("golden has %d cases, corpus has %d", len(want), len(got))
	}
}
