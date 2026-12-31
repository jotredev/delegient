package integration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/workspace/gitworktree"
	workspacerouter "github.com/aoagents/agent-orchestrator/backend/internal/adapters/workspace/router"
	"github.com/aoagents/agent-orchestrator/backend/internal/artifactversions"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/lifecycle"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

// failingManager is the real session manager, except that the failAt-th step
// that changes something during a deletion fails.
type failingManager struct {
	*sessionmanager.Manager
	steps, failAt int
}

var errInjected = errors.New("injected failure")

func (f *failingManager) step() error {
	f.steps++
	if f.steps == f.failAt {
		return errInjected
	}
	return nil
}

func (f *failingManager) Kill(ctx context.Context, id domain.SessionID) (bool, error) {
	if err := f.step(); err != nil {
		return false, err
	}
	return f.Manager.Kill(ctx, id)
}

func (f *failingManager) ReleaseSessionForDelete(ctx context.Context, id domain.SessionID, force bool) error {
	if err := f.step(); err != nil {
		return err
	}
	return f.Manager.ReleaseSessionForDelete(ctx, id, force)
}

func (f *failingManager) DeleteSession(ctx context.Context, id domain.SessionID, cleanup bool) error {
	if err := f.step(); err != nil {
		return err
	}
	return f.Manager.DeleteSession(ctx, id, cleanup)
}

// failingStore also counts deleting the chat as one of those steps.
type failingStore struct {
	*sqlite.Store
	manager *failingManager
}

func (f failingStore) DeleteOrchestratorConversation(ctx context.Context, id domain.SessionID, predecessors []domain.SessionID) error {
	if err := f.manager.step(); err != nil {
		return err
	}
	return f.Store.DeleteOrchestratorConversation(ctx, id, predecessors)
}

type chatLab struct {
	t                     *testing.T
	ctx                   context.Context
	git, home, data, repo string
	store                 *sqlite.Store
	manager               *failingManager
	svc                   *sessionsvc.Service
}

func newChatLab(t *testing.T) *chatLab {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available")
	}
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l := &chatLab{t: t, ctx: context.Background(), git: git, home: filepath.Join(tmp, "home"), data: filepath.Join(tmp, "data")}
	t.Setenv("HOME", l.home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	l.repo = seedOriginClone(t, git, tmp)
	if err := os.MkdirAll(l.data, 0o750); err != nil {
		t.Fatal(err)
	}
	workspace, err := gitworktree.New(gitworktree.Options{
		Binary: git, ManagedRoot: filepath.Join(l.data, "worktrees"),
		RepoResolver: gitworktree.StaticRepoResolver{"mer": l.repo},
	})
	if err != nil {
		t.Fatal(err)
	}
	if l.store, err = sqlitetest.Open(l.data); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.store.Close() })
	if err := l.store.UpsertProject(l.ctx, domain.ProjectRecord{
		ID: "mer", Path: l.repo, RegisteredAt: time.Now(),
		Config: domain.ProjectConfig{
			Worker:       domain.RoleOverride{Harness: domain.HarnessClaudeCode},
			Orchestrator: domain.RoleOverride{Harness: domain.HarnessClaudeCode},
		},
	}); err != nil {
		t.Fatal(err)
	}
	messenger := &captureMessenger{}
	lcm := lifecycle.New(l.store, messenger)
	manager := sessionmanager.New(sessionmanager.Deps{
		Runtime: &stubRuntime{}, Agents: historyAgents{}, Store: l.store,
		Workspace: workspacerouter.New(workspacerouter.Deps{Git: workspace, Projects: l.store}),
		Messenger: messenger, Lifecycle: lcm, DataDir: l.data,
		LookPath: func(string) (string, error) { return "/usr/bin/true", nil },
	})
	lcm.SetCompletionTerminator(manager)
	l.manager = &failingManager{Manager: manager}
	branches := &prsvc.BranchDiscard{Store: l.store, Git: workspace, Logger: slog.New(slog.DiscardHandler),
		DefaultBranch: func(context.Context, domain.ProjectRecord) (string, error) { return "main", nil },
		SessionBranches: func(project domain.ProjectRecord, rec domain.SessionRecord) []string {
			return sessionmanager.GeneratedBranches(project, rec, l.data)
		}}
	l.svc = sessionsvc.NewWithDeps(sessionsvc.Deps{Manager: l.manager, Store: failingStore{l.store, l.manager}, DataDir: l.data, Branches: branches,
		ArtifactDeleter: artifactversions.New(l.store, l.data, slog.New(slog.NewTextHandler(io.Discard, nil)))})
	return l
}

