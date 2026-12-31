package store_test

import (
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// A launched task's background rename applies only while the row still
// carries the temporary branch it renamed, so it never overwrites another move.
// A session stopped meanwhile still records the branch Git holds.
func TestSetSessionTaskBranchRequiresTemporaryBranch(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "mer")
	for _, name := range []string{"temporary", "launched", "changed_branch", "terminated"} {
		t.Run(name, func(t *testing.T) {
			rec := sampleRecord("mer")
			rec.Metadata.Branch = "ao/mer-1/root"
			rec.Metadata.WorkspacePath = "/worktrees/mer-1"
			rec.DisplayName = "My chosen title"
			want := false
			switch name {
			case "temporary":
				want = true
			case "launched":
				rec.Metadata.ProviderConversationID, want = "live-provider", true
			case "changed_branch":
				rec.Metadata.Branch = "ao/mer-1/feature"
			case "terminated":
				rec.IsTerminated, want = true, true
			}
			created, err := s.CreateSession(t.Context(), rec)
			if err != nil {
				t.Fatal(err)
			}
			updated, err := s.SetSessionTaskBranch(t.Context(), created.ID, "ao/mer-1/root", "ao/login/root", nil, created.UpdatedAt)
			if err != nil || updated != want {
				t.Fatalf("updated=%v, err=%v, want %v", updated, err, want)
			}
			actual, _, err := s.GetSession(t.Context(), created.ID)
			if err != nil || actual.DisplayName != rec.DisplayName || actual.Metadata.WorkspacePath != rec.Metadata.WorkspacePath {
				t.Fatalf("unrelated session fields changed: %+v, %v", actual, err)
			}
			wantBranch := rec.Metadata.Branch
			if want {
				wantBranch = "ao/login/root"
			}
			if actual.Metadata.Branch != wantBranch {
				t.Fatalf("branch = %q, want %q", actual.Metadata.Branch, wantBranch)
			}
		})
	}
}

// The session row and its repository rows move together, or not at all, and
// each repository row takes the branch its own checkout holds.
func TestSetSessionTaskBranchMovesWorktreeRows(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "mer")
	rec := sampleRecord("mer")
	rec.Metadata.Branch = "ao/mer-1"
	created, err := s.CreateSession(t.Context(), rec)
	if err != nil {
		t.Fatal(err)
	}
	for _, repo := range []string{domain.RootWorkspaceRepoName, "child"} {
		if err := s.UpsertSessionWorktree(t.Context(), domain.SessionWorktreeRecord{SessionID: created.ID, RepoName: repo, Branch: "ao/mer-1", WorktreePath: "/w/" + repo, State: "active"}); err != nil {
			t.Fatal(err)
		}
	}
	held := map[string]string{domain.RootWorkspaceRepoName: "ao/login/root", "child": "ao/mer-1"}
	if ok, err := s.SetSessionTaskBranch(t.Context(), created.ID, "ao/other", "ao/login/root", held, created.UpdatedAt); err != nil || ok {
		t.Fatalf("mismatched rename = %v, %v", ok, err)
	}
	rows, _ := s.ListSessionWorktrees(t.Context(), created.ID)
	for _, row := range rows {
		if row.Branch != "ao/mer-1" {
			t.Fatalf("rejected rename moved a row: %+v", row)
		}
	}
	if ok, err := s.SetSessionTaskBranch(t.Context(), created.ID, "ao/mer-1", "ao/login/root", held, created.UpdatedAt); err != nil || !ok {
		t.Fatalf("rename = %v, %v", ok, err)
	}
	rows, _ = s.ListSessionWorktrees(t.Context(), created.ID)
	for _, row := range rows {
		if row.Branch != held[row.RepoName] {
			t.Fatalf("row %s = %q, want %q", row.RepoName, row.Branch, held[row.RepoName])
		}
	}
	// A root an undo put back on the temporary branch has nothing to guard.
	other, err := s.CreateSession(t.Context(), rec)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.SetSessionTaskBranch(t.Context(), other.ID, "ao/mer-1", "ao/mer-1", nil, other.UpdatedAt); err != nil || !ok {
		t.Fatalf("same-branch record = %v, %v", ok, err)
	}
	if got, _, _ := s.GetSession(t.Context(), other.ID); got.TemporaryBranch != "" {
		t.Fatalf("temporary branch = %q", got.TemporaryBranch)
	}
}

