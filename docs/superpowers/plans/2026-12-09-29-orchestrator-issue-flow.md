# Orchestrator Issue Flow Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The orchestrator works every executable request as a parent GitHub issue with one sub-issue per worker, on an issue branch with a draft final PR; the daemon (not the prompt) guarantees sub-PRs only merge into issue branches, with a merge commit, under strict conditions, and that the default branch is synced by merge only.

**Architecture:** Judgment (when to open issues, bug classification, splitting, dependencies, closing) lives in `orchestratorSystemPrompt`, using `gh` for issue/sub-issue/branch/draft-PR creation (no new creation commands). Safety lives in the daemon: a new guarded `MergeSubPR` action and a hard "orchestrator never merges into the default branch" guard in `service/pr.ActionService`, plus a `SyncBranch` action (provider "update branch", merge only). Both are exposed as thin CLI commands (`delegient pr merge-sub`, `delegient pr sync`) over new HTTP routes.

**Tech Stack:** Go (Cobra CLI, chi controllers, `service/pr`, GitHub adapter `adapters/scm/github`), generated OpenAPI (`npm run api`), Go table tests with fakes.

**Spec:** GitHub issue #29 (this plan) and parent #19, "Comportamiento esperado" points 1-13 (no UI). Interfaces from #30 (auto-merge setting), #31 (reviewer rules), #32 (plan data) and #14 (worker limit) are assumed, see "Assumed interfaces" below.

## Global Constraints

