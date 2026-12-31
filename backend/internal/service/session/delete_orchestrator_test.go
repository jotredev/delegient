package session

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// orchestratorCommander stops, inspects and deletes through the store, as the
// manager does, and can fail any one step.
type orchestratorCommander struct {
	*storeDeletingCommander
	work     map[domain.SessionID]sessionmanager.SessionWork
	workErr  map[domain.SessionID]error
	killErr  map[domain.SessionID]error
	release  error
	delete   error
	killed   []domain.SessionID
	released map[domain.SessionID]bool // session id -> forced
	merged   []string                  // pull request commits the last inspection was given
	// onKill plays what an agent does while it is being stopped.
	onKill  func(domain.SessionID)
	events  []string           // kills, cache reclaims and record deletions, in order
	cleaned []domain.SessionID // folders released ahead of the branches
}

func (c *orchestratorCommander) ReclaimBuildCache(_ context.Context, id domain.SessionID) {
	c.events = append(c.events, "reclaim:"+string(id))
}

func (c *orchestratorCommander) CleanupSession(_ context.Context, id domain.SessionID) (string, error) {
	c.cleaned = append(c.cleaned, id)
	return "", nil
}

func (c *orchestratorCommander) InspectSessionWork(_ context.Context, id domain.SessionID, merged []string) (sessionmanager.SessionWork, error) {
	c.merged = merged
	// Like the real reading, a commit a merged pull request holds is not ahead.
	work := c.work[id]
	work.Branches = slices.DeleteFunc(slices.Clone(work.Branches), func(b sessionmanager.RepoBranch) bool {
		return slices.Contains(merged, b.HeadSHA)
	})
	return work, c.workErr[id]
}

func (c *orchestratorCommander) Kill(ctx context.Context, id domain.SessionID) (bool, error) {
	if err := c.killErr[id]; err != nil {
		return false, err
	}
	rec, _, err := c.store.GetSession(ctx, id)
	if err != nil {
		return false, err
	}
	c.killed = append(c.killed, id)
	c.events = append(c.events, "kill:"+string(id))
	if c.onKill != nil {
		c.onKill(id)
	}
	rec.IsTerminated = true
	return true, c.store.UpdateSession(ctx, rec)
}

func (c *orchestratorCommander) ReleaseSessionForDelete(_ context.Context, id domain.SessionID, force bool) error {
	if c.release != nil {
		return c.release
	}
	c.released[id] = force
	return nil
}

func (c *orchestratorCommander) DeleteSession(ctx context.Context, id domain.SessionID, cleanup bool) error {
	if c.delete != nil {
		return c.delete
	}
	c.events = append(c.events, "delete:"+string(id))
	return c.storeDeletingCommander.DeleteSession(ctx, id, cleanup)
}

type deletionFixture struct {
	keptFixture
	commander *orchestratorCommander
}

func newOrchestratorFixture(t *testing.T) deletionFixture {
	t.Helper()
	f := newKeptFixture(t)
	commander := &orchestratorCommander{
		storeDeletingCommander: &storeDeletingCommander{fakeCommander: &fakeCommander{}, store: f.store},
		work:                   map[domain.SessionID]sessionmanager.SessionWork{},
		workErr:                map[domain.SessionID]error{},
		killErr:                map[domain.SessionID]error{},
		released:               map[domain.SessionID]bool{},
	}
	f.svc = NewWithDeps(Deps{Manager: commander, Store: f.store, DataDir: f.dataDir, ArtifactDeleter: dirEmptier{dataDir: f.dataDir}})
	return deletionFixture{keptFixture: f, commander: commander}
}