// A full-row write from a read taken before the rename puts back neither the
// temporary branch nor the old title, and the rename alone publishes a change.
func TestTaskRenameSurvivesStaleRowWrites(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()
	seedProject(t, s, "mer")
	rec := sampleRecord("mer")
	rec.Metadata.Branch, rec.DisplayName = "ao/mer-1/root", "Provisional"
	created, err := s.CreateSession(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionBranchNaming(ctx, created.ID, true); err != nil {
		t.Fatal(err)
	}
	stale, _, err := s.GetSession(ctx, created.ID)
	if err != nil || !stale.BranchNaming {
		t.Fatalf("naming flag = %v, %v", stale.BranchNaming, err)
	}
	seq, _ := s.LatestSeq(ctx)
	if ok, err := s.SetSessionTaskBranch(ctx, created.ID, "ao/mer-1/root", "ao/login/root", nil, created.UpdatedAt); err != nil || !ok {
		t.Fatalf("rename = %v, %v", ok, err)
	}
	if events, err := s.EventsAfter(ctx, seq, 10); err != nil || len(events) != 1 {
		t.Fatalf("rename events = %+v, %v", events, err)
	}
	if ok, err := s.RenameSessionIfDisplayName(ctx, created.ID, "Provisional", "Fix login", created.UpdatedAt); err != nil || !ok {
		t.Fatalf("title = %v, %v", ok, err)
	}
	stale.Metadata.Model = "lifecycle write"
	if err := s.UpdateSession(ctx, stale); err != nil {
		t.Fatal(err)
	}
	got, _, _ := s.GetSession(ctx, created.ID)
	if got.Metadata.Branch != "ao/login/root" || got.DisplayName != "Fix login" || got.BranchNaming || got.Metadata.Model != "lifecycle write" {
		t.Fatalf("after a stale write = %+v", got)
	}
	got.Metadata.Branch = ""
	if err := s.UpdateSession(ctx, got); err != nil {
		t.Fatal(err)
	}
	if cleared, _, _ := s.GetSession(ctx, created.ID); cleared.Metadata.Branch != "" {
		t.Fatalf("a deliberate branch change was dropped: %q", cleared.Metadata.Branch)
	}
	if err := s.SetSessionBranchNaming(ctx, created.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearSessionBranchNaming(ctx); err != nil {
		t.Fatal(err)
	}
	if restarted, _, _ := s.GetSession(ctx, created.ID); restarted.BranchNaming {
		t.Fatal("a restart left branch naming on")
	}
}

// A second rename (a task type change) keeps the first temporary branch, so
// PR attribution under it survives.
func TestSetSessionTaskBranchKeepsFirstTemporaryBranch(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "mer")
	rec := sampleRecord("mer")
	rec.Metadata.Branch = "ao/mer-1/root"
	created, err := s.CreateSession(t.Context(), rec)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range [][2]string{{"ao/mer-1/root", "feat/login"}, {"feat/login", "fix/login"}} {
		if ok, err := s.SetSessionTaskBranch(t.Context(), created.ID, step[0], step[1], nil, created.UpdatedAt); err != nil || !ok {
			t.Fatalf("rename to %s = %v, %v", step[1], ok, err)
		}
	}
	got, _, _ := s.GetSession(t.Context(), created.ID)
	if got.Metadata.Branch != "fix/login" || got.TemporaryBranch != "ao/mer-1/root" {
		t.Fatalf("branch=%q temporary=%q", got.Metadata.Branch, got.TemporaryBranch)
	}
}

// A write from a record read between two renames must not put the first
// generated name back on the row.
func TestUpdateSessionKeepsBranchAfterSecondRename(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "mer")
	rec := sampleRecord("mer")
	rec.Metadata.Branch = "ao/mer-1/root"
	created, err := s.CreateSession(t.Context(), rec)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.SetSessionTaskBranch(t.Context(), created.ID, "ao/mer-1/root", "feat/login", nil, created.UpdatedAt); err != nil || !ok {
		t.Fatalf("first rename = %v, %v", ok, err)
	}
	between, _, _ := s.GetSession(t.Context(), created.ID)
	if ok, err := s.SetSessionTaskBranch(t.Context(), created.ID, "feat/login", "fix/login", nil, created.UpdatedAt); err != nil || !ok {
		t.Fatalf("second rename = %v, %v", ok, err)
	}
	between.Metadata.Model = "stale write"
	if err := s.UpdateSession(t.Context(), between); err != nil {
		t.Fatal(err)
	}
	got, _, _ := s.GetSession(t.Context(), created.ID)
	if got.Metadata.Branch != "fix/login" || got.Metadata.Model != "stale write" {
		t.Fatalf("after a stale write branch=%q model=%q", got.Metadata.Branch, got.Metadata.Model)
	}
}

// Changing only the task type publishes a session change.
func TestTaskTypeOnlyChangePublishesSessionEvent(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "mer")
	created, err := s.CreateSession(t.Context(), sampleRecord("mer"))
	if err != nil {
		t.Fatal(err)
	}
	seq, _ := s.LatestSeq(t.Context())
	if err := s.SetSessionTaskType(t.Context(), created.ID, domain.TaskTypeFix, created.UpdatedAt.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	events, err := s.EventsAfter(t.Context(), seq, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("events = %+v, %v", events, err)
	}
}

// The record of the branch a spawn created follows the rename, and remembers
// the temporary name.
func TestSetSessionTaskBranchMovesTheCreatedBranchRecord(t *testing.T) {
	s := newTestStore(t)
	seedProject(t, s, "mer")
	rec := sampleRecord("mer")
	rec.Metadata.Branch = "orchestrator/mer-1/root"
	created, err := s.CreateSession(t.Context(), rec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionCreatedBranch(t.Context(), created.ID, rec.Metadata.Branch); err != nil {
		t.Fatal(err)
	}
	for _, move := range [][2]string{{rec.Metadata.Branch, "feat/one"}, {"feat/one", "feat/two"}} {
		if updated, err := s.SetSessionTaskBranch(t.Context(), created.ID, move[0], move[1], nil, created.UpdatedAt); err != nil || !updated {
			t.Fatalf("rename %v: %v %v", move, updated, err)
		}
	}
	branch, err := s.GetSessionCreatedBranch(t.Context(), created.ID)
	if err != nil || branch != "feat/two" {
		t.Fatalf("created = %q (%v)", branch, err)
	}
	from, err := s.GetSessionRenamedBranch(t.Context(), created.ID)
	if err != nil || from != rec.Metadata.Branch {
		t.Fatalf("renamed from = %q (%v), want the temporary name", from, err)
	}
}
