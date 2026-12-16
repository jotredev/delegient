package sessionmanager

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// namedTypedTask launches a session and lets naming give it a typed branch.
func namedTypedTask(t *testing.T, taskType domain.TaskType, slug string) (*Manager, *fakeStore, string, domain.SessionRecord) {
	t.Helper()
	m, st, ws, repo := newGitTaskPreparationManager(t)
	rec, root := launchedTaskSession(t, m, st, ws)
	typed := st.sessions[rec.ID]
	typed.TaskType = taskType
	st.sessions[rec.ID] = typed
	m.nameTaskBranchLater(context.Background(), rec, root, nil, nameNow(generatedTaskName{Slug: slug}), func() {})
	return m, st, repo, rec
}

func TestChangeTaskTypeRenamesUnpushedBranch(t *testing.T) {
	m, st, repo, rec := namedTypedTask(t, domain.TaskTypeFeat, "login")
	if got := st.sessions[rec.ID].Metadata.Branch; got != "feat/login" {
		t.Fatalf("named branch = %q", got)
	}
	res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFix)
	if err != nil || !res.BranchRenamed {
		t.Fatalf("change = %+v, %v", res, err)
	}
	actual := st.sessions[rec.ID]
	if actual.TaskType != domain.TaskTypeFix || actual.Metadata.Branch != "fix/login" || actual.TemporaryBranch != "orchestrator/mer-1/root" {
		t.Fatalf("session after change = %+v", actual)
	}
	if got := strings.TrimSpace(runManagerGit(t, repo, "branch", "--list", "fix/login", "feat/login")); got != "+ fix/login" {
		t.Fatalf("branches = %q", got)
	}
}

func TestChangeTaskTypePushedBranchKeepsName(t *testing.T) {
	m, st, repo, rec := namedTypedTask(t, domain.TaskTypeFeat, "login")
	runManagerGit(t, repo, "update-ref", "refs/remotes/origin/feat/login", strings.TrimSpace(runManagerGit(t, repo, "rev-parse", "main")))
	res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFix)
	if err != nil || res.BranchRenamed {
		t.Fatalf("change = %+v, %v", res, err)
	}
	if actual := st.sessions[rec.ID]; actual.TaskType != domain.TaskTypeFix || actual.Metadata.Branch != "feat/login" {
		t.Fatalf("session after change = %+v", actual)
	}
}

func TestChangeTaskTypeExplicitBranchKeepsName(t *testing.T) {
	m, st, ws, _ := newGitTaskPreparationManager(t)
	rec, err := st.CreateSession(context.Background(), domain.SessionRecord{ProjectID: "mer", Kind: domain.KindWorker, TaskType: domain.TaskTypeFeat})
	if err != nil {
		t.Fatal(err)
	}
	root, err := ws.Create(context.Background(), ports.WorkspaceConfig{ProjectID: "mer", SessionID: rec.ID, Branch: "fix/mine", BaseBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	rec.Metadata.Branch, rec.Metadata.WorkspacePath = root.Branch, root.Path
	st.sessions[rec.ID] = rec
	res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeDocs)
	if err != nil || res.BranchRenamed {
		t.Fatalf("change = %+v, %v", res, err)
	}
	if actual := st.sessions[rec.ID]; actual.TaskType != domain.TaskTypeDocs || actual.Metadata.Branch != "fix/mine" {
		t.Fatalf("session after change = %+v", actual)
	}
}

// The type picked while naming still runs is stored, and the pending rename
// reads it instead of the model's guess.
func TestChangeTaskTypeBeforeNamingWins(t *testing.T) {
	m, st, ws, _ := newGitTaskPreparationManager(t)
	rec, root := launchedTaskSession(t, m, st, ws)
	m.setBranchNaming(rec.ID, true)
	res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeDocs)
	if err != nil || res.BranchRenamed {
		t.Fatalf("change = %+v, %v", res, err)
	}
	if actual := st.sessions[rec.ID]; actual.TaskType != domain.TaskTypeDocs || actual.Metadata.Branch != "orchestrator/mer-1/root" {
		t.Fatalf("session after change = %+v", actual)
	}
	m.nameTaskBranchLater(context.Background(), rec, root, nil, nameNow(generatedTaskName{Slug: "login", Type: domain.TaskTypeFeat}), func() {})
	if actual := st.sessions[rec.ID]; actual.TaskType != domain.TaskTypeDocs || actual.Metadata.Branch != "docs/login" {
		t.Fatalf("session after naming = %+v", actual)
	}
}

