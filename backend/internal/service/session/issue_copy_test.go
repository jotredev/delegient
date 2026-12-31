package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type fakeIssueCopies struct {
	dirs    map[domain.SessionID]string
	held    bool
	changes chan struct{}
}

func (f *fakeIssueCopies) Dir(_ context.Context, rec domain.SessionRecord) (string, bool) {
	dir, ok := f.dirs[rec.ID]
	return dir, ok
}
func (f *fakeIssueCopies) DefaultRef(context.Context, domain.SessionRecord) string {
	return "refs/heads/main"
}
func (f *fakeIssueCopies) Held(domain.SessionID) bool { return f.held }
func (f *fakeIssueCopies) Changes(context.Context, domain.SessionID) <-chan struct{} {
	return f.changes
}

// orchestratorFiles is an orchestrator whose own folder is a repository on main
// and whose issue copy holds one more committed file.
func orchestratorFiles(t *testing.T) (*Service, *fakeIssueCopies, string, string) {
	t.Helper()
	own := newWorkspaceRepo(t)
	runGit(t, own, "branch", "-M", "main")
	copyDir := filepath.Join(t.TempDir(), "copy")
	runGit(t, own, "worktree", "add", "-b", "part", copyDir)
	writeWorkspaceFile(t, copyDir, "part.txt", "delivered\n")
	runGit(t, copyDir, "add", ".")
	runGit(t, copyDir, "commit", "-m", "part")
	writeWorkspaceFile(t, own, "plan.md", "mine\n")

	st := newFakeStore()
	st.sessions["ao-1"] = domain.SessionRecord{ID: "ao-1", ProjectID: "proj", Kind: domain.KindOrchestrator,
		Metadata: domain.SessionMetadata{WorkspacePath: own, DiffBaseSHA: "stale", DiffBaseRef: "stale"}}
	st.sessions["ao-2"] = domain.SessionRecord{ID: "ao-2", ProjectID: "proj", Kind: domain.KindWorker,
		Metadata: domain.SessionMetadata{WorkspacePath: own, DiffBaseRef: "main"}}
	copies := &fakeIssueCopies{dirs: map[domain.SessionID]string{"ao-1": copyDir}, changes: make(chan struct{})}
	svc := &Service{store: st, issueCopies: copies, workspaceCache: newWorkspaceCache(workspaceCacheTTL, time.Now)}
	return svc, copies, own, copyDir
}

func filePaths(files []WorkspaceFileSummary, changedOnly bool) []string {
	var out []string
	for _, file := range files {
		if !changedOnly || file.Status != WorkspaceFileUnmodified {
			out = append(out, file.Path)
		}
	}
	return out
}

func TestOrchestratorFilesShowItsIssueCopy(t *testing.T) {
	svc, copies, _, _ := orchestratorFiles(t)
	copies.held = true
	ctx := context.Background()

	got, err := svc.ListWorkspaceFiles(ctx, "ao-1")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(filePaths(got.Files, false), "README.md") || !slices.Equal(filePaths(got.Files, true), []string{"part.txt"}) || !got.IssueCopyHeld {
		t.Fatalf("files=%v changed=%v held=%v", filePaths(got.Files, false), filePaths(got.Files, true), got.IssueCopyHeld)
	}
	manifest, err := svc.GetWorkspaceManifest(ctx, "ao-1")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(filePaths(manifest.Files, true), []string{"part.txt"}) || !manifest.IssueCopyHeld {
		t.Fatalf("manifest = %v held=%v", filePaths(manifest.Files, true), manifest.IssueCopyHeld)
	}

	// A worker keeps reading its own folder.
	worker, err := svc.ListWorkspaceFiles(ctx, "ao-2")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(filePaths(worker.Files, true), []string{"plan.md"}) {
		t.Fatalf("worker changed = %v", filePaths(worker.Files, true))
	}
	// So do the composer's file mentions, which the agent reads from its folder.
	mentions, err := svc.ListWorkspaceFilePaths(ctx, "ao-1")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(mentions.Paths, "plan.md") || slices.Contains(mentions.Paths, "part.txt") {
		t.Fatalf("mention paths = %v", mentions.Paths)
	}
}

func TestOrchestratorWithoutACopyShowsItsOwnFolder(t *testing.T) {
	svc, copies, _, _ := orchestratorFiles(t)
	delete(copies.dirs, "ao-1")

	got, err := svc.ListWorkspaceFiles(context.Background(), "ao-1")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(filePaths(got.Files, false), "plan.md") || got.IssueCopyHeld {
		t.Fatalf("files = %v held=%v", filePaths(got.Files, false), got.IssueCopyHeld)
	}
	if _, ok := svc.IssueCopyDir(context.Background(), "ao-1"); ok {
		t.Fatal("terminal folder without a copy")
	}
}

func TestOrchestratorFilesAreReadOnly(t *testing.T) {
	svc, _, own, copyDir := orchestratorFiles(t)
	ctx := context.Background()
	// A file only its own folder holds still opens, read only too.
	for path, root := range map[string]string{"part.txt": copyDir, "plan.md": own} {
		before, err := svc.GetWorkspaceFile(ctx, "ao-1", path, "")
		if err != nil {
			t.Fatal(err)
		}
		if before.Editable || before.Content == "" {
			t.Fatalf("%s editable=%v content=%q", path, before.Editable, before.Content)
		}
		_, err = svc.UpdateWorkspaceFile(ctx, "ao-1", UpdateWorkspaceFileInput{
			Path: path, Content: "edited\n", ExpectedFileFingerprint: before.FileFingerprint,
		})
		if !errors.Is(err, errOrchestratorFilesReadOnly) {
			t.Fatalf("update %s = %v", path, err)
		}
		if data, _ := os.ReadFile(filepath.Join(root, path)); string(data) != before.Content {
			t.Fatalf("%s was written", path)
		}
	}
	worker, err := svc.GetWorkspaceFile(ctx, "ao-2", "plan.md", "")
	if err != nil || !worker.Editable {
		t.Fatalf("worker file editable=%v err=%v", worker.Editable, err)
	}
}