func (f deletionFixture) session(t *testing.T, name string, kind domain.SessionKind, parent domain.SessionID, state domain.ActivityState, terminated bool) domain.SessionID {
	t.Helper()
	ctx := context.Background()
	rec, err := f.store.CreateSession(ctx, domain.SessionRecord{
		ProjectID: "mer", Kind: kind, DisplayName: name, OrchestratorSessionID: parent, Harness: domain.HarnessClaudeCode,
		Activity: domain.Activity{State: state, LastActivityAt: f.now}, FirstSignalAt: f.now, CreatedAt: f.now, UpdatedAt: f.now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if terminated {
		rec.IsTerminated = true
		if err := f.store.UpdateSession(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	return rec.ID
}

func (f deletionFixture) orchestrator(t *testing.T) domain.SessionID {
	return f.session(t, "Lead", domain.KindOrchestrator, "", domain.ActivityIdle, false)
}

func (f deletionFixture) worker(t *testing.T, name string, parent domain.SessionID, state domain.ActivityState) domain.SessionID {
	return f.session(t, name, domain.KindWorker, parent, state, false)
}

func (f deletionFixture) pr(t *testing.T, id domain.SessionID, number int, merged bool, target, head string) {
	t.Helper()
	pr := domain.PullRequest{
		URL: fmt.Sprintf("https://github.com/o/r/pull/%d", number), Number: number, SessionID: id,
		Merged: merged, TargetBranch: target, HeadSHA: head, UpdatedAt: f.now,
	}
	if err := f.store.WriteSCMObservation(context.Background(), pr, nil, nil, nil, nil, ports.ReviewWritePreserve); err != nil {
		t.Fatal(err)
	}
}

func ahead(branch, head string) sessionmanager.SessionWork {
	return sessionmanager.SessionWork{Branches: []sessionmanager.RepoBranch{{BranchWork: ports.BranchWork{Branch: branch, HeadSHA: head, Unintegrated: 1}}}}
}

func causes(check DeletionCheck) []string {
	out := []string{}
	for _, item := range check.Pending {
		out = append(out, item.Cause)
	}
	slices.Sort(out)
	return out
}

func keys(check DeletionCheck) []string {
	out := []string{}
	for _, item := range check.Pending {
		out = append(out, item.Key)
	}
	return out
}

func apiCode(err error) string {
	var apiErr *apierr.Error
	if errors.As(err, &apiErr) {
		return apiErr.Code
	}
	return ""
}

func TestCheckOrchestratorDeletionListsEachCause(t *testing.T) {
	for name, tc := range map[string]struct {
		arrange func(*testing.T, deletionFixture, domain.SessionID) []QueuedTask
		want    []string
		workers int
	}{
		"working": {want: []string{"working"}, workers: 1, arrange: func(t *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			f.worker(t, "w", o, domain.ActivityActive)
			return nil
		}},
		"waiting for an answer": {want: []string{"waiting"}, workers: 1, arrange: func(t *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			f.worker(t, "w", o, domain.ActivityWaitingInput)
			return nil
		}},
		"unmerged branch": {want: []string{"unmerged"}, workers: 1, arrange: func(t *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			f.commander.work[f.worker(t, "w", o, domain.ActivityIdle)] = ahead("feat", "tip")
			return nil
		}},
		"open pull request": {want: []string{"open_pr"}, workers: 1, arrange: func(t *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			f.pr(t, f.worker(t, "w", o, domain.ActivityIdle), 1, false, "main", "tip")
			return nil
		}},
		"merged into another branch": {want: []string{"unmerged"}, workers: 1, arrange: func(t *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			id := f.worker(t, "w", o, domain.ActivityIdle)
			f.commander.work[id] = ahead("feat", "tip")
			f.pr(t, id, 2, true, "feat/issue", "tip")
			return nil
		}},
		"merged into main, then more commits": {want: []string{"unmerged"}, workers: 1, arrange: func(t *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			id := f.worker(t, "w", o, domain.ActivityIdle)
			f.commander.work[id] = ahead("feat", "newer")
			f.pr(t, id, 3, true, "main", "tip")
			return nil
		}},
		"uncommitted changes of the orchestrator": {want: []string{"dirty"}, arrange: func(_ *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			f.commander.work[o] = sessionmanager.SessionWork{Dirty: true}
			return nil
		}},
		"queued tasks": {want: []string{"queued"}, arrange: func(*testing.T, deletionFixture, domain.SessionID) []QueuedTask {
			return []QueuedTask{{ID: 4, Label: "Fix it"}}
		}},
		"could not be checked": {want: []string{"unchecked"}, workers: 1, arrange: func(t *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			f.commander.workErr[f.worker(t, "w", o, domain.ActivityIdle)] = errors.New("offline")
			return nil
		}},
		"several at once": {want: []string{"dirty", "queued", "unmerged", "working"}, workers: 2, arrange: func(t *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			a := f.worker(t, "a", o, domain.ActivityActive)
			b := f.worker(t, "b", o, domain.ActivityIdle)
			f.commander.work[a] = sessionmanager.SessionWork{Dirty: true}
			f.commander.work[b] = ahead("feat", "tip")
			return []QueuedTask{{ID: 1, Label: "next"}}
		}},
		// Everything merged into main, or nothing ever changed.
		"nothing pending": {want: []string{}, workers: 2, arrange: func(t *testing.T, f deletionFixture, o domain.SessionID) []QueuedTask {
			merged := f.worker(t, "merged", o, domain.ActivityIdle)
			f.commander.work[merged] = ahead("feat", "tip")
			f.pr(t, merged, 4, true, "main", "tip")
			f.session(t, "archived", domain.KindWorker, o, domain.ActivityExited, true)
			// Another orchestrator's work and a task opened by hand are not its own.
			other := f.orchestrator(t)
			f.commander.work[f.worker(t, "theirs", other, domain.ActivityActive)] = ahead("x", "y")
			f.worker(t, "by hand", "", domain.ActivityActive)
			return nil
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newOrchestratorFixture(t)
			o := f.orchestrator(t)
			queued := tc.arrange(t, f, o)

			check, err := f.svc.CheckOrchestratorDeletion(context.Background(), o, queued)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(causes(check), tc.want) || check.Workers != tc.workers {
				t.Fatalf("check = %+v, want causes %v and %d workers", check, tc.want, tc.workers)
			}
		})
	}
}

func TestDeleteOrchestratorDeletesNothingUntilThePendingWorkIsAccepted(t *testing.T) {
	ctx := context.Background()
	f := newOrchestratorFixture(t)
	o := f.orchestrator(t)
	w := f.worker(t, "w", o, domain.ActivityActive)

	err := f.svc.DeleteOrchestrator(ctx, o, DeleteOrchestratorOptions{})
	if apiCode(err) != "ORCHESTRATOR_WORK_CHANGED" {
		t.Fatalf("err = %v, want ORCHESTRATOR_WORK_CHANGED", err)
	}
	for _, id := range []domain.SessionID{o, w} {
		if rec, found, _ := f.store.GetSession(ctx, id); !found || rec.IsTerminated {
			t.Fatalf("%s: found=%v terminated=%v; want untouched", id, found, rec.IsTerminated)
		}
	}
	if len(f.commander.killed) != 0 {
		t.Fatalf("stopped %v", f.commander.killed)
	}
}

// A worktree with changes is forced away only when the person confirmed losing
// that session's work.
func TestDeleteOrchestratorKeepsADirtyWorktreeNobodyConfirmed(t *testing.T) {
	ctx := context.Background()
	f := newOrchestratorFixture(t)
	o := f.orchestrator(t)
	dirty := f.worker(t, "dirty", o, domain.ActivityIdle)
	f.commander.work[dirty] = sessionmanager.SessionWork{Dirty: true}

	err := f.svc.DeleteOrchestrator(ctx, o, DeleteOrchestratorOptions{})
	if apiCode(err) != "ORCHESTRATOR_WORK_CHANGED" {
		t.Fatalf("err = %v, want ORCHESTRATOR_WORK_CHANGED", err)
	}
	if rec, found, _ := f.store.GetSession(ctx, dirty); !found || rec.IsTerminated {
		t.Fatalf("found=%v terminated=%v; want the worker untouched", found, rec.IsTerminated)
	}
	if len(f.commander.released) != 0 || len(f.commander.cleaned) != 0 {
		t.Fatalf("released = %v, cleaned = %v; want no folder touched", f.commander.released, f.commander.cleaned)
	}
}

func TestDeleteOrchestratorDeletesItsWorkersAndNobodyElses(t *testing.T) {
	ctx := context.Background()
	f := newOrchestratorFixture(t)
	o := f.orchestrator(t)
	working := f.worker(t, "working", o, domain.ActivityActive)
	idle := f.worker(t, "idle", o, domain.ActivityIdle)
	archived := f.session(t, "archived", domain.KindWorker, o, domain.ActivityExited, true)
	other := f.orchestrator(t)
	theirs := f.worker(t, "theirs", other, domain.ActivityActive)
	byHand := f.worker(t, "by hand", "", domain.ActivityActive)

	check, err := f.svc.CheckOrchestratorDeletion(ctx, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	stopped := 0
	err = f.svc.DeleteOrchestrator(ctx, o, DeleteOrchestratorOptions{Acknowledged: keys(check), Stopped: func() error {
		stopped++
		if !slices.Equal(f.commander.killed, []domain.SessionID{o}) {
			t.Fatalf("killed = %v before the queue was cancelled, want only the orchestrator", f.commander.killed)
		}
		return nil
	}})
	if err != nil {
		t.Fatalf("DeleteOrchestrator: %v", err)
	}
	if stopped != 1 {
		t.Fatalf("stopped = %d", stopped)
	}
	// Only the work the person accepted losing is forced.
	if !f.commander.released[working] || f.commander.released[idle] || f.commander.released[o] {
		t.Fatalf("released (forced) = %v", f.commander.released)
	}
	// A restarted daemon reads the same database.
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := sqlite.Open(f.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	for _, id := range []domain.SessionID{o, working, idle, archived} {
		if _, found, _ := reopened.GetSession(ctx, id); found {
			t.Fatalf("%s survived", id)
		}
	}
	for _, id := range []domain.SessionID{other, theirs, byHand} {
		if rec, found, _ := reopened.GetSession(ctx, id); !found || rec.IsTerminated {
			t.Fatalf("%s: found=%v terminated=%v; want still working", id, found, rec.IsTerminated)
		}
	}
}

func TestDeleteOrchestratorAsksAgainAboutWorkThatAppearedAfterConfirming(t *testing.T) {
	for name, tc := range map[string]struct {
		state   domain.ActivityState
		wantErr bool
	}{
		// Nothing was said about an idle worker's folder.
		"an idle worker writes":   {state: domain.ActivityIdle, wantErr: true},
		"a working worker writes": {state: domain.ActivityActive},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f := newOrchestratorFixture(t)
			o := f.orchestrator(t)
			w := f.worker(t, "w", o, tc.state)
			check, err := f.svc.CheckOrchestratorDeletion(ctx, o, nil)
			if err != nil {
				t.Fatal(err)
			}
			f.commander.onKill = func(id domain.SessionID) {
				if id == w {
					f.commander.work[w] = sessionmanager.SessionWork{Dirty: true}
				}
			}

			err = f.svc.DeleteOrchestrator(ctx, o, DeleteOrchestratorOptions{Acknowledged: keys(check)})
			_, found, _ := f.store.GetSession(ctx, w)
			if tc.wantErr {
				if apiCode(err) != "ORCHESTRATOR_WORK_CHANGED" || !found {
					t.Fatalf("err = %v, worker found = %v; want it asked again and kept", err, found)
				}
				return
			}
			if err != nil || found {
				t.Fatalf("err = %v, worker found = %v; want deleted", err, found)
			}
		})
	}
}

func TestDeleteOrchestratorCanBeRetriedAfterAnyStepFails(t *testing.T) {
	boom := errors.New("boom")
	type run struct {
		c    *orchestratorCommander
		opts *DeleteOrchestratorOptions
		o, w domain.SessionID
	}
	for name, fail := range map[string]func(run, error){
		"stopping it":       func(r run, err error) { r.c.killErr[r.o] = err },
		"cancelling queue":  func(r run, err error) { r.opts.Stopped = func() error { return err } },
		"stopping a worker": func(r run, err error) { r.c.killErr[r.w] = err },
		"releasing disk":    func(r run, err error) { r.c.release = err },
		"deleting a record": func(r run, err error) { r.c.delete = err },
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f := newOrchestratorFixture(t)
			o := f.orchestrator(t)
			r := run{c: f.commander, opts: &DeleteOrchestratorOptions{}, o: o, w: f.worker(t, "w", o, domain.ActivityIdle)}
			fail(r, boom)

			if err := f.svc.DeleteOrchestrator(ctx, o, *r.opts); err == nil {
				t.Fatal("DeleteOrchestrator succeeded")
			}
			if _, found, _ := f.store.GetSession(ctx, o); !found {
				t.Fatal("the orchestrator is gone, so it cannot be retried")
			}

			fail(r, nil)
			if err := f.svc.DeleteOrchestrator(ctx, o, *r.opts); err != nil {
				t.Fatalf("retry: %v", err)
			}
			for _, id := range []domain.SessionID{o, r.w} {
				if _, found, _ := f.store.GetSession(ctx, id); found {
					t.Fatalf("%s survived the retry", id)
				}
			}
		})
	}
}

func TestDeleteOrchestratorRefusesAWorker(t *testing.T) {
	ctx := context.Background()
	f := newOrchestratorFixture(t)
	id := f.worker(t, "w", "", domain.ActivityActive)

	if err := f.svc.DeleteOrchestrator(ctx, id, DeleteOrchestratorOptions{}); apiCode(err) != "SESSION_NOT_ORCHESTRATOR" {
		t.Fatalf("err = %v, want SESSION_NOT_ORCHESTRATOR", err)
	}
	if len(f.commander.killed) != 0 {
		t.Fatalf("killed a worker: %v", f.commander.killed)
	}
}

func TestCheckOrchestratorDeletionGivesTheInspectionEveryMergedHead(t *testing.T) {
	f := newOrchestratorFixture(t)
	o := f.orchestrator(t)
	f.pr(t, f.worker(t, "w", o, domain.ActivityIdle), 1, true, "main", "squashed")
	f.pr(t, f.worker(t, "x", o, domain.ActivityIdle), 2, true, "feat/issue", "not-in-main")

	if _, err := f.svc.CheckOrchestratorDeletion(context.Background(), o, nil); err != nil {
		t.Fatal(err)
	}
	// The last inspected session is not the one that owns the merged pull request.
	if !slices.Equal(f.commander.merged, []string{"squashed"}) {
		t.Fatalf("merged heads = %v, want the one taken into main", f.commander.merged)
	}
}

func TestDeleteOrchestratorReclaimsItsBuildCacheOnceNothingOfItRuns(t *testing.T) {
	f := newOrchestratorFixture(t)
	lead := f.orchestrator(t)
	worker := f.worker(t, "Worker", lead, domain.ActivityIdle)

	if err := f.svc.DeleteOrchestrator(context.Background(), lead, DeleteOrchestratorOptions{}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"kill:" + string(lead), "kill:" + string(worker), "delete:" + string(worker),
		"reclaim:" + string(lead), "delete:" + string(lead),
	}
	if !slices.Equal(f.commander.events, want) {
		t.Fatalf("events = %v, want %v", f.commander.events, want)
	}
}

func TestArchivingReclaimsTheBuildCacheOfAnOrchestratorOnly(t *testing.T) {
	f := newOrchestratorFixture(t)
	lead := f.orchestrator(t)
	worker := f.worker(t, "Worker", lead, domain.ActivityIdle)

	for _, id := range []domain.SessionID{worker, lead} {
		if _, err := f.svc.Kill(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"kill:" + string(worker), "kill:" + string(lead), "reclaim:" + string(lead)}
	if !slices.Equal(f.commander.events, want) {
		t.Fatalf("events = %v, want %v", f.commander.events, want)
	}
}

// branchRecorder notes when the branches were settled and deleted, and what had
// already happened to the folders and records by then.
type branchRecorder struct {
	f         deletionFixture
	planned   []domain.SessionID // orchestrator, then its workers
	runs      int
	cleanedAt int // folders released when the branches were deleted
	kept      []domain.KeptBranch
	unmerged  []domain.UnmergedBranch
}

func (b *branchRecorder) PlanDiscard(_ context.Context, orchestrator domain.SessionRecord, workers []domain.SessionRecord, _ []string) (domain.BranchDiscardPlan, error) {
	b.planned = []domain.SessionID{orchestrator.ID}
	for _, worker := range workers {
		b.planned = append(b.planned, worker.ID)
	}
	return domain.BranchDiscardPlan{Unmerged: b.unmerged, Run: func(ctx context.Context) []domain.KeptBranch {
		b.runs++
		b.cleanedAt = len(b.f.commander.cleaned)
		for _, id := range b.planned {
			if _, found, _ := b.f.store.GetSession(ctx, id); !found {
				panic("the records that prove the branches are gone")
			}
		}
		return b.kept
	}}, nil
}

func withBranches(f *deletionFixture) *branchRecorder {
	recorder := &branchRecorder{}
	f.svc = NewWithDeps(Deps{Manager: f.commander, Store: f.store, DataDir: f.dataDir,
		ArtifactDeleter: dirEmptier{dataDir: f.dataDir}, Branches: recorder})
	recorder.f = *f
	return recorder
}

func TestDeleteOrchestratorDeletesBranchesOnlyOnceConfirmed(t *testing.T) {
	f := newOrchestratorFixture(t)
	branches := withBranches(&f)
	orch := f.orchestrator(t)
	worker := f.worker(t, "Part", orch, domain.ActivityIdle)
	f.commander.work[worker] = ahead("orchestrator/x/root", "abc")

	// Looking at the alert, and cancelling it, deletes nothing.
	check, err := f.svc.CheckOrchestratorDeletion(context.Background(), orch, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteOrchestrator(context.Background(), orch, DeleteOrchestratorOptions{}); err == nil {
		t.Fatal("unconfirmed work was deleted")
	}
	if branches.runs != 0 {
		t.Fatalf("branches were touched without confirmation: %+v", branches)
	}

	branches.kept = []domain.KeptBranch{{Branch: "feat/x", Remote: true, Reason: domain.KeptUnreachable}}
	var reported []domain.KeptBranch
	err = f.svc.DeleteOrchestrator(context.Background(), orch, DeleteOrchestratorOptions{
		Acknowledged: []string{check.Pending[0].Key},
		BranchesKept: func(kept []domain.KeptBranch) { reported = kept },
	})

	// A branch that stays does not stop the deletion, and is reported.
	if err != nil || !slices.Equal(branches.planned, []domain.SessionID{orch, worker}) || branches.runs != 1 {
		t.Fatalf("err = %v, planned = %v, runs = %d", err, branches.planned, branches.runs)
	}
	if branches.cleanedAt != 2 {
		t.Fatalf("folders released before the branches = %d, want 2", branches.cleanedAt)
	}
	if !slices.Equal(reported, branches.kept) {
		t.Fatalf("reported = %+v", reported)
	}
	if _, found, _ := f.store.GetSession(context.Background(), orch); found {
		t.Fatal("the orchestrator is still there")
	}
}

func TestCheckOrchestratorDeletionListsTheBranchesTheDeletionWouldTake(t *testing.T) {
	f := newOrchestratorFixture(t)
	branches := withBranches(&f)
	orch := f.orchestrator(t)
	worker := f.worker(t, "Part", orch, domain.ActivityIdle)
	// The worker's open branch is already listed; origin's copy of it differs.
	f.commander.work[worker] = ahead("feat/open", "aaa")
	branches.unmerged = []domain.UnmergedBranch{
		{Branch: "feat/open", HeadSHA: "aaa", SessionID: worker},
		{Branch: "feat/open", HeadSHA: "bbb", SessionID: worker},
		{Branch: "feat/issue", HeadSHA: "ccc", SessionID: orch},
	}

	check, err := f.svc.CheckOrchestratorDeletion(context.Background(), orch, nil)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, item := range check.Pending {
		keys = append(keys, item.Key)
	}
	want := []string{
		fmt.Sprintf("unmerged:%s:feat/open:aaa,bbb", worker),
		fmt.Sprintf("unmerged:%s:feat/issue:ccc", orch),
	}
	if !slices.Equal(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}

	// A branch that was not on the list asks again.
	err = f.svc.DeleteOrchestrator(context.Background(), orch, DeleteOrchestratorOptions{Acknowledged: keys[:1]})
	if !errors.Is(err, errOrchestratorWorkChanged) || branches.runs != 0 {
		t.Fatalf("err = %v, runs = %d", err, branches.runs)
	}
}

func TestDeleteOrchestratorReclaimsItsBuildCacheWhenABranchStays(t *testing.T) {
	f := newOrchestratorFixture(t)
	branches := withBranches(&f)
	lead := f.orchestrator(t)
	branches.kept = []domain.KeptBranch{{Branch: "feat/x", Reason: domain.KeptUnreachable}}

	if err := f.svc.DeleteOrchestrator(context.Background(), lead, DeleteOrchestratorOptions{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"kill:" + string(lead), "reclaim:" + string(lead), "delete:" + string(lead)}
	if !slices.Equal(f.commander.events, want) {
		t.Fatalf("events = %v, want %v", f.commander.events, want)
	}
}

func TestRetriedDeleteOrchestratorReclaimsItsBuildCacheOnce(t *testing.T) {
	f := newOrchestratorFixture(t)
	withBranches(&f)
	lead := f.orchestrator(t)
	worker := f.worker(t, "Worker", lead, domain.ActivityIdle)
	f.commander.release = errors.New("disk busy")
	if err := f.svc.DeleteOrchestrator(context.Background(), lead, DeleteOrchestratorOptions{}); err == nil {
		t.Fatal("want the release failure")
	}
	if slices.Contains(f.commander.events, "reclaim:"+string(lead)) {
		t.Fatalf("reclaimed by a deletion that stopped early: %v", f.commander.events)
	}

	f.commander.release, f.commander.events = nil, nil
	if err := f.svc.DeleteOrchestrator(context.Background(), lead, DeleteOrchestratorOptions{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"delete:" + string(worker), "reclaim:" + string(lead), "delete:" + string(lead)}
	if !slices.Equal(f.commander.events, want) {
		t.Fatalf("events = %v, want %v", f.commander.events, want)
	}
}