// A task named before types existed has no type and an untyped generated name.
func TestChangeTaskTypeLegacySession(t *testing.T) {
	m, st, repo, rec := namedTypedTask(t, "", "login")
	if got := st.sessions[rec.ID].Metadata.Branch; got != "orchestrator/login/root" {
		t.Fatalf("legacy branch = %q", got)
	}
	res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFix)
	if err != nil || !res.BranchRenamed {
		t.Fatalf("change = %+v, %v", res, err)
	}
	if actual := st.sessions[rec.ID]; actual.TaskType != domain.TaskTypeFix || actual.Metadata.Branch != "fix/login" {
		t.Fatalf("session after change = %+v", actual)
	}
	if got := strings.TrimSpace(runManagerGit(t, repo, "branch", "--list", "fix/login")); got != "+ fix/login" {
		t.Fatalf("branches = %q", got)
	}
}

func TestChangeTaskTypeStripsCollisionSuffix(t *testing.T) {
	m, st, repo, rec := namedTypedTask(t, domain.TaskTypeFeat, "login")
	runManagerGit(t, repo, "branch", "fix/login")
	res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFix)
	if err != nil || !res.BranchRenamed || st.sessions[rec.ID].Metadata.Branch != "fix/login-2" {
		t.Fatalf("change = %+v, %v, branch %q", res, err, st.sessions[rec.ID].Metadata.Branch)
	}
	res, err = m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeDocs)
	if err != nil || !res.BranchRenamed || st.sessions[rec.ID].Metadata.Branch != "docs/login" {
		t.Fatalf("change = %+v, %v, branch %q", res, err, st.sessions[rec.ID].Metadata.Branch)
	}
}

func TestChangeTaskTypeRejections(t *testing.T) {
	m, st, ws, _ := newGitTaskPreparationManager(t)
	rec, _ := launchedTaskSession(t, m, st, ws)
	if _, err := m.ChangeTaskType(context.Background(), rec.ID, "bogus"); err == nil {
		t.Fatal("unknown type accepted")
	}
	if _, err := m.ChangeTaskType(context.Background(), "ghost-1", domain.TaskTypeFix); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown session err = %v", err)
	}
	orch := st.sessions[rec.ID]
	orch.Kind = domain.KindOrchestrator
	st.sessions[rec.ID] = orch
	if _, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFix); !errors.Is(err, ErrTaskTypeNotApplicable) {
		t.Fatalf("orchestrator err = %v", err)
	}
}

// lockedStore makes the fake store safe for the tests that drive it from
// several goroutines. fakeStore itself is not built for concurrent use.
type lockedStore struct {
	*fakeStore
	mu sync.Mutex
}

func (l *lockedStore) GetSession(ctx context.Context, id domain.SessionID) (domain.SessionRecord, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fakeStore.GetSession(ctx, id)
}

func (l *lockedStore) SetSessionTaskType(ctx context.Context, id domain.SessionID, t domain.TaskType, at time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fakeStore.SetSessionTaskType(ctx, id, t, at)
}

func (l *lockedStore) SetSessionTaskTypeIfUnset(ctx context.Context, id domain.SessionID, t domain.TaskType, at time.Time) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fakeStore.SetSessionTaskTypeIfUnset(ctx, id, t, at)
}

func (l *lockedStore) SetSessionTaskBranch(ctx context.Context, id domain.SessionID, expected, branch string, repos map[string]string, now time.Time) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fakeStore.SetSessionTaskBranch(ctx, id, expected, branch, repos, now)
}

func (l *lockedStore) UpdateSession(ctx context.Context, rec domain.SessionRecord) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fakeStore.UpdateSession(ctx, rec)
}

func (l *lockedStore) SetSessionBranchNaming(ctx context.Context, id domain.SessionID, naming bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fakeStore.SetSessionBranchNaming(ctx, id, naming)
}

func (l *lockedStore) RenameSessionIfDisplayName(ctx context.Context, id domain.SessionID, current, name string, at time.Time) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fakeStore.RenameSessionIfDisplayName(ctx, id, current, name, at)
}

func (l *lockedStore) ListSessionWorktrees(ctx context.Context, id domain.SessionID) ([]domain.SessionWorktreeRecord, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fakeStore.ListSessionWorktrees(ctx, id)
}

// hookNamer lets a test act while a rename holds the project gate, or fail it.
type hookNamer struct {
	ports.Workspace
	rename func(ctx context.Context, info ports.WorkspaceProjectInfo, branch string) (ports.WorkspaceProjectInfo, error)
}

func (h hookNamer) RenameTaskBranch(ctx context.Context, info ports.WorkspaceProjectInfo, branch string) (ports.WorkspaceProjectInfo, error) {
	return h.rename(ctx, info, branch)
}

func (h hookNamer) RevertTaskBranch(ctx context.Context, renamed, original ports.WorkspaceProjectInfo) (ports.WorkspaceProjectInfo, error) {
	return h.Workspace.(ports.WorkspaceTaskNamer).RevertTaskBranch(ctx, renamed, original)
}