func (l *chatLab) record(id domain.SessionID) domain.SessionRecord {
	l.t.Helper()
	rec, ok, err := l.store.GetSession(l.ctx, id)
	if err != nil || !ok {
		l.t.Fatalf("session %s: found=%v err=%v", id, ok, err)
	}
	return rec
}

// traces are what one session leaves on the computer.
type traces struct {
	id                        domain.SessionID
	worktree, branch, history string
	// retired: replacing it removed its worktree and set its uncommitted work
	// aside.
	retired bool
}

// use gives a session uncommitted work, a commit missing from main and a Claude
// Code history.
func (l *chatLab) use(id domain.SessionID) traces {
	l.t.Helper()
	rec := l.record(id)
	out := traces{id: id, worktree: rec.Metadata.WorkspacePath, branch: rec.Metadata.Branch}
	// What a Chat turn keeps of the files.
	runGit(l.t, l.git, out.worktree, "update-ref", "refs/ao/snapshots/"+string(id)+"/turn", "HEAD")
	runGit(l.t, l.git, out.worktree, "commit", "-q", "--allow-empty", "-m", "work of "+string(id))
	out.history = filepath.Join(l.home, ".claude", "projects", regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(out.worktree, "-"))
	if err := os.MkdirAll(out.history, 0o750); err != nil {
		l.t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(out.history, "talk.jsonl"):         `{"cwd":"` + out.worktree + `"}` + "\n",
		filepath.Join(out.worktree, "draft-"+string(id)): "not committed",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			l.t.Fatal(err)
		}
	}
	return out
}

func (l *chatLab) talk(conversation domain.ConversationRecord, id domain.SessionID) {
	l.t.Helper()
	turn := "turn-" + string(id)
	if err := l.store.AdoptProviderTurn(l.ctx, conversation.ID, id, "gen-"+string(id), turn, "provider-"+turn, time.Now()); err != nil {
		l.t.Fatalf("turn of %s: %v", id, err)
	}
}

// orchestrator starts an orchestrator with a chat it has talked in, and one
// worker.
func (l *chatLab) orchestrator() (domain.ConversationRecord, traces, traces) {
	l.t.Helper()
	spawned, err := l.svc.SpawnOrchestrator(l.ctx, sessionsvc.SpawnOrchestratorInput{ProjectID: "mer", New: true})
	if err != nil {
		l.t.Fatalf("spawn orchestrator: %v", err)
	}
	conversation, err := l.store.CreateConversation(l.ctx, "conv-"+string(spawned.ID), domain.ConversationScopeProject, "mer", spawned.ID, time.Now())
	if err != nil {
		l.t.Fatal(err)
	}
	l.talk(conversation, spawned.ID)
	worker, _, _, err := l.manager.Spawn(l.ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindWorker, Prompt: "do it", ParentSessionID: spawned.ID})
	if err != nil {
		l.t.Fatalf("spawn worker: %v", err)
	}
	return conversation, l.use(spawned.ID), l.use(worker.ID)
}

// replace swaps the orchestrator for a clean one that keeps its chat.
func (l *chatLab) replace(conversation domain.ConversationRecord, id domain.SessionID, talks bool) traces {
	l.t.Helper()
	next, err := l.svc.SpawnOrchestrator(l.ctx, sessionsvc.SpawnOrchestratorInput{ProjectID: "mer", Clean: true, ReplaceSessionID: id})
	if err != nil {
		l.t.Fatalf("replace %s: %v", id, err)
	}
	if talks {
		l.talk(conversation, next.ID)
	}
	return l.use(next.ID)
}

func (l *chatLab) check(id domain.SessionID) sessionsvc.DeletionCheck {
	l.t.Helper()
	check, err := l.svc.CheckOrchestratorDeletion(l.ctx, id, nil)
	if err != nil {
		l.t.Fatal(err)
	}
	return check
}

func (l *chatLab) delete(id domain.SessionID, acknowledged []string) error {
	return l.svc.DeleteOrchestrator(l.ctx, id, sessionsvc.DeleteOrchestratorOptions{Acknowledged: acknowledged})
}

func keys(check sessionsvc.DeletionCheck) []string {
	var out []string
	for _, item := range check.Pending {
		out = append(out, item.Key)
	}
	return out
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, os.ErrNotExist)
}

