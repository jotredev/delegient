package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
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