// The person changes the type while naming has read the old type and renames
// under the project gate: the change waits for the gate, then renames again.
func TestChangeTaskTypeDuringNamingRenameWins(t *testing.T) {
	m, st, ws, _ := newGitTaskPreparationManager(t)
	rec, root := launchedTaskSession(t, m, st, ws)
	typed := st.sessions[rec.ID]
	typed.TaskType, typed.BranchNaming = domain.TaskTypeFeat, true
	st.sessions[rec.ID] = typed
	git := m.workspace.(ports.WorkspaceTaskNamer)
	m.store = &lockedStore{fakeStore: st}
	done := make(chan error, 1)
	var once sync.Once
	m.workspace = hookNamer{Workspace: ws, rename: func(ctx context.Context, info ports.WorkspaceProjectInfo, branch string) (ports.WorkspaceProjectInfo, error) {
		// Only the naming rename starts the person's change; the change's own rename must not.
		once.Do(func() {
			go func() {
				_, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFix)
				done <- err
			}()
			time.Sleep(150 * time.Millisecond)
		})
		return git.RenameTaskBranch(ctx, info, branch)
	}}
	m.nameTaskBranchLater(context.Background(), rec, root, nil, nameNow(generatedTaskName{Slug: "login", Type: domain.TaskTypeFeat}), func() {})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if actual := st.sessions[rec.ID]; actual.TaskType != domain.TaskTypeFix || actual.Metadata.Branch != "fix/login" {
		t.Fatalf("session after both = %+v", actual)
	}
}

// A rename that fails for a reason other than a pushed branch still reports
// success: the type is stored and the branch keeps its name.
func TestChangeTaskTypeRenameFailureIsNotAnError(t *testing.T) {
	m, st, _, rec := namedTypedTask(t, domain.TaskTypeFeat, "login")
	m.workspace = hookNamer{Workspace: m.workspace, rename: func(_ context.Context, info ports.WorkspaceProjectInfo, _ string) (ports.WorkspaceProjectInfo, error) {
		return info, errors.New("git exploded")
	}}
	res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFix)
	if err != nil || res.BranchRenamed {
		t.Fatalf("change = %+v, %v", res, err)
	}
	if actual := st.sessions[rec.ID]; actual.TaskType != domain.TaskTypeFix || actual.Metadata.Branch != "feat/login" {
		t.Fatalf("session after change = %+v", actual)
	}
}

// Two changes at once never end with a branch that disagrees with the type or
// an error: each reads the row under the gate.
func TestChangeTaskTypeConcurrentChangesAgree(t *testing.T) {
	m, st, _, rec := namedTypedTask(t, domain.TaskTypeFeat, "login")
	m.store = &lockedStore{fakeStore: st}
	errs := make(chan error, 2)
	for _, tt := range []domain.TaskType{domain.TaskTypeFix, domain.TaskTypeDocs} {
		go func() {
			_, err := m.ChangeTaskType(context.Background(), rec.ID, tt)
			errs <- err
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if actual := st.sessions[rec.ID]; !strings.HasPrefix(actual.Metadata.Branch, string(actual.TaskType)+"/") {
		t.Fatalf("branch %q disagrees with type %q", actual.Metadata.Branch, actual.TaskType)
	}
}

func TestChangeTaskTypeReportsWhyBranchKept(t *testing.T) {
	m, st, repo, rec := namedTypedTask(t, domain.TaskTypeFeat, "login")
	if res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFeat); err != nil || res.BranchKept != BranchKeptUnchanged {
		t.Fatalf("same type = %+v, %v", res, err)
	}
	cur := st.sessions[rec.ID]
	cur.BranchNaming = true
	st.sessions[rec.ID] = cur
	if res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFix); err != nil || res.BranchKept != BranchKeptPending {
		t.Fatalf("pending = %+v, %v", res, err)
	}
	cur.BranchNaming = false
	st.sessions[rec.ID] = cur
	runManagerGit(t, repo, "update-ref", "refs/remotes/origin/feat/login", strings.TrimSpace(runManagerGit(t, repo, "rev-parse", "main")))
	if res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeDocs); err != nil || res.BranchKept != BranchKeptPushed {
		t.Fatalf("pushed = %+v, %v", res, err)
	}
	cur.Metadata.Branch = "mine"
	st.sessions[rec.ID] = cur
	if res, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeTest); err != nil || res.BranchKept != BranchKeptManual {
		t.Fatalf("manual = %+v, %v", res, err)
	}
}

func TestChangeTaskTypeRejectsProjectlessWorker(t *testing.T) {
	m, st, ws, _ := newGitTaskPreparationManager(t)
	rec, _ := launchedTaskSession(t, m, st, ws)
	cur := st.sessions[rec.ID]
	cur.ProjectID = ""
	st.sessions[rec.ID] = cur
	if _, err := m.ChangeTaskType(context.Background(), rec.ID, domain.TaskTypeFix); !errors.Is(err, ErrTaskTypeNotApplicable) {
		t.Fatalf("projectless err = %v", err)
	}
}
