package store_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestUpsertToolCallMergesPostIntoPre(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "p1")
	sess, err := s.CreateSession(context.Background(), sampleRecord("p1"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	start := wfNow
	end := wfNow.Add(3 * time.Second)
	if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID, ToolUseID: "tu1", Kind: "command", Name: "Bash", Command: "go test ./...", Summary: "Run tests", StartedAt: start}); err != nil {
		t.Fatal(err)
	}
	code := 1
	if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID, ToolUseID: "tu1", Kind: "command", Name: "Bash", OutputExcerpt: "FAIL", ExitCode: &code, Failed: true, StartedAt: end, EndedAt: &end}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListToolCalls(ctx, sess.ID, "", time.Time{}, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("calls = %+v %v", got, err)
	}
	c := got[0]
	if c.Command != "go test ./..." || c.Summary != "Run tests" || c.OutputExcerpt != "FAIL" || c.ExitCode == nil || *c.ExitCode != 1 || !c.Failed {
		t.Fatalf("merged call = %+v", c)
	}
	if !c.StartedAt.Equal(start) || c.EndedAt == nil || !c.EndedAt.Equal(end) {
		t.Fatalf("times = %v .. %v", c.StartedAt, c.EndedAt)
	}
	// A post that arrives first still creates the row, and a late pre fixes the start.
	if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID, ToolUseID: "tu2", Kind: "mcp", Name: "create_issue", MCPServer: "github", StartedAt: end, EndedAt: &end}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID, ToolUseID: "tu2", Kind: "mcp", Name: "create_issue", MCPServer: "github", StartedAt: start}); err != nil {
		t.Fatal(err)
	}
	all, _ := s.ListToolCalls(ctx, sess.ID, "mcp", time.Time{}, 10)
	if len(all) != 1 || !all[0].StartedAt.Equal(start) || all[0].EndedAt == nil || all[0].MCPServer != "github" {
		t.Fatalf("out-of-order merge = %+v", all)
	}
	if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID}); err == nil {
		t.Fatal("a call without a tool use id must be rejected")
	}
}

func TestUpsertToolCallCapsCommandAndOutput(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "p1")
	sess, _ := s.CreateSession(context.Background(), sampleRecord("p1"))
	ctx := context.Background()
	err := s.UpsertToolCall(ctx, domain.ToolCall{
		SessionID: sess.ID, ToolUseID: "tu", Kind: "command", Name: "Bash", StartedAt: wfNow,
		Command: strings.Repeat("c", 10_000), OutputExcerpt: "HEAD" + strings.Repeat("o", 50_000) + "TAIL",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.ListToolCalls(ctx, sess.ID, "", time.Time{}, 1)
	c := got[0]
	if len(c.Command) != domain.MaxToolCallCommandBytes || len(c.OutputExcerpt) > domain.MaxToolCallOutputBytes ||
		!strings.HasPrefix(c.OutputExcerpt, "HEAD") || !strings.HasSuffix(c.OutputExcerpt, "TAIL") {
		t.Fatalf("caps not applied: command=%d output=%d", len(c.Command), len(c.OutputExcerpt))
	}
}

func TestListToolCallsPagination(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "p1")
	sess, _ := s.CreateSession(context.Background(), sampleRecord("p1"))
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		kind := "command"
		if i%2 == 1 {
			kind = "skill"
		}
		if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID, ToolUseID: string(rune('a' + i)), Kind: kind, Name: "n", StartedAt: wfNow.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	page1, _ := s.ListToolCalls(ctx, sess.ID, "", time.Time{}, 2)
	if len(page1) != 2 || page1[0].ToolUseID != "e" || page1[1].ToolUseID != "d" {
		t.Fatalf("page1 = %+v", page1)
	}
	page2, _ := s.ListToolCalls(ctx, sess.ID, "", page1[1].StartedAt, 2)
	if len(page2) != 2 || page2[0].ToolUseID != "c" || page2[1].ToolUseID != "b" {
		t.Fatalf("page2 = %+v", page2)
	}
	skills, _ := s.ListToolCalls(ctx, sess.ID, "skill", time.Time{}, 10)
	if len(skills) != 2 {
		t.Fatalf("skills = %+v", skills)
	}
}