func (l *chatLab) hasRef(ref string) bool {
	l.t.Helper()
	out, err := exec.Command(l.git, "-C", l.repo, "for-each-ref", ref).Output()
	if err != nil {
		l.t.Fatal(err)
	}
	return len(out) != 0
}

func (l *chatLab) assertGone(conversation domain.ConversationRecord, all []traces) {
	l.t.Helper()
	for _, s := range all {
		if _, ok, err := l.store.GetSession(l.ctx, s.id); err != nil || ok {
			l.t.Errorf("record %s remains (%v)", s.id, err)
		}
		for _, path := range []string{s.worktree, s.history} {
			if exists(path) {
				l.t.Errorf("%s of %s remains", path, s.id)
			}
		}
		for _, ref := range []string{"refs/heads/" + s.branch, "refs/ao/preserved/" + string(s.id), "refs/ao/snapshots/" + string(s.id)} {
			if l.hasRef(ref) {
				l.t.Errorf("%s of %s remains", ref, s.id)
			}
		}
	}
	if _, err := l.store.ConversationMessages(l.ctx, conversation.ID); err != nil || l.hasTurns(conversation) {
		l.t.Errorf("conversation %s remains", conversation.ID)
	}
}

func (l *chatLab) assertUntouched(conversation domain.ConversationRecord, all []traces) {
	l.t.Helper()
	for _, s := range all {
		l.record(s.id)
		paths := []string{s.worktree, s.history, filepath.Join(s.worktree, "draft-"+string(s.id))}
		if s.retired {
			paths = []string{s.history}
			if !l.hasRef("refs/ao/preserved/" + string(s.id)) {
				l.t.Errorf("the uncommitted work of %s was dropped", s.id)
			}
		}
		for _, path := range paths {
			if !exists(path) {
				l.t.Errorf("%s of %s was deleted", path, s.id)
			}
		}
		if !l.hasRef("refs/ao/snapshots/" + string(s.id)) {
			l.t.Errorf("the snapshots of %s were deleted", s.id)
		}
		if !l.hasRef("refs/heads/" + s.branch) {
			l.t.Errorf("branch %s of %s was deleted", s.branch, s.id)
		}
	}
	if _, err := l.store.ConversationMessages(l.ctx, conversation.ID); err != nil || !l.hasTurns(conversation) {
		l.t.Errorf("conversation %s: %v", conversation.ID, err)
	}
}

func (l *chatLab) hasTurns(conversation domain.ConversationRecord) bool {
	l.t.Helper()
	has, err := l.store.HasConversationTurns(l.ctx, conversation.ID)
	if err != nil {
		l.t.Fatal(err)
	}
	return has
}

// chain is an orchestrator replaced the given number of times, with its worker,
// next to another live one that nothing may touch.
type chain struct {
	*chatLab
	conversation, otherConversation domain.ConversationRecord
	current                         domain.SessionID
	predecessors                    []domain.SessionID
	doomed, other                   []traces
}

func newChain(t *testing.T, replacements int, everyoneTalks bool) *chain {
	t.Helper()
	l := newChatLab(t)
	otherConversation, other, otherWorker := l.orchestrator()
	conversation, first, worker := l.orchestrator()
	c := &chain{chatLab: l, conversation: conversation, otherConversation: otherConversation, current: first.id,
		doomed: []traces{first, worker}, other: []traces{other, otherWorker}}
	for i := range replacements {
		c.predecessors = append(c.predecessors, c.current)
		next := l.replace(conversation, c.current, everyoneTalks || i == replacements-1)
		c.current = next.id
		c.doomed[slices.IndexFunc(c.doomed, func(s traces) bool { return s.id == c.predecessors[i] })].retired = true
		c.doomed = append(c.doomed, next)
	}
	return c
}

