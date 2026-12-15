package sessionmanager

import (
	"context"
	"errors"
	"strings"
	"testing"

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