func TestListToolCallsChatSessionUsesConversationActivities(t *testing.T) {
	s, session, conversation := conversationFixture(t)
	ctx := context.Background()
	at := histClock
	if err := s.UpsertActivity(ctx, conversation, "", domain.ConversationActivity{
		ID: "act-cmd", Kind: domain.ActivityKindCommand, Status: domain.ActivityStatusFailed, Summary: "go test",
		Detail: []byte(`{"command":"go test ./...","exitCode":2,"output":"boom"}`),
	}, at); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertActivity(ctx, conversation, "", domain.ConversationActivity{
		ID: "act-mcp", Kind: domain.ActivityKindMCPTool, Status: domain.ActivityStatusCompleted, Summary: "Called github/create_issue",
		Detail: []byte(`{"server":"github","toolName":"create_issue"}`),
	}, at.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertActivity(ctx, conversation, "", domain.ConversationActivity{
		ID: "act-plan", Kind: domain.ActivityKindPlan, Status: domain.ActivityStatusCompleted, Summary: "plan",
	}, at.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	all, err := s.ListChatToolCalls(ctx, session, "", time.Time{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].Kind != "mcp" || all[0].MCPServer != "github" || all[0].Name != "create_issue" {
		t.Fatalf("calls = %+v", all)
	}
	cmd := all[1]
	if cmd.Kind != "command" || cmd.Command != "go test ./..." || cmd.ExitCode == nil || *cmd.ExitCode != 2 || !cmd.Failed || cmd.OutputExcerpt != "boom" {
		t.Fatalf("command = %+v", cmd)
	}
	cmds, _ := s.ListChatToolCalls(ctx, session, "command", time.Time{}, 10)
	if len(cmds) != 1 || cmds[0].ID != "act-cmd" {
		t.Fatalf("kind filter = %+v", cmds)
	}
	if skills, _ := s.ListChatToolCalls(ctx, session, "skill", time.Time{}, 10); len(skills) != 0 {
		t.Fatalf("chat mode has no skills: %+v", skills)
	}
}

func TestServerRunsLifecycle(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "p1")
	sess, _ := s.CreateSession(context.Background(), sampleRecord("p1"))
	ctx := context.Background()
	first, err := s.StartServerRun(ctx, domain.ServerRun{SessionID: sess.ID, Port: 5173, URL: "http://127.0.0.1:5173", Command: "npm run dev", StartedAt: wfNow})
	if err != nil {
		t.Fatal(err)
	}
	second, _ := s.StartServerRun(ctx, domain.ServerRun{SessionID: sess.ID, Port: 3000, StartedAt: wfNow.Add(time.Minute)})
	if err := s.StopServerRun(ctx, first, wfNow.Add(time.Hour), "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := s.StopServerRun(ctx, first, wfNow.Add(2*time.Hour), "exited"); err != nil {
		t.Fatal(err)
	}
	runs, err := s.ListServerRuns(ctx, sess.ID, 10)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs = %+v %v", runs, err)
	}
	if runs[0].ID != second || runs[0].StoppedAt != nil || runs[1].ID != first || runs[1].ExitReason != "stopped" || runs[1].StoppedAt == nil {
		t.Fatalf("newest first and first stop wins: %+v", runs)
	}
	n, err := s.CloseOpenServerRuns(ctx, wfNow.Add(3*time.Hour), "daemon_restart")
	if err != nil || n != 1 {
		t.Fatalf("closed = %d %v", n, err)
	}
	runs, _ = s.ListServerRuns(ctx, sess.ID, 10)
	if runs[0].StoppedAt == nil || runs[0].ExitReason != "daemon_restart" {
		t.Fatalf("stale run = %+v", runs[0])
	}
}

// ACP puts every tool that is not a command or an edit in an mcp_tool activity.
// The chat adapter classifies them by the ACP tool kind, so reads, searches and
// fetches are no longer MCP calls with an empty name.
func TestListChatToolCallsClassifiesACPActivitiesByToolKind(t *testing.T) {
	s, session, conversation := conversationFixture(t)
	ctx := context.Background()
	at := histClock
	put := func(i int, id string, kind domain.ActivityKind, status domain.ActivityStatus, detail string) {
		t.Helper()
		if err := s.UpsertActivity(ctx, conversation, "", domain.ConversationActivity{
			ID: id, Kind: kind, Status: status, Summary: "title of " + id, Detail: []byte(detail),
		}, at.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	put(0, "act-read", domain.ActivityKindMCPTool, domain.ActivityStatusCompleted,
		`{"protocol":"acp","toolKind":"read","locations":[{"path":"/secret/path.go"}],"input":{"file_path":"/secret/path.go"},"output":"SECRET CONTENT"}`)
	put(1, "act-search", domain.ActivityKindMCPTool, domain.ActivityStatusCompleted, `{"protocol":"acp","toolKind":"search","input":{"pattern":"x"}}`)
	put(2, "act-fetch", domain.ActivityKindMCPTool, domain.ActivityStatusCompleted, `{"protocol":"acp","toolKind":"fetch","input":{"url":"https://example.test"}}`)
	put(3, "act-mcp", domain.ActivityKindMCPTool, domain.ActivityStatusCompleted,
		`{"protocol":"acp","toolKind":"other","providerToolName":"mcp__github__get_issue","outputBytes":321,"output":"{}"}`)
	put(4, "act-edit", domain.ActivityKindFileChange, domain.ActivityStatusCompleted,
		`{"protocol":"acp","toolKind":"edit","locations":[{"path":"/work/tree/a.go"}],"files":[{"path":"/work/tree/a.go","patch":"SECRET PATCH"}]}`)
	put(5, "act-cmd", domain.ActivityKindCommand, domain.ActivityStatusCompleted, `{"protocol":"acp","toolKind":"execute","command":"ls","exitCode":0}`)
	put(6, "act-think", domain.ActivityKindReasoning, domain.ActivityStatusCompleted, `{"toolKind":"think"}`)

	calls, err := s.ListChatToolCalls(ctx, session, "", time.Time{}, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0].ID != "act-cmd" || calls[1].ID != "act-mcp" {
		t.Fatalf("calls = %+v", calls)
	}
	mcp := calls[1]
	if mcp.Kind != "mcp" || mcp.MCPServer != "github" || mcp.Name != "get_issue" || mcp.MCPTool != "get_issue" ||
		mcp.ResponseBytes == nil || *mcp.ResponseBytes != 321 || mcp.Source != "chat" || mcp.Status != "ok" || mcp.TimeOrigin != "received" {
		t.Fatalf("mcp = %+v", mcp)
	}
	if only, _ := s.ListChatToolCalls(ctx, session, "mcp", time.Time{}, 20); len(only) != 1 || only[0].ID != "act-mcp" {
		t.Fatalf("mcp filter = %+v", only)
	}

	files, err := s.ListChatFileToolCalls(ctx, session, time.Time{}, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].ID != "act-edit" || files[0].Kind != "edit" || files[1].ID != "act-read" || files[1].Kind != "read" || files[1].FilePath != "/secret/path.go" {
		t.Fatalf("files = %+v", files)
	}
	for _, c := range append(calls, files...) {
		if strings.Contains(fmt.Sprintf("%+v", c), "SECRET") {
			t.Fatalf("a call carries content: %+v", c)
		}
	}
}

// Reads outnumber MCP calls: a page of MCP calls is not starved by the reads
// that sit between them.
func TestListChatToolCallsWidensTheScanPastOtherKinds(t *testing.T) {
	s, session, conversation := conversationFixture(t)
	ctx := context.Background()
	at := histClock
	if err := s.UpsertActivity(ctx, conversation, "", domain.ConversationActivity{
		ID: "act-old-mcp", Kind: domain.ActivityKindMCPTool, Status: domain.ActivityStatusCompleted,
		Detail: []byte(`{"protocol":"acp","providerToolName":"mcp__linear__list","toolKind":"other"}`),
	}, at); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 300; i++ {
		if err := s.UpsertActivity(ctx, conversation, "", domain.ConversationActivity{
			ID: fmt.Sprintf("act-read-%03d", i), Kind: domain.ActivityKindMCPTool, Status: domain.ActivityStatusCompleted,
			Detail: []byte(`{"protocol":"acp","toolKind":"read","locations":[{"path":"/x"}]}`),
		}, at.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	calls, err := s.ListChatToolCalls(ctx, session, "mcp", time.Time{}, 1)
	if err != nil || len(calls) != 1 || calls[0].ID != "act-old-mcp" {
		t.Fatalf("calls = %+v err = %v", calls, err)
	}
}
