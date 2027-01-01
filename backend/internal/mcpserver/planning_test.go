package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type recordingPlanningDaemon struct {
	calls    []string
	patchErr error
}

func (d *recordingPlanningDaemon) record(call string, body, out any) error {
	encoded, _ := json.Marshal(body)
	d.calls = append(d.calls, call+" "+string(encoded))
	if m, ok := out.(*map[string]any); ok {
		*m = map[string]any{"idea": map[string]any{"version": 3}}
	}
	return nil
}

func (d *recordingPlanningDaemon) GetJSON(_ context.Context, path string, out any) error {
	return d.record("GET "+path, nil, out)
}
func (d *recordingPlanningDaemon) PostJSON(_ context.Context, path string, body, out any) error {
	return d.record("POST "+path, body, out)
}
func (d *recordingPlanningDaemon) PostAndWaitJSON(_ context.Context, path string, body, out any) error {
	return d.record("WAIT "+path, body, out)
}
func (d *recordingPlanningDaemon) PatchJSON(_ context.Context, path string, body, out any) error {
	if d.patchErr != nil {
		return d.patchErr
	}
	return d.record("PATCH "+path, body, out)
}

func planningRequest(t *testing.T, daemon Daemon, method, params string) *mcpResponse {
	t.Helper()
	s := &server{daemon: daemon}
	return s.handleMCP(context.Background(), &mcpState{}, []byte(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`))
}

func toolNames(t *testing.T, resp *mcpResponse) []string {
	t.Helper()
	var names []string
	for _, tool := range resp.Result.(map[string]any)["tools"].([]map[string]any) {
		names = append(names, tool["name"].(string))
	}
	return names
}

func TestPlanningChatGetsOnlyThePlanningTools(t *testing.T) {
	t.Setenv(ports.EnvPlanningChat, "1")
	t.Setenv("DELEGIENT_COMPUTER_USE", "1")
	daemon := &recordingPlanningDaemon{}

	if got := toolNames(t, planningRequest(t, daemon, "tools/list", `{}`)); !slices.Equal(got, ports.PlanningToolNames) {
		t.Fatalf("tools = %v, want %v", got, ports.PlanningToolNames)
	}
	if resp := planningRequest(t, daemon, "tools/call", `{"name":"html_render","arguments":{"html":"x","title":"t"}}`); resp.Error == nil {
		t.Fatalf("html_render answered: %+v", resp.Result)
	}
	if len(daemon.calls) != 0 {
		t.Fatalf("calls = %v", daemon.calls)
	}
}

func TestOtherChatsGetNoPlanningTools(t *testing.T) {
	t.Setenv(ports.EnvPlanningChat, "")
	daemon := &recordingPlanningDaemon{}

	for _, name := range toolNames(t, planningRequest(t, daemon, "tools/list", `{}`)) {
		if strings.HasPrefix(name, "planning_") {
			t.Errorf("an ordinary chat was offered %s", name)
		}
	}
	for _, name := range ports.PlanningToolNames {
		if resp := planningRequest(t, daemon, "tools/call", `{"name":"`+name+`","arguments":{}}`); resp.Error == nil {
			t.Errorf("%s answered in an ordinary chat", name)
		}
	}
}

func TestPlanningToolsUseThePlanningRoutes(t *testing.T) {
	t.Setenv(ports.EnvPlanningChat, "1")
	t.Setenv("DELEGIENT_PROJECT_ID", "p")
	daemon := &recordingPlanningDaemon{}
	for _, call := range []string{
		`{"name":"planning_list_ideas","arguments":{}}`,
		`{"name":"planning_list_ideas","arguments":{"ideaId":"i"}}`,
		`{"name":"planning_save_idea","arguments":{"title":"T","body":"B","chatName":"Tema"}}`,
		`{"name":"planning_save_idea","arguments":{"ideaId":"i","version":2,"complete":true}}`,
		`{"name":"planning_ask","arguments":{"ideaId":"i","question":"Q","options":["a"]}}`,
		`{"name":"planning_read_issue","arguments":{"number":7}}`,
	} {
		planningRequest(t, daemon, "tools/call", call)
	}
	want := []string{
		`GET projects/p/planning/ideas null`,
		`GET planning/ideas/i null`,
		`POST projects/p/planning/ideas {"body":"B","chatName":"Tema","title":"T"}`,
		`PATCH planning/ideas/i {"complete":true,"version":2}`,
		`WAIT planning/ideas/i/questions?ask=true {"options":["a"],"text":"Q"}`,
		`GET projects/p/planning/issues/7 null`,
	}
	if !slices.Equal(daemon.calls, want) {
		t.Fatalf("calls =\n%s\nwant\n%s", strings.Join(daemon.calls, "\n"), strings.Join(want, "\n"))
	}
}

func TestAConflictHandsTheAgentThePersonsVersion(t *testing.T) {
	t.Setenv(ports.EnvPlanningChat, "1")
	t.Setenv("DELEGIENT_PROJECT_ID", "p")
	daemon := &recordingPlanningDaemon{patchErr: errors.New("The document changed since you read it (PLANNING_IDEA_CONFLICT)")}

	result := planningRequest(t, daemon, "tools/call", `{"name":"planning_save_idea","arguments":{"ideaId":"i","version":1,"body":"mine"}}`).Result.(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if result["isError"] != true || !strings.Contains(text, `"version":3`) {
		t.Fatalf("result = %v", text)
	}
}

type slowPlanningDaemon struct{ recordingPlanningDaemon }

func (d *slowPlanningDaemon) PostAndWaitJSON(context.Context, string, any, any) error {
	time.Sleep(60 * time.Millisecond)
	return nil
}

// A waiting question tells the agent it is still alive, so its idle limit does
// not end it. No other call does.
func TestAWaitingQuestionReportsProgress(t *testing.T) {
	t.Setenv(ports.EnvPlanningChat, "1")
	t.Setenv("DELEGIENT_SESSION_ID", "p-1")
	t.Setenv("DELEGIENT_PROJECT_ID", "proj")
	defer func(every time.Duration) { progressEvery = every }(progressEvery)
	progressEvery = 5 * time.Millisecond
	serve := func(name string) string {
		var out bytes.Buffer
		in := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"` + name +
			`","arguments":{"ideaId":"i","question":"q"},"_meta":{"progressToken":"tok"}}}` + "\n"
		if err := Serve(context.Background(), strings.NewReader(in), &out, &slowPlanningDaemon{}, "test"); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	lines := strings.Split(strings.TrimSpace(serve("planning_ask")), "\n")
	if len(lines) < 2 || !strings.Contains(lines[0], `"notifications/progress"`) || !strings.Contains(lines[0], `"progressToken":"tok"`) {
		t.Fatalf("output = %v", lines)
	}
	if !strings.Contains(lines[len(lines)-1], `"id":7`) {
		t.Fatalf("the answer is not last: %v", lines)
	}
	if got := serve("planning_list_ideas"); strings.Contains(got, "notifications/progress") {
		t.Fatalf("output = %s", got)
	}
}