- Work on branch `feat/29-orchestrator-issue-flow`, created from `feat/19-orchestrator-workflow`. The PR targets `feat/19-orchestrator-workflow`, NOT `main`.
- Commits and branch names in English, conventional commits. NEVER add any AI attribution (no `Co-Authored-By`, no "Generated with ..." in commits, PRs, issues, sub-issues or branches; #12). This overrides any default attribution footer.
- The orchestrator must never merge into the default branch; the daemon enforces it even if the prompt fails.
- Sub-PRs merge into the issue branch with a merge commit (`ports.SCMMergeMerge`), never squash/rebase, and only if CI actually ran and passed, the reviewer approved and there are no conflicts. If no check ran, do not auto-merge and tell the person.
- Sync with the default branch: merge, never rebase. Default-branch movement alone does not force a sync.
- AGENTS.md hard rules: all app state under `~/.delegient` only; CLI is a thin client over daemon HTTP (no SQLite/adapters from CLI); CLI misuse returns `usageError` (exit 2); `context.Context` first arg for I/O; no network in tests (fakes/`httptest`); do not hand-edit `storage/sqlite/gen/*` or `openapi.yaml`/`frontend/src/api/schema.ts`.
- API contract changes: edit `backend/internal/httpd/controllers/dto.go` and `backend/internal/httpd/apispec/specgen/build.go` (add `schemaNames` entries), then run `npm run api`.
- Verification: `cd backend && go test ./...`, `npm run lint` from repo root.
- Visible UI text must go through the i18n system (#11, `frontend/src/renderer/i18n/*.json`, `t()`). This plan adds no UI; agent-facing prompt text and CLI/API error text are not UI strings. If a task ends up adding a notification or UI string, add keys to all ten locale files.
- Scope: #29 only. Auto-merge setting is #30; worker limit is #14; reviewer rule checklist is #31; plan/tracking persistence is #32; Workflow view is #33/#34.

## Assumed interfaces (reconcile before merging)

| From | Assumed | Used by |
|---|---|---|
| #30 | `domain.ProjectConfig.AutoMergeSubPRs *bool` (`json:"autoMergeSubPrs,omitempty"`), nil means true. Resolver method `func (c ProjectConfig) AutoMergeSubPRsEnabled() bool`. | Task 3 |
| #30 | With the setting on, `autoReview` is mandatory for orchestrator sub-PRs, so a verdict exists. | Task 3 |
| #31 | Reviewer verdict stays the existing `domain.ReviewVerdict` (`contract.AOReviewVerdict`); a failed rule yields a non-approved verdict. No interface change needed here. | Task 3 |
| #32 | Not required. This plan keeps no plan state in SQLite; it identifies issue branches structurally (a PR whose target is not the default branch and whose source is not the default branch). | Task 2/3 |
| #14 | Not required. Dependent sub-issues are started by the orchestrator only after the dependency PR is merged (prompt rule). Queue/limit is #14. | Task 6 |

If #30 lands with a different name, only `SubPRProject.AutoMerge` mapping in the daemon wiring (Task 2) changes.

## Coordinator decisions (binding, from the person on 2026-12-09)

- **Add Task 8: close and reopen Delegient** (issue #19 points 14-17, #29 scope):
  - Before "Quit Delegient Completely" (`desktopQuit.quitCompletely` in `frontend/src/main.ts`, tray and menu paths), if any worker of an orchestrator plan is working, show a confirmation: «Hay N workers trabajando en el #N; si sales se detendrán» with Cancel. Text through i18n (es and en). System shutdown (`powerMonitor` "shutdown") cannot prompt: no dialog there.
  - On reopen, the orchestrator resumes the plan where it was: workers stopped by the quit are resumed (reuse the existing session restore/resume path) and the orchestrator is told which ones were resumed.
  - Tests: a unit test for the "workers working" count used by the dialog, and a daemon/service test that stopped plan workers are resumed on startup.

## Review Focus

1. PR targeting the default branch under `auto` default-branch config (`DefaultBranch == "auto"`): the guard must compare against the resolved git default, not the literal string.
2. Head advances between check and merge: merge uses the `ExpectedHeadSHA` compare-and-swap; stale verdict (approval on an older head) must not count.
3. CI state `pending`/`unknown`, empty rollup, or only a skipped/cancelled check: not "ran and passed"; empty rollup maps to `ErrSubPRNoChecks` only when the provider confirms nothing is checking (reuse `noChecksSettled`), otherwise "not ready".
4. Orchestrator in manual mode (`AutoMerge=false`) or `Repo == ""` (no GitHub): `merge-sub` refuses; prompt switches to no-issue behavior and tells the person once.
5. Sync requested while an open non-draft sub-PR targets the issue branch: refuse (they merge first).

## File Structure

- Create `backend/internal/domain/issueflow.go` (+ `_test.go`): pure helpers `IssueBranchName`, `ClosesLine`.
- Modify `backend/internal/service/pr/action_service.go`: deps for caller/project/verdict lookup; orchestrator default-branch guard in `Merge`; new `MergeSubPR`, `SyncBranch`.
- Create `backend/internal/service/pr/subpr.go` (+ `subpr_test.go`): `MergeSubPR`, `SyncBranch`, guard helpers, request/result types, errors (keeps `action_service.go` from growing).
- Modify `backend/internal/service/pr/actions.go`: add the two methods to `ActionManager`.
- Modify `backend/internal/service/pr/errors.go`: new sentinels.
- Modify `backend/internal/ports/scm_actions.go`: `SCMBranchUpdater`.
- Modify `backend/internal/adapters/scm/github/` : new `update_branch.go` (+ test); `adapters/scm/multi/merger.go` or `provider.go` delegation.
- Modify `backend/internal/httpd/controllers/prs.go`, `dto.go`, `apispec/specgen/build.go`; regenerated `openapi.yaml`, `frontend/src/api/schema.ts`.
- Modify `backend/internal/daemon/daemon.go` (~line 1230): wire new deps.
- Modify `backend/internal/cli/pr.go` (+ `pr_test.go`): `merge-sub`, `sync`.
- Modify `backend/internal/session_manager/prompt.go` (+ `prompt_test.go`): issue-flow section, no-GitHub variant, base-branch worker text.
- Modify `docs/cli/README.md`, `docs/architecture.md` (short).

---

### Task 1: Pure issue-flow helpers

**Files:**
- Create: `backend/internal/domain/issueflow.go`
- Test: `backend/internal/domain/issueflow_test.go`

**Interfaces:**
- Produces: `func IssueBranchName(kind string, number int, title string) string`; `func ClosesLine(parent int, subs []int) string`.

- [ ] **Step 1: Write the failing tests**

```go
func TestIssueBranchName(t *testing.T) {
	cases := []struct{ kind string; n int; title, want string }{
		{"feat", 40, "Login social", "feat/40-login-social"},
		{"fix", 41, "Token caducado!", "fix/41-token-caducado"},
		{"feature", 7, "A  B", "feat/7-a-b"},          // feature/bug aliases
		{"bug", 9, "Crash", "fix/9-crash"},
		{"", 5, "Misc", "chore/5-misc"},               // unknown kind
		{"feat", 3, "Ñandú rápido", "feat/3-nandu-rapido"}, // accents folded
		{"feat", 8, strings.Repeat("x", 200), ""},     // want: len(result) <= 60, assert prefix "feat/8-" and length
	}
	// assert equality, and for the long case assert HasPrefix "feat/8-" and len <= 60
}

func TestClosesLine(t *testing.T) {
	require.Equal(t, "Closes #19, #29, #30", ClosesLine(19, []int{30, 29}))   // parent first, subs sorted, deduped
	require.Equal(t, "Closes #19", ClosesLine(19, nil))
	require.Equal(t, "Closes #19, #29", ClosesLine(19, []int{29, 29, 19}))     // parent not repeated
}
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/domain -run 'TestIssueBranchName|TestClosesLine' -v`
Expected: FAIL (`undefined: IssueBranchName`).

- [ ] **Step 3: Implement both functions in `issueflow.go`.** Kind map: `feat|feature -> feat`, `fix|bug -> fix`, `refactor|docs|chore|test -> same`, anything else `chore`. Slug: lowercase, fold accents (`golang.org/x/text/unicode/norm` if already a dependency, otherwise a small rune map), non-alphanumerics to single `-`, trimmed, capped so the whole branch is at most 60 chars. No AI/attribution text anywhere.

- [ ] **Step 4: Run to verify pass**

Run: `cd backend && go test ./internal/domain -run 'TestIssueBranchName|TestClosesLine' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/domain/issueflow.go backend/internal/domain/issueflow_test.go
git commit -m "feat: add issue branch naming and closing-line helpers"
```

---

### Task 2: Daemon guard, the orchestrator never merges into the default branch

**Files:**
- Modify: `backend/internal/service/pr/action_service.go` (deps struct ~L88-125, `Merge` ~L214)
- Modify: `backend/internal/service/pr/errors.go`
- Modify: `backend/internal/httpd/controllers/prs.go` (`writePRError` mapping)
- Modify: `backend/internal/daemon/daemon.go` (~L1230 `ActionDeps`)
- Test: `backend/internal/service/pr/subpr_test.go` (new file, reuse the fakes in `action_service_test.go`: `fakeActionStore`, `fakeSCMAction`, `fakeHeadChecks`)

**Interfaces:**
- Produces (in package `pr`):

```go
// CallerResolver says whether a calling session is an orchestrator, and for which project.
type CallerResolver interface {
	OrchestratorProject(ctx context.Context, sessionID string) (projectID string, ok bool, err error)
}
// SubPRProject is what the guard needs to know about the project that owns a PR.
type SubPRProject struct {
	ProjectID     string
	DefaultBranch string // resolved git default, never "auto"
	AutoMerge     bool   // ProjectConfig.AutoMergeSubPRs (assumption from #30), default true
	HasRepo       bool
}
type ProjectLookup interface {
	ProjectForPR(ctx context.Context, prURL string) (SubPRProject, error)
}
var ErrPRDefaultBranchForbidden = errors.New("pr: orchestrators never merge into the default branch")
```
- `ActionDeps` gains `Callers CallerResolver` and `Projects ProjectLookup` (both optional; nil disables the guard only in tests that do not exercise it, but the daemon always wires them).
- Consumes: `caller.From(ctx)` from `internal/caller`.

- [ ] **Step 1: Write the failing tests** in `subpr_test.go`

```go
func TestMerge_OrchestratorCallerCannotMergeIntoDefaultBranch(t *testing.T) {
	// tracked PR TargetBranch "main", project default "main", caller session is an orchestrator.
	// err must wrap ErrPRDefaultBranchForbidden; the fake merger must record zero calls.
}
func TestMerge_OrchestratorCallerCannotMergeIntoDefaultBranch_WhenConfigIsAuto(t *testing.T) {
	// ProjectLookup returns DefaultBranch "main" resolved from "auto"; PR target "main" -> forbidden.
}
func TestMerge_HumanOrWorkerCallerStillMergesIntoDefaultBranch(t *testing.T) {
	// caller "" (desktop) and caller = a worker session -> existing behavior, merger called once.
}
func TestMerge_OrchestratorCallerMayMergeIntoNonDefaultBranchViaMerge(t *testing.T) {
	// orchestrator, target "feat/19-x" -> allowed (still passes readyToMerge); asserts merger called.
}
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/service/pr -run 'TestMerge_Orchestrator|TestMerge_Human' -v`
Expected: FAIL (`undefined: ErrPRDefaultBranchForbidden` / unknown deps fields).

- [ ] **Step 3: Implement.** In `Merge`, right after the tracked PR is loaded and before any provider call, call `s.guardOrchestratorTarget(ctx, tracked)`: if `Callers` resolves `caller.From(ctx)` to an orchestrator and `Projects.ProjectForPR` reports `tracked.TargetBranch == DefaultBranch` (case-sensitive, trimmed) return `ErrPRDefaultBranchForbidden`; if the project lookup fails for an orchestrator caller, fail closed (return the lookup error wrapped). Apply the same helper in `MergeStack` and `enqueue` entry (an orchestrator must not merge-queue into the default branch either). Map the sentinel in `writePRError` to HTTP 403, code `ORCHESTRATOR_DEFAULT_BRANCH_FORBIDDEN`. In `daemon.go` build `Callers` from the session store (kind == `domain.KindOrchestrator`) and `Projects` from the project service plus `gitdefault` for `auto`.

- [ ] **Step 4: Run to verify pass**

Run: `cd backend && go test ./internal/service/pr ./internal/httpd/controllers ./internal/daemon -v 2>&1 | tail -20`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/service/pr backend/internal/httpd/controllers/prs.go backend/internal/daemon/daemon.go
git commit -m "feat: block orchestrator merges into the default branch in the daemon"
```

---

### Task 3: Guarded sub-PR merge (`MergeSubPR`)

**Files:**
- Create: `backend/internal/service/pr/subpr.go`
- Modify: `backend/internal/service/pr/actions.go` (`ActionManager`), `errors.go`, `action_service.go` (deps: `Verdicts ReviewVerdictReader`)
- Test: `backend/internal/service/pr/subpr_test.go`

**Interfaces:**
- Consumes: `CallerResolver`, `ProjectLookup`, `SubPRProject` (Task 2); existing `fetchMergeReadiness`, `noChecksSettled`, `hasNoChecks`, `s.merger`, `s.recordMerge`.
- Produces:

```go
type ReviewVerdictReader interface {
	// ApprovedAtHead reports whether the latest AO review run on the PR approved exactly headSHA.
	ApprovedAtHead(ctx context.Context, prURL, headSHA string) (bool, error)
}
type SubPRMergeRequest struct {
	PRID, PRURL, ExpectedHeadSHA string
}
// MergeSubPR returns MergeResult (Method is always "merge").
func (s *ActionService) MergeSubPR(ctx context.Context, request SubPRMergeRequest) (MergeResult, error)
var (
	ErrSubPRNotOrchestrator = errors.New("pr: only an orchestrator session may merge a sub-PR")
	ErrSubPRAutoMergeOff    = errors.New("pr: automatic sub-PR merge is off for this project")
	ErrSubPRNoChecks        = errors.New("pr: no check ran on this sub-PR; a person must merge it")
	ErrSubPRNotReady        = errors.New("pr: sub-PR needs CI passed, reviewer approval and no conflicts")
	ErrSubPRBaseNotIssueBranch = errors.New("pr: target is not an issue branch")
)
```
- `ActionManager` gains `MergeSubPR`. Add `ReviewVerdictReader` adapter in `daemon.go` over the existing review store.

- [ ] **Step 1: Write the failing tests** (table over fakes; each asserts the merger call count and the `SCMMergeRequest.Method`)

```go
func TestMergeSubPR_MergesWithMergeCommitWhenAllConditionsHold(t *testing.T)
//  orchestrator caller; target "feat/19-x" (!= default "main"); CI passing at head; verdict approved at head; mergeable
//  -> merger called once with Method == ports.SCMMergeMerge and ExpectedHeadSHA == request head; result.Method == "merge"
func TestMergeSubPR_RejectsNonOrchestratorCaller(t *testing.T)            // caller "" and a worker -> ErrSubPRNotOrchestrator
func TestMergeSubPR_RejectsDefaultBranchTarget(t *testing.T)              // target "main" -> ErrPRDefaultBranchForbidden, no merge
func TestMergeSubPR_RejectsWhenAutoMergeOff(t *testing.T)                 // AutoMerge=false -> ErrSubPRAutoMergeOff
func TestMergeSubPR_NoChecksRanReturnsErrSubPRNoChecksAndNeverMerges(t *testing.T)
//  empty rollup + fakeHeadChecks{Started:0,Statuses:0,Since: old} -> ErrSubPRNoChecks
func TestMergeSubPR_EmptyRollupStillSettlingIsNotReady(t *testing.T)      // Since = now -> ErrSubPRNotReady (not NoChecks)
func TestMergeSubPR_CIFailingOrPendingNotReady(t *testing.T)              // failing, pending, unknown-with-checks -> ErrSubPRNotReady
func TestMergeSubPR_UnapprovedOrStaleApprovalNotReady(t *testing.T)       // ApprovedAtHead false (approval was for older head)
func TestMergeSubPR_ConflictingNotReady(t *testing.T)                     // Mergeability conflicting
func TestMergeSubPR_HeadChangedBetweenReadAndMerge(t *testing.T)          // fresh head != expected -> ErrPRHeadChanged
func TestMergeSubPR_RequiresRepo(t *testing.T)                            // HasRepo=false -> ErrPRPreconditions
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/service/pr -run TestMergeSubPR -v`
Expected: FAIL (`undefined: MergeSubPR`).

- [ ] **Step 3: Implement `MergeSubPR` in `subpr.go`.** Order: validate ids/SHA (reuse `parsePRNumber`, `gitSHAPattern`) -> caller must be an orchestrator of the PR's project -> load tracked PR (draft/merged/closed -> `ErrPRNotMergeable`) -> project lookup; `HasRepo` and `AutoMerge` checks -> target must differ from default (`ErrPRDefaultBranchForbidden`) and source must differ from default (`ErrSubPRBaseNotIssueBranch` if the PR is a plain default-to-default shape) -> `fetchMergeReadiness`; head must equal expected -> no-checks branch: `hasNoChecks(fresh.CI) && s.noChecksSettled(...)` returns `ErrSubPRNoChecks` -> otherwise require CI `CIPassing` (strict, no `AllowNoChecks`), `ApprovedAtHead`, `Mergeable`, no unresolved human comments (reuse `readyToMerge` for the CI/mergeability/comments part) else `ErrSubPRNotReady` -> call `s.merger.MergePullRequest` with `Method: ports.SCMMergeMerge` (never squash, no queue path: if `MergeQueueRequired`, return `ErrSubPRNotReady`) -> `recordMerge`. Reuse the provider-error mapping from `Merge` (extract a small shared `mapMergeError` rather than copying).

- [ ] **Step 4: Run to verify pass**

Run: `cd backend && go test ./internal/service/pr -v 2>&1 | tail -20`
Expected: PASS, including pre-existing `TestActionServiceMerge_*`.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/service/pr backend/internal/daemon/daemon.go
git commit -m "feat: add guarded sub-PR merge into issue branches"
```

---

### Task 4: HTTP route, API contract and CLI `delegient pr merge-sub`

**Files:**
- Modify: `backend/internal/httpd/controllers/prs.go` (route `r.Post("/prs/{id}/merge-sub", c.mergeSub)`, `writePRError` codes), `dto.go`, `apispec/specgen/build.go`
- Modify: `backend/internal/cli/pr.go`; Test: `backend/internal/cli/pr_test.go`, `backend/internal/httpd/controllers/prs_state_comments_test.go`

**Interfaces:**
- Consumes: `ActionManager.MergeSubPR` (Task 3).
- Produces: `POST /api/v1/prs/{id}/merge-sub`, body `MergeSubPRRequest{PRURL string "prUrl"; ExpectedHeadSHA string "expectedHeadSha"}`, response `MergePRResponse` (reused). Error codes: `ORCHESTRATOR_DEFAULT_BRANCH_FORBIDDEN` (403), `SUB_PR_NOT_ORCHESTRATOR` (403), `SUB_PR_AUTO_MERGE_OFF` (409), `SUB_PR_NO_CHECKS` (409), `SUB_PR_NOT_READY` (409). CLI: `delegient pr merge-sub <pr-number> --url <pr-url> --expected-head-sha <sha>`.

- [ ] **Step 1: Write the failing tests**

```go
// controllers: TestPRsMergeSub_MapsSentinelsToCodes -> table of the five sentinels to status+code above;
//              TestPRsMergeSub_RequiresURLAndHead -> 400 INVALID_PR.
// cli: TestPRMergeSubPostsToMergeSubRoute  (httptest server asserts path "/api/v1/prs/12/merge-sub", body, and the X-AO-Caller-Session header comes from DELEGIENT_SESSION_ID)
//      TestPRMergeSubRequiresURLAndHead    (usageError, exit 2)
//      TestPRMergeSubSurfacesNoChecksEnvelope (stderr contains code SUB_PR_NO_CHECKS and request id)
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/httpd/controllers ./internal/cli -run 'MergeSub' -v`
Expected: FAIL.

- [ ] **Step 3: Implement the controller (mirror `merge`), the CLI command (mirror `newPRMergeCommand`, register in `newPRCommand`), DTO and `schemaNames`; then `npm run api`.**

- [ ] **Step 4: Run to verify pass**

Run: `npm run api && cd backend && go test ./internal/httpd/... ./internal/cli/... -v 2>&1 | tail -20`
Expected: PASS; `git status` shows only intended regenerated `openapi.yaml` and `frontend/src/api/schema.ts` changes.

- [ ] **Step 5: Commit**

```bash
git add backend frontend/src/api/schema.ts
git commit -m "feat: expose sub-PR merge through the API and CLI"
```

---

### Task 5: Sync the issue branch with the default branch (merge only)

**Files:**
- Modify: `backend/internal/ports/scm_actions.go` (`SCMBranchUpdater`)
- Create: `backend/internal/adapters/scm/github/update_branch.go`, `update_branch_test.go`
- Modify: `backend/internal/adapters/scm/multi/provider.go` (delegate like `HeadChecks`), `backend/internal/service/pr/subpr.go` (`SyncBranch`), `actions.go`, `errors.go`, controllers `prs.go`/`dto.go`/`build.go`, `cli/pr.go`, `daemon.go`
- Test: `adapters/scm/github/update_branch_test.go`, `service/pr/subpr_test.go`, `cli/pr_test.go`, controllers test

**Interfaces:**
- Produces:

```go
type SCMBranchUpdateRequest struct {
	PR              SCMPRRef
	ExpectedHeadSHA string
}
type SCMBranchUpdater interface {
	// UpdatePullRequestBranch merges the PR's base branch into its head branch.
	// It never rebases. A conflict returns ErrSCMNotMergeable.
	UpdatePullRequestBranch(ctx context.Context, request SCMBranchUpdateRequest) error
}
type SyncBranchRequest struct{ PRID, PRURL, ExpectedHeadSHA string }
func (s *ActionService) SyncBranch(ctx context.Context, request SyncBranchRequest) error
var (
	ErrSyncConflicts       = errors.New("pr: syncing with the default branch hit conflicts; a sync worker must resolve them")
	ErrSyncSubPRsPending   = errors.New("pr: open sub-PRs target the issue branch; merge them first")
	ErrSyncNotFinalPR      = errors.New("pr: only a PR whose target is the default branch can be synced")
)
```
- Route `POST /api/v1/prs/{id}/sync` (body `{prUrl, expectedHeadSha}`); CLI `delegient pr sync <pr-number> --url --expected-head-sha`. Pinned to the FINAL PR (issue branch to default): `SyncBranch` requires the tracked PR's target == project default. Codes: `SYNC_CONFLICTS` (409), `SYNC_SUBPRS_PENDING` (409), `SYNC_NOT_FINAL_PR` (400).

- [ ] **Step 1: Write the failing tests**

```go
// github adapter (httptest): TestUpdatePullRequestBranch_UsesMergeEndpointAndSHA
//   PUT /repos/o/r/pulls/5/update-branch with {"expected_head_sha": "<sha>"}; asserts there is no "rebase" anywhere in the request;
//   TestUpdatePullRequestBranch_422MapsToNotMergeable (conflicts), 202 is success.
// service: TestSyncBranch_MergesDefaultIntoIssueBranch
//   TestSyncBranch_ConflictReturnsErrSyncConflicts
//   TestSyncBranch_RefusesWhileReadySubPRsTarget the issue branch   (store lists open non-draft PRs whose TargetBranch == tracked.SourceBranch)
//   TestSyncBranch_RefusesPRThatIsNotTheFinalPR
//   TestSyncBranch_RequiresOrchestratorCaller
// cli: TestPRSyncPostsToSyncRoute, TestPRSyncRequiresURLAndHead.
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/adapters/scm/github ./internal/service/pr ./internal/cli -run 'UpdatePullRequestBranch|SyncBranch|PRSync' -v`
Expected: FAIL.

- [ ] **Step 3: Implement.** GitHub: REST "update a pull request branch" (merges base into head; never rebase). Service needs an `OpenPRsTargeting(ctx, branch) ([]domain.PullRequest, error)` read on the `actionStore`; if the store lacks it, add a read-only sqlc query (`npm run sqlc`, new query file only, no migration). Regenerate API with `npm run api`.

- [ ] **Step 4: Run to verify pass**

Run: `npm run api && cd backend && go test ./... 2>&1 | tail -15`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend frontend/src/api/schema.ts
git commit -m "feat: sync issue branch with the default branch by merge"
```

---

### Task 6: Orchestrator prompt, issue flow

**Files:**
- Modify: `backend/internal/session_manager/prompt.go` (`orchestratorSystemPrompt` ~L240, `buildTaskPrompt` ~L62; new unexported `issueFlowPrompt(project promptProject) string`)
- Test: `backend/internal/session_manager/prompt_test.go` (find the existing prompt tests with `grep -n "orchestratorSystemPrompt\|buildTaskPrompt" *_test.go` and extend; update any exact-text assertions that the edit changes)

**Interfaces:**
- Consumes: `promptProject{Repo, DefaultBranch}`; CLI `delegient pr merge-sub`, `delegient pr sync` (Tasks 4-5); `domain.IssueBranchName`/`ClosesLine` semantics (Task 1; the prompt documents the naming rule in words, it does not call Go).
- Produces: a `## Issue Flow` section appended inside `orchestratorSystemPrompt` before `projectContextSection`, and a changed base-branch suffix in `buildTaskPrompt`.

- [ ] **Step 1: Write the failing tests**

```go
func TestOrchestratorPrompt_IssueFlowSectionForGitHubProject(t *testing.T)
//  project{Repo:"o/r", DefaultBranch:"main"} contains (assert each substring):
//   "only when something will be executed"            // point 1: questions/design open nothing
//   "an issue the person provides is the parent"      // reuse, never a second parent
//   "feat/<n>-<slug>" and "fix/<n>-<slug>"            // point 4 naming
//   "latest `main`"? -> assert it names project.DefaultBranch ("main"), not a literal
//   "draft"; "Closes #<parent>"                       // points 5, 12
//   "--issue <sub-issue> --base <issue-branch>"       // point 6
//   "one sub-issue per worker"; "tests of their own part"; "end-to-end"
//   "depends on"; "start only after"                  // point 7
//   "delegient pr merge-sub"; "merge commit"; "never merge into main"  // point 9 (DefaultBranch interpolated)
//   "no check ran" + "tell the person"                // no-checks rule
//   "delegient pr sync"; "never rebase"; "sync worker" // points 10-11
//   "Never add AI attribution"                        // #12
//   "does not merge the final PR"                     // point 12
//   "independent bug"; "sub-issue of the issue in progress" // point 3
func TestOrchestratorPrompt_NoGitHubProjectSkipsIssueFlowAndWarnsOnce(t *testing.T)
//  project{Repo:""} -> contains "no GitHub remote" and does NOT contain "delegient pr merge-sub" or "Issue Flow".
func TestOrchestratorPrompt_StillForbidsDirectMergeIntoDefault(t *testing.T) // old line "Do not merge unless explicitly asked" replaced by default-branch-never rule
func TestBuildTaskPrompt_BaseBranchTellsWorkerToIncludeTestsAndNotMerge(t *testing.T)
//  BaseBranch "feat/19-x" -> contains "against `feat/19-x`", "don't merge", "tests for your part", and "Refs #" guidance not "Closes".
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/session_manager -run 'OrchestratorPrompt|BuildTaskPrompt' -v`
Expected: FAIL on the new substrings.

- [ ] **Step 3: Implement `issueFlowPrompt`.** Content (agent-facing English, keep concise; use `gh`, no new creation commands):
  1. When: open an issue only when work will be executed; questions/design/exploration open nothing; an issue passed by the person is the parent; otherwise create it with goal, context, acceptance criteria and a type.
  2. Bugs: part of work of an issue in progress -> one more sub-issue of that issue, via its branch; independent -> its own issue, one worker, no issue branch, PR to `<default>` merged by the person.
  3. Branch: create from the latest default via `gh api` (create ref; because a PR needs a commit ahead, create one empty commit with the default branch's tree through the git data API, message `chore: start issue branch for #<n>`), reuse if it exists, name `feat/<n>-<slug>` or `fix/<n>-<slug>` by type; then open the final PR as draft linking the parent. The orchestrator never edits files or pushes a worktree.
  4. Sub-issues: native GitHub sub-issues; each with scope, expected files, acceptance criteria, `Depends on #<n>` if any; workers launched with `--issue <sub> --base <issue-branch>`; every worker includes the tests of its part, reviewer rejects otherwise; a separate worker only for end-to-end tests, as a sub-issue that starts when its pieces are merged. Independent ones in parallel within the project worker limit; a dependent one is spawned only after the dependency PR is merged into the issue branch.
  5. Integration: `delegient pr merge-sub` only after CI ran and passed, reviewer approved, no conflicts; if the daemon answers `SUB_PR_NO_CHECKS` do not retry, tell the person; `SUB_PR_NOT_READY` goes back to the worker; `SUB_PR_AUTO_MERGE_OFF` means wait and tell the person when sub-PRs are ready. Never merge into `<default>`; the daemon refuses.
  6. Sync: only when the draft final PR shows conflict, and always before marking it ready; `delegient pr sync` (merge, never rebase); not while sub-PRs are about to merge; `SYNC_CONFLICTS` -> spawn a worker with a sync sub-issue whose PR targets the issue branch.
  7. Closing: all sub-issues merged -> sync -> mark final PR ready with `Closes #<parent>, #<sub>...` for all of them -> tell the person. The person reviews and merges the final PR; the orchestrator never does.
  8. Track progress in the parent issue (checklist: in progress, PR open, merged into the issue branch) and link the final PR.
  9. Never add AI attribution to issues, branches, commits or PRs.
  No-GitHub variant (`Repo == ""`): one short section: no issues or issue branch, work as before, tell the person once that issue tracking is unavailable. Replace the "Do not merge unless explicitly asked" bullet with the never-merge-into-default rule (keep "explicit person request" only for PRs that are not the final PR/default).
  Update `buildTaskPrompt`'s base-branch suffix: add the worker must include the tests for its part, and link the issue with `Refs #<n>` (GitHub only closes on default-branch merges; the final PR carries `Closes`).

- [ ] **Step 4: Run to verify pass**

Run: `cd backend && go test ./internal/session_manager -v 2>&1 | tail -15`
Expected: PASS (fix any pre-existing exact-text assertions the section changed).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/session_manager/prompt.go backend/internal/session_manager/prompt_test.go
git commit -m "feat: teach the orchestrator the issue, branch and final PR flow"
```

---

### Task 7: Docs and final verification

**Files:**
- Modify: `docs/cli/README.md` (document `pr merge-sub`, `pr sync`, error codes), `docs/architecture.md` (short "Orchestrator issue flow and merge guard" subsection), `docs/STATUS.md` if it lists in-flight orchestrator work.

- [ ] **Step 1: Update the docs** (no AI attribution wording, English).
- [ ] **Step 2: Run the full checks**

Run: `cd backend && go test ./... && cd .. && npm run lint && npm run frontend:typecheck`
Expected: all pass; `git status` has no unexpected generated drift.

- [ ] **Step 3: Commit**

```bash
git add docs
git commit -m "docs: document the orchestrator issue flow and merge guard"
```

- [ ] **Step 4: Push and open the PR against `feat/19-orchestrator-workflow`** (not `main`), body with no AI attribution footer.

```bash
git push -u origin feat/29-orchestrator-issue-flow
gh pr create --base feat/19-orchestrator-workflow --title "feat: orchestrator issue flow and guarded sub-PR merge" --body "Implements #29."
```