func TestIssueCopySignalsOnlyForOrchestrators(t *testing.T) {
	svc, copies, _, copyDir := orchestratorFiles(t)
	ctx := context.Background()
	if svc.IssueCopyChanges(ctx, "ao-2") != nil {
		t.Fatal("worker has a copy signal")
	}
	if got := svc.IssueCopyChanges(ctx, "ao-1"); got != (<-chan struct{})(copies.changes) {
		t.Fatal("orchestrator has no copy signal")
	}
	if dir, ok := svc.IssueCopyDir(ctx, "ao-1"); !ok || dir != copyDir {
		t.Fatalf("terminal folder = %q", dir)
	}
	if _, ok := svc.IssueCopyDir(ctx, "ao-2"); ok {
		t.Fatal("worker terminal moved to a copy")
	}
	paths, err := svc.WorkspaceWatchPaths(ctx, "ao-1")
	if err != nil || !slices.Contains(paths, copyDir) {
		t.Fatalf("watch paths = %v, %v", paths, err)
	}
}

// An uncommitted change in the copy offers no edit action either.
func TestOrchestratorSummariesOfferNoEdit(t *testing.T) {
	svc, _, _, copyDir := orchestratorFiles(t)
	ctx := context.Background()
	writeWorkspaceFile(t, copyDir, "part.txt", "edited in a terminal\n")

	editable := func(id domain.SessionID) (bool, bool) {
		t.Helper()
		list, err := svc.ListWorkspaceFiles(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		manifest, err := svc.RefreshWorkspaceManifest(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		canEdit := func(f WorkspaceFileSummary) bool { return f.Editable }
		return slices.ContainsFunc(list.Files, canEdit) || slices.ContainsFunc(list.Sections.Uncommitted, canEdit) || slices.ContainsFunc(list.Sections.Unstaged, canEdit),
			slices.ContainsFunc(manifest.Files, canEdit) || slices.ContainsFunc(manifest.Sections.Uncommitted, canEdit) || slices.ContainsFunc(manifest.Sections.Unstaged, canEdit)
	}
	if list, manifest := editable("ao-1"); list || manifest {
		t.Fatalf("orchestrator editable: list=%v manifest=%v", list, manifest)
	}
	if list, manifest := editable("ao-2"); !list || !manifest {
		t.Fatalf("worker editable: list=%v manifest=%v", list, manifest)
	}
}

// Files search looks where the tree does; composer mentions where the agent reads.
func TestSearchAndMentionsReadTheirOwnCheckout(t *testing.T) {
	svc, _, _, _ := orchestratorFiles(t)
	ctx := context.Background()
	search := func(query string) int {
		t.Helper()
		got, err := svc.SearchWorkspaceFiles(ctx, "ao-1", query, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		return len(got.Results)
	}
	if search("part.txt") != 1 || search("plan.md") != 0 {
		t.Fatal("search does not read the copy")
	}
	mentions, err := svc.ListWorkspaceFilePaths(ctx, "ao-1")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(mentions.Paths, "plan.md") || slices.Contains(mentions.Paths, "part.txt") {
		t.Fatalf("mention paths = %v", mentions.Paths)
	}
}

// A file the issue deleted is shown deleted, not read from the own folder.
func TestDeletedFileStaysInTheCopy(t *testing.T) {
	svc, _, _, copyDir := orchestratorFiles(t)
	ctx := context.Background()
	runGit(t, copyDir, "rm", "README.md")
	runGit(t, copyDir, "commit", "-m", "drop")

	detail, err := svc.GetWorkspaceFile(ctx, "ao-1", "README.md", "")
	if err != nil || !detail.Deleted {
		t.Fatalf("detail deleted=%v err=%v", detail.Deleted, err)
	}
	diffs, err := svc.GetWorkspaceDiffs(ctx, "ao-1", WorkspaceDiffInput{Scope: WorkspaceDiffCombined, Paths: []string{"README.md"}})
	if err != nil || len(diffs.Groups) != 1 || !strings.Contains(diffs.Groups[0].Patch, "deleted file") {
		t.Fatalf("diffs = %+v, %v", diffs.Groups, err)
	}
}

func TestScratchOrchestratorFileOffersNoEdit(t *testing.T) {
	dir := t.TempDir()
	writeWorkspaceFile(t, dir, "note.txt", "note\n")
	st := newFakeStore()
	st.projects["proj"] = domain.ProjectRecord{ID: "proj", Path: dir, Kind: domain.ProjectKindScratch}
	for id, kind := range map[domain.SessionID]domain.SessionKind{"ao-1": domain.KindOrchestrator, "ao-2": domain.KindWorker} {
		st.sessions[id] = domain.SessionRecord{ID: id, ProjectID: "proj", Kind: kind, Metadata: domain.SessionMetadata{WorkspacePath: dir}}
	}
	svc := &Service{store: st, workspaceCache: newWorkspaceCache(workspaceCacheTTL, time.Now)}
	for id, editable := range map[domain.SessionID]bool{"ao-1": false, "ao-2": true} {
		detail, err := svc.GetWorkspaceFile(context.Background(), id, "note.txt", "")
		if err != nil || detail.Editable != editable {
			t.Fatalf("%s editable=%v err=%v", id, detail.Editable, err)
		}
	}
}
