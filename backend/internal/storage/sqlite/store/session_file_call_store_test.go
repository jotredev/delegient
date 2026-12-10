package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

func TestFileToolCallsAreKeptApartFromTheToolCallList(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "p1")
	sess, err := s.CreateSession(context.Background(), sampleRecord("p1"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	start := wfNow
	end := wfNow.Add(2 * time.Second)
	if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID, ToolUseID: "e1", Kind: domain.ToolCallTool, Name: "Edit", FilePath: "src/a.go", StartedAt: start}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID, ToolUseID: "e1", Kind: domain.ToolCallTool, Name: "Edit", StartedAt: end, EndedAt: &end}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID, ToolUseID: "r1", Kind: domain.ToolCallTool, Name: "Read", FilePath: "src/b.go", StartedAt: end, EndedAt: &end}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertToolCall(ctx, domain.ToolCall{SessionID: sess.ID, ToolUseID: "c1", Kind: domain.ToolCallCommand, Name: "Bash", Command: "ls", StartedAt: start}); err != nil {
		t.Fatal(err)
	}

	// The tool-call list the API serves is unchanged: no file rows in it.
	all, err := s.ListToolCalls(ctx, sess.ID, "", time.Time{}, 10)
	if err != nil || len(all) != 1 || all[0].Kind != domain.ToolCallCommand {
		t.Fatalf("tool calls = %+v err=%v", all, err)
	}

	files, err := s.ListFileToolCalls(ctx, sess.ID, time.Time{}, 10)
	if err != nil || len(files) != 2 {
		t.Fatalf("file calls = %+v err=%v", files, err)
	}
	if files[0].Name != "Read" || files[0].FilePath != "src/b.go" || files[1].Name != "Edit" || files[1].FilePath != "src/a.go" {
		t.Fatalf("newest first with paths kept across the pre/post merge: %+v", files)
	}
	if files[1].EndedAt == nil || !files[1].EndedAt.Equal(end) {
		t.Fatalf("edit end = %v", files[1].EndedAt)
	}
}

// The contract adds kinds to the table; none of them may reach a list that
// predates it, and file reads and edits of either generation are one list.
func TestToolEventKindsStayOutOfTheExistingLists(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "p1")
	sess, err := s.CreateSession(context.Background(), sampleRecord("p1"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	at := wfNow
	for i, call := range []domain.ToolCall{
		{ToolUseID: "c", Kind: domain.ToolCallCommand, Name: "Bash", Command: "ls"},
		{ToolUseID: "k", Kind: domain.ToolCallSkill, Name: "x"},
		{ToolUseID: "m", Kind: domain.ToolCallMCP, Name: "get", MCPServer: "figma"},
		{ToolUseID: "old", Kind: domain.ToolCallTool, Name: "Edit", FilePath: "a.go"},
		{ToolUseID: "rd", Kind: domain.ToolCallRead, Name: "Read", FilePath: "b.go"},
		{ToolUseID: "ed", Kind: domain.ToolCallEdit, Name: "Write", FilePath: "c.go"},
		{ToolUseID: "s", Kind: domain.ToolCallSearch, Name: "Grep"},
		{ToolUseID: "w", Kind: domain.ToolCallWeb, Name: "WebFetch"},
		{ToolUseID: "sa", Kind: domain.ToolCallSubagent, Name: "Task"},
		{ToolUseID: "o", Kind: domain.ToolCallOther, Name: "Misc"},
	} {
		call.SessionID, call.StartedAt = sess.ID, at.Add(time.Duration(i)*time.Second)
		call.Harness, call.Source, call.ToolName, call.Status, call.TimeOrigin = domain.HarnessClaudeCode, "hook", call.Name, "ok", "received"
		if err := s.UpsertToolCall(ctx, call); err != nil {
			t.Fatal(err)
		}
	}
	all, err := s.ListToolCalls(ctx, sess.ID, "", time.Time{}, 50)
	if err != nil || len(all) != 3 {
		t.Fatalf("default list = %+v err=%v: only commands, skills and MCP calls", all, err)
	}
	for _, kind := range []string{"command", "skill", "mcp"} {
		got, err := s.ListToolCalls(ctx, sess.ID, kind, time.Time{}, 50)
		if err != nil || len(got) != 1 || got[0].Kind != kind {
			t.Fatalf("kind %s = %+v err=%v", kind, got, err)
		}
	}
	files, err := s.ListFileToolCalls(ctx, sess.ID, time.Time{}, 50)
	if err != nil || len(files) != 3 {
		t.Fatalf("file calls = %+v err=%v: the legacy tool kind, read and edit", files, err)
	}
	usage, err := s.ListMCPUsageCalls(ctx, sess.ID)
	if err != nil || len(usage) != 1 || usage[0].Kind != domain.ToolCallMCP {
		t.Fatalf("mcp usage calls = %+v err=%v: only MCP calls", usage, err)
	}
}

func TestToolEventStatusAndOriginMergeAcrossPreAndPost(t *testing.T) {
	dir := t.TempDir()
	s := sqlitetest.MustOpenAt(t, dir)
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "delegient.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	seedProject(t, s, "p1")
	sess, err := s.CreateSession(context.Background(), sampleRecord("p1"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	end := wfNow.Add(time.Second)
	base := domain.ToolCall{SessionID: sess.ID, ToolUseID: "c1", Kind: domain.ToolCallCommand, Name: "Bash", Harness: domain.HarnessClaudeCode, Source: "hook", TimeOrigin: "received"}
	pre, post, latePre := base, base, base
	pre.StartedAt, pre.Status = wfNow, "running"
	post.StartedAt, post.EndedAt, post.Status = end, &end, "failed"
	latePre.StartedAt, latePre.Status = wfNow, "running"
	for _, c := range []domain.ToolCall{pre, post, latePre} {
		if err := s.UpsertToolCall(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	var status, origin, harness string
	if err := raw.QueryRowContext(ctx, `SELECT status, time_origin, harness FROM session_tool_calls WHERE session_id = ? AND tool_use_id = 'c1'`, string(sess.ID)).Scan(&status, &origin, &harness); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || origin != "received" || harness != "claude-code" {
		t.Fatalf("status=%s origin=%s harness=%s: a late start must not undo the end", status, origin, harness)
	}
}