func TestDeletingAChatOrchestratorTakesItsConversationAndPredecessors(t *testing.T) {
	for _, tc := range []struct {
		replacements  int
		everyoneTalks bool
	}{{0, true}, {1, true}, {2, true}, {2, false}} {
		t.Run(fmt.Sprintf("replaced_%d_times_all_talk_%v", tc.replacements, tc.everyoneTalks), func(t *testing.T) {
			c := newChain(t, tc.replacements, tc.everyoneTalks)
			check := c.check(c.current)
			if check.Workers != 1 {
				t.Errorf("workers = %d, want 1", check.Workers)
			}
			for _, id := range c.predecessors {
				for _, cause := range []string{sessionsvc.PendingDirty, sessionsvc.PendingUnmerged} {
					if !slices.ContainsFunc(check.Pending, func(item sessionsvc.DeletionItem) bool {
						return item.SessionID == id && item.Cause == cause
					}) {
						t.Errorf("the alert does not name the %s work of predecessor %s: %+v", cause, id, check.Pending)
					}
				}
			}
			if err := c.delete(c.current, keys(check)); err != nil {
				t.Fatal(err)
			}
			c.assertGone(c.conversation, c.doomed)
			c.assertUntouched(c.otherConversation, c.other)
		})
	}
}

// What a predecessor left is not lost on a confirmation that did not name it.
func TestPredecessorWorkNeedsItsOwnConfirmation(t *testing.T) {
	c := newChain(t, 1, true)
	var acknowledged []string
	for _, item := range c.check(c.current).Pending {
		if item.SessionID != c.predecessors[0] {
			acknowledged = append(acknowledged, item.Key)
		}
	}
	var apiErr *apierr.Error
	if err := c.delete(c.current, acknowledged); !errors.As(err, &apiErr) || apiErr.Code != "ORCHESTRATOR_WORK_CHANGED" {
		t.Fatalf("delete = %v, want ORCHESTRATOR_WORK_CHANGED", err)
	}
	c.assertUntouched(c.conversation, c.doomed)
}

func TestDeletingAReplacedPredecessorIsRefusedUpFront(t *testing.T) {
	c := newChain(t, 2, false)
	for _, id := range c.predecessors {
		for _, err := range []error{
			c.delete(id, nil),
			func() error { _, err := c.svc.CheckOrchestratorDeletion(c.ctx, id, nil); return err }(),
		} {
			var apiErr *apierr.Error
			if !errors.As(err, &apiErr) || apiErr.Code != "ORCHESTRATOR_REPLACED" {
				t.Fatalf("predecessor %s: %v, want ORCHESTRATOR_REPLACED", id, err)
			}
		}
	}
	if c.manager.steps != 0 && c.record(c.current).IsTerminated {
		t.Fatal("something was stopped")
	}
	c.assertUntouched(c.conversation, c.doomed)
}

func TestDeletingAnOrchestratorFinishesAfterAFailureAtAnyStep(t *testing.T) {
	for n := 1; ; n++ {
		var failed bool
		t.Run(fmt.Sprintf("step_%d", n), func(t *testing.T) {
			c := newChain(t, 2, true)
			acknowledged := keys(c.check(c.current))
			c.manager.steps, c.manager.failAt = 0, n
			err := c.delete(c.current, acknowledged)
			if failed = err != nil; !failed {
				c.assertGone(c.conversation, c.doomed)
				return
			}
			c.manager.failAt = 0
			// What stopping and deleting changed is shown again.
			if err := c.delete(c.current, keys(c.check(c.current))); err != nil {
				t.Fatalf("retry after %v: %v", err, err)
			}
			c.assertGone(c.conversation, c.doomed)
			c.assertUntouched(c.otherConversation, c.other)
		})
		if !failed || t.Failed() {
			return
		}
	}
}

// The state the previous version left: the workers gone, the orchestrator
// archived, and nothing recording whom it replaced.
func TestDeletingAnOrchestratorLeftHalfDeletedFinishes(t *testing.T) {
	c := newChain(t, 1, true)
	if _, err := c.manager.Manager.Kill(c.ctx, c.current); err != nil {
		t.Fatal(err)
	}
	worker := c.doomed[1]
	record := c.record(worker.id)
	if _, err := c.manager.Manager.Kill(c.ctx, worker.id); err != nil {
		t.Fatal(err)
	}
	if err := c.manager.Manager.ReleaseSessionForDelete(c.ctx, worker.id, true); err != nil {
		t.Fatal(err)
	}
	if err := c.manager.Manager.DeleteSession(c.ctx, worker.id, true); err != nil {
		t.Fatal(err)
	}
	// Its branch went before its record did.
	runGit(t, c.git, c.repo, "branch", "-q", "-D", record.Metadata.Branch)
	db, err := sql.Open("sqlite", filepath.Join(c.data, "delegient.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(c.ctx, `DELETE FROM orchestrator_predecessors`); err != nil && !strings.Contains(err.Error(), "no such table") {
		t.Fatal(err)
	}
	if err := c.delete(c.current, keys(c.check(c.current))); err != nil {
		t.Fatal(err)
	}
	c.assertGone(c.conversation, c.doomed)
	c.assertUntouched(c.otherConversation, c.other)
}

// Orchestrators once shared one folder per project, which a replaced one still
// records.
func TestDeletingAnOrchestratorRemovesTheFolderItSharedWithItsPredecessor(t *testing.T) {
	c := newChain(t, 1, true)
	db, err := sql.Open("sqlite", filepath.Join(c.data, "delegient.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	folder := c.record(c.current).Metadata.WorkspacePath
	if _, err := db.ExecContext(c.ctx, `UPDATE sessions SET workspace_path = ? WHERE id = ?`, folder, c.predecessors[0]); err != nil {
		t.Fatal(err)
	}
	// With one folder there is one history for both.
	current := c.doomed[len(c.doomed)-1]
	i := slices.IndexFunc(c.doomed, func(s traces) bool { return s.id == c.predecessors[0] })
	if err := os.RemoveAll(c.doomed[i].history); err != nil {
		t.Fatal(err)
	}
	c.doomed[i].history = current.history
	if err := c.delete(c.current, keys(c.check(c.current))); err != nil {
		t.Fatal(err)
	}
	c.assertGone(c.conversation, c.doomed)
	if exists(folder) {
		t.Fatalf("the shared folder %s remains", folder)
	}
}

// A terminal orchestrator has no chat to tell whom it replaced.
func TestDeletingAReplacedTerminalOrchestratorTakesItsPredecessors(t *testing.T) {
	l := newChatLab(t)
	first, err := l.svc.SpawnOrchestrator(l.ctx, sessionsvc.SpawnOrchestratorInput{ProjectID: "mer", New: true})
	if err != nil {
		t.Fatal(err)
	}
	doomed := []traces{l.use(first.ID)}
	current := first.ID
	for range 2 {
		next, err := l.svc.SpawnOrchestrator(l.ctx, sessionsvc.SpawnOrchestratorInput{ProjectID: "mer", Clean: true, ReplaceSessionID: current})
		if err != nil {
			t.Fatal(err)
		}
		current = next.ID
		doomed = append(doomed, l.use(current))
	}
	if err := l.delete(current, keys(l.check(current))); err != nil {
		t.Fatal(err)
	}
	sessions, err := l.store.ListSessions(l.ctx, "mer")
	if err != nil || len(sessions) != 0 {
		t.Fatalf("left: %v (%v)", sessions, err)
	}
	for _, s := range doomed {
		for _, ref := range []string{"refs/heads/" + s.branch, "refs/ao/preserved/" + string(s.id)} {
			if l.hasRef(ref) {
				t.Errorf("%s remains", ref)
			}
		}
		if exists(s.history) || exists(s.worktree) {
			t.Errorf("files of %s remain", s.id)
		}
	}
}

// Switching between chat and terminal keeps the chat, which still has to go.
func TestDeletingAnOrchestratorThatSwitchedModeTakesItsConversation(t *testing.T) {
	for _, mode := range []domain.SessionMode{domain.SessionModeChat, domain.SessionModeTUI} {
		t.Run(string(mode), func(t *testing.T) {
			c := newChain(t, 1, true)
			rec := c.record(c.current)
			rec.Mode = mode
			if err := c.store.UpdateSession(c.ctx, rec); err != nil {
				t.Fatal(err)
			}
			if err := c.delete(c.current, keys(c.check(c.current))); err != nil {
				t.Fatal(err)
			}
			c.assertGone(c.conversation, c.doomed)
		})
	}
}

// turnHolders returns who each turn of a conversation is filed under.
func (l *chatLab) turnHolders(conversation domain.ConversationRecord) map[string]string {
	l.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(l.data, "delegient.db"))
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(l.ctx, `SELECT id, handled_by_session_id FROM conversation_turns WHERE conversation_id = ?`, conversation.ID)
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var turn, holder string
		if err := rows.Scan(&turn, &holder); err != nil {
			l.t.Fatal(err)
		}
		out[turn] = holder
	}
	if err := rows.Err(); err != nil {
		l.t.Fatal(err)
	}
	return out
}

// restore brings a replaced orchestrator back, as the archive allows.
func (l *chatLab) restore(id domain.SessionID) traces {
	l.t.Helper()
	if _, err := l.svc.Restore(l.ctx, id); err != nil {
		l.t.Fatalf("restore %s: %v", id, err)
	}
	rec := l.record(id)
	return traces{id: id, worktree: rec.Metadata.WorkspacePath, branch: rec.Metadata.Branch,
		history: filepath.Join(l.home, ".claude", "projects", regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(rec.Metadata.WorkspacePath, "-"))}
}

// A replaced orchestrator that was brought back and lives on its own is
// deleted on its own: its successor's chat keeps every turn.
func TestDeletingARestoredPredecessorLeavesItsSuccessorsChat(t *testing.T) {
	for name, tc := range map[string]struct {
		ownChat, stopped bool
		failAt           int
	}{
		"running":                {},
		"running with own chat":  {ownChat: true},
		"stopped after own chat": {ownChat: true, stopped: true},
		"fails once stopped":     {failAt: 2},
	} {
		t.Run(name, func(t *testing.T) {
			c := newChain(t, 1, true)
			id := c.predecessors[0]
			restored := c.restore(id)
			if tc.ownChat {
				own, err := c.store.CreateConversation(c.ctx, "conv-own", domain.ConversationScopeProject, "mer", id, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				if err := c.store.AdoptProviderTurn(c.ctx, own.ID, id, "gen-own", "turn-own", "provider-turn-own", time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			if tc.stopped {
				if _, err := c.manager.Manager.Kill(c.ctx, id); err != nil {
					t.Fatal(err)
				}
			}
			turns := c.turnHolders(c.conversation)

			acknowledged := keys(c.check(id))
			c.manager.steps, c.manager.failAt = 0, tc.failAt
			err := c.delete(id, acknowledged)
			if tc.failAt > 0 {
				if err == nil {
					t.Fatal("the injected failure did not happen")
				}
				c.manager.failAt = 0
				err = c.delete(id, keys(c.check(id)))
			}
			if err != nil {
				t.Fatal(err)
			}

			if _, ok, err := c.store.GetSession(c.ctx, id); err != nil || ok {
				t.Errorf("record %s remains (%v)", id, err)
			}
			for _, path := range []string{restored.worktree, restored.history} {
				if exists(path) {
					t.Errorf("%s remains", path)
				}
			}
			for turn := range turns {
				turns[turn] = string(c.current)
			}
			if got := c.turnHolders(c.conversation); !maps.Equal(got, turns) {
				t.Errorf("turns of the successor's chat = %v, want %v", got, turns)
			}
			successor := c.doomed[len(c.doomed)-1]
			c.assertUntouched(c.conversation, []traces{successor})
			if err := c.delete(c.current, keys(c.check(c.current))); err != nil {
				t.Fatalf("delete the successor afterwards: %v", err)
			}
		})
	}
}

// Brought back and stopped again without a chat of its own, it is part of its
// successor once more: what the refusal says, deleting that one does.
func TestARestoredThenStoppedPredecessorGoesWithItsSuccessor(t *testing.T) {
	c := newChain(t, 1, true)
	id := c.predecessors[0]
	c.restore(id)
	if _, err := c.manager.Manager.Kill(c.ctx, id); err != nil {
		t.Fatal(err)
	}
	var apiErr *apierr.Error
	if err := c.delete(id, nil); !errors.As(err, &apiErr) || apiErr.Code != "ORCHESTRATOR_REPLACED" {
		t.Fatalf("delete = %v, want ORCHESTRATOR_REPLACED", err)
	}
	if got := apiErr.Details["successorName"]; got == nil || got == "" {
		t.Fatalf("details = %v, want the successor's name", apiErr.Details)
	}
	if err := c.delete(c.current, keys(c.check(c.current))); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := c.store.GetSession(c.ctx, id); err != nil || ok {
		t.Errorf("record %s remains (%v)", id, err)
	}
}

// A live predecessor is not part of its successor's deletion.
func TestDeletingTheSuccessorLeavesARestoredPredecessor(t *testing.T) {
	c := newChain(t, 1, true)
	id := c.predecessors[0]
	restored := c.restore(id)
	if err := c.delete(c.current, keys(c.check(c.current))); err != nil {
		t.Fatal(err)
	}
	if c.record(id).IsTerminated || !exists(restored.worktree) {
		t.Fatal("the restored orchestrator was touched")
	}
	if err := c.delete(id, keys(c.check(id))); err != nil {
		t.Fatal(err)
	}
}
