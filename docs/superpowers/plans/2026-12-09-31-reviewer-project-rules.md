# Reviewer checks project rules one by one (#31) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Delegient hands each review pass the project's rules (AGENTS.md, CLAUDE.md, DESIGN.md + a built-in "tests delivered" rule), the reviewer reports passed/failed per rule, the daemon refuses to record an approval while any rule failed, and the per-rule result is stored and exposed on the review run for the reviewer panel (#34) and auto-merge (#32).

**Architecture:** At review-run creation the engine loads rule entries from the PR's base commit (`git show <baseSha>:<file>`), appends one built-in rule, and persists them as `pending` rows in a new `review_rule_check` table (one row per run and rule). The review prompt lists them with ids. `delegient review submit` gains repeated `--rule <id>=<passed|failed>` flags; `Service.submitOne` requires every rule to be reported, stores the results, and coerces `approved` to `changes_requested` when any rule failed. `domain.ReviewRun.RuleChecks` carries the rows on every read, so the existing `GET /sessions/{id}/reviews` response already ships them.

**Tech Stack:** Go 1.x daemon (`backend/`), SQLite + goose migrations + sqlc, chi controllers, generated OpenAPI (`npm run api`), Cobra CLI. No frontend code (panel is #34); only the generated `frontend/src/api/schema.ts` changes.

**Spec:** GitHub issue #31 (`gh issue view 31`) and parent #19 (`gh issue view 19`): "Revision e integracion de cada sub-PR" point 8, and the reviewer panel "Reglas del proyecto que comprobo" in the "Flujo de trabajo" view.

## Global Constraints

- Work on branch `feat/31-reviewer-project-rules`, created from `feat/19-orchestrator-workflow`. The PR targets `feat/19-orchestrator-workflow`, not `main`. (Neither a local nor a remote `feat/19-orchestrator-workflow` existed when this plan was written; see Preflight.)
- Branch names and commit messages are in English, conventional commits (`feat:`, `fix:`, `test:`, `docs:`, `chore:`). One issue per PR.
- NEVER add AI attribution of any kind to commits, PR bodies or code (no `Co-Authored-By`, no "Generated with" lines). This overrides any default footer.
- Do not edit `backend/internal/storage/sqlite/gen/*`; change `queries/*` or migrations and run `npm run sqlc`.
- Create the migration with `npm run migration:create -- review_rule_check`, and append its generated ID and filename to `shippedMigrations` in `backend/internal/storage/sqlite/migrate_burned_versions_test.go`. Never edit a merged migration.
- API is code-first: edit `backend/internal/httpd/controllers/dto.go` and `backend/internal/httpd/apispec/specgen/build.go` (`schemaNames` entry for each new named type), then run `npm run api`; commit `openapi.yaml` and `frontend/src/api/schema.ts` with the Go change.
- The CLI is a thin client: it mirrors DTOs by hand in `backend/internal/cli/review.go` and never touches SQLite.
- Status stays derived from durable facts. Do not add CDC manually; `review_run_updated` already fires on the completion transition that follows the rule write.
- Tests must not make network calls; use fakes and temp git repos.
- Verification commands: `cd backend && go test ./...`, `go vet ./...`, `npm run lint`, `npm run frontend:typecheck`, `cd backend && go test ./internal/httpd/...` for spec drift.
- Scope: data + API only. No UI, no per-project rule-file configuration, no changes to auto-merge (#32).

## Coordinator decisions (binding, from the person on 2026-12-09)

- **Only the rules that apply to the PR.** `AGENTS.md` and `CLAUDE.md` rules are always checked. `DESIGN.md` rules are checked only when the PR changes interface files (`frontend/src/renderer/**`, `frontend/src/styles/**`, `packages/product-ui/**`). `Loader.Load` takes the PR's changed paths (`Load(ctx context.Context, ref string, changedPaths []string)`) and returns only the applicable files' rules plus `Builtin()`. Add a test `TestLoaderSkipsDesignRulesWhenNoUIFilesChanged` and `TestLoaderIncludesDesignRulesWhenUIFilesChanged`.

## Review Focus

Failure modes the issue implies but the main tasks do not exercise by themselves. Each has a test in the task named in brackets.

1. Reviewer submits `approved` while a rule is `failed`: the daemon must record `changes_requested` with the failed rules listed in the body (never approve). [Task 6]
2. Reviewer submits fewer rules than were handed to it (skipped rule): reject with `ErrInvalid` naming the missing ids; the run stays `running` so it can resubmit. [Task 6]
3. Resubmitting an already-completed coerced run (CLI retry after a dropped connection) must be accepted idempotently, not rejected as "different verdict". [Task 6]
4. A worker edits AGENTS.md inside its own PR to weaken a rule: rules are read from the PR base commit, not the head. [Task 2, Task 4]
5. Rule files that are absent (no DESIGN.md), unreadable git output, or a huge file (DESIGN.md has about 200 list items): absent is skipped, other git failures fail the trigger instead of silently dropping rules, text is capped. [Task 2, Task 4]
6. Runs created before this migration have no rule rows: submit behaves exactly as today (no rule enforcement) and `ruleChecks` serialises as `[]`. [Task 3, Task 6]

## File Structure

- Create `backend/internal/review/projectrules/projectrules.go`: markdown rule extraction, built-in tests rule, `Loader` (reads files at a git ref). One responsibility: turn repo files into `[]domain.ReviewRuleCheck`.
- Create `backend/internal/review/projectrules/projectrules_test.go`.
- Modify `backend/internal/domain/review.go`: `ReviewRuleStatus`, `ReviewRuleKind`, `ReviewRuleCheck`, `ReviewRuleResult`, `ReviewRun.RuleChecks`, helpers. Add `backend/internal/domain/review_rules_test.go`.
- Create migration `backend/internal/storage/sqlite/migrations/<id>_review_rule_check.sql` (ID from the generator).
- Modify `backend/internal/storage/sqlite/queries/review.sql`; regenerate `gen/`.
- Modify `backend/internal/storage/sqlite/store/review_store.go` (insert with run, attach on reads, record results); test in `store/review_rule_check_store_test.go`.
- Modify `backend/internal/ports/reviewer.go`: `ReviewTask.Rules`.
- Modify `backend/internal/review/review.go` (Store interface unchanged; new `RuleLoader` dep, load at run creation, `reviewQueue` copies rules) and `backend/internal/daemon/lifecycle_wiring.go` (wire loader). Tests in `backend/internal/review/review_test.go` (fake store gains rule persistence).
- Modify `backend/internal/review/prompt.go` and `prompt_test.go`.
- Modify `backend/internal/service/review/review.go` (`Store` gains `RecordReviewRuleResults`; `SubmittedReview.RuleResults`; enforcement) and `review_test.go`.
- Modify `backend/internal/httpd/controllers/dto.go`-adjacent types in `controllers/reviews.go`, `controllers/reviews_test.go`, `apispec/specgen/build.go`; regenerated `openapi.yaml`, `frontend/src/api/schema.ts`.
- Modify `backend/internal/cli/review.go` and `review_test.go`.
- Modify `docs/architecture.md` (one paragraph in the review section).

## Produced data shape (contract for #32 and #34)

Go (package `domain`, file `backend/internal/domain/review.go`):

```go
type ReviewRuleStatus string // "pending" | "passed" | "failed"
type ReviewRuleKind string   // "project" | "builtin"

type ReviewRuleCheck struct {
    ID         string           `json:"id"`                   // stable per run: "AGENTS.md:57", or "delegient:tests"
    Kind       ReviewRuleKind   `json:"kind" enum:"project,builtin"`
    Source     string           `json:"source"`               // repo-relative file, e.g. "AGENTS.md"; "delegient" for builtin
    SourceLine int              `json:"sourceLine,omitempty"` // 1-based line where the rule starts; 0 for builtin
    Text       string           `json:"text"`                 // rule text, max 600 runes
    Status     ReviewRuleStatus `json:"status" enum:"pending,passed,failed"`
}
// ReviewRun gains:
//   RuleChecks []ReviewRuleCheck `json:"ruleChecks"`  // always non-nil, ordered by position
func (r ReviewRun) FailedRules() []ReviewRuleCheck
func (r ReviewRun) RulesAllPassed() bool // true iff len(RuleChecks)>0 and every Status=="passed"; false when none were recorded
```

JSON on every `ReviewRun` (`GET /api/v1/sessions/{id}/reviews` `runs[]` and `reviews[].latestRun`/previous, submit response):

```json
"ruleChecks": [
  {"id":"AGENTS.md:57","kind":"project","source":"AGENTS.md","sourceLine":57,"text":"Do not modify already-merged SQLite migrations. Add a new migration instead.","status":"failed"},
  {"id":"delegient:tests","kind":"builtin","source":"delegient","text":"The worker delivered the tests for its part of the change.","status":"passed"}
]
```

Submit wire (request): `ruleChecks: [{"ruleId":"AGENTS.md:57","status":"passed|failed"}]` on `SubmitReviewInput` and on each `SubmitReviewItem`; CLI: repeated `--rule <id>=<passed|failed>`. Semantics for #32: a run is auto-mergeable on the review axis only if `verdict == approved && RulesAllPassed()`; legacy runs (empty `ruleChecks`) cannot be distinguished from "no rules" and #32 must decide whether to treat them as passing.

## Preflight (once, before Task 1)

- [ ] **Step 1: Confirm the base branch exists and branch from it**

```bash
cd /Users/jorgeetrejoo/Desktop/jotredev/delegient
git fetch origin
git branch -a | grep 'feat/19-orchestrator-workflow'
git switch -c feat/31-reviewer-project-rules origin/feat/19-orchestrator-workflow
```
Expected: the base branch is listed and the new branch is created from it. If the base branch does not exist yet, stop and ask; do not fall back to `main` silently (the PR must target the issue branch).

---

### Task 1: Domain types for rule checks

**Files:**
- Modify: `backend/internal/domain/review.go` (add after `ReviewVerdict` consts; add `RuleChecks` field to `ReviewRun`)
- Test: `backend/internal/domain/review_rules_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: the types in "Produced data shape", plus
  `type ReviewRuleResult struct { RuleID string; Status ReviewRuleStatus }`,
  `const ReviewRuleStatusPending/Passed/Failed`, `const ReviewRuleKindProject/Builtin`,
  `const BuiltinTestsRuleID = "delegient:tests"`,
  `func (s ReviewRuleStatus) Valid() bool` (true for passed/failed only; pending is not reportable),
  `func (r ReviewRun) FailedRules() []ReviewRuleCheck`, `func (r ReviewRun) RulesAllPassed() bool`.

- [ ] **Step 1: Write the failing test** in `review_rules_test.go`: `TestRulesAllPassed` (table: none -> false; all passed -> true; one pending -> false; one failed -> false), `TestFailedRulesReturnsOnlyFailedInOrder`, `TestReviewRuleStatusValidRejectsPending`.
- [ ] **Step 2: Run** `cd backend && go test ./internal/domain -run 'Rules|ReviewRuleStatus' -v`. Expected: FAIL (undefined types).
- [ ] **Step 3: Implement** the types and helpers in `review.go`. `RuleChecks` has no `omitempty`; Task 3 guarantees it is non-nil on reads, and `ReviewRun` JSON for in-memory runs without rules serialises `null`, so add a `MarshalJSON`-free guard: the store sets `[]` and the API layer relies on that (covered in Task 3).
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add backend/internal/domain/review.go backend/internal/domain/review_rules_test.go
git commit -m "feat: add project rule check types to review runs"
```

### Task 2: Rule extraction from project files

**Files:**
- Create: `backend/internal/review/projectrules/projectrules.go`
- Test: `backend/internal/review/projectrules/projectrules_test.go`

**Interfaces:**
- Consumes: Task 1 domain types.
- Produces:
  - `var RuleFiles = []string{"AGENTS.md", "CLAUDE.md", "DESIGN.md"}`
  - `const MaxRuleRunes = 600`
  - `func Parse(source string, content []byte) []domain.ReviewRuleCheck` (all `Status` pending, `Kind` project, `ID` = `source + ":" + line`)
  - `func Builtin() []domain.ReviewRuleCheck` (single rule, ID `domain.BuiltinTestsRuleID`, Kind builtin, Source `"delegient"`, Text: "The worker delivered the tests for its part of the change: every changed or added behavior in non-test code is covered by tests included in this PR, unless the PR changes only docs, configuration or generated files, or the sub-issue is an end-to-end-tests-only piece.")
  - `type ReadFunc func(ctx context.Context, ref, path string) (content []byte, found bool, err error)`
  - `type Loader struct{ Read ReadFunc }` with `func (l Loader) Load(ctx context.Context, ref string) ([]domain.ReviewRuleCheck, error)` returning project rules (file order of `RuleFiles`, then in-file order) followed by `Builtin()`.
  - `func GitReader(workspacePath string) ReadFunc` running `git -C <workspacePath> show <ref>:<path>`; `found=false` only when git reports the path or ref does not exist in the tree ("exists on disk, but not in" / "does not exist" / "invalid object name" for the path, exit code 128 with those messages); any other failure is returned as an error. Honour `ctx`.

Extraction rules (decisions the implementer cannot guess): a rule is one top-level markdown list item (`- `, `* `, or `N. ` at column 0) including its indented continuation lines, or one plain paragraph that is not a heading, not inside a fenced code block, not a table row, not a blockquote, and not a bare link line. Nested list items belong to their parent. Heading lines are never rules. Whitespace is collapsed to single spaces; text over `MaxRuleRunes` is truncated at a rune boundary with a trailing `...`. Exact duplicate texts within one file are kept once (first occurrence). `ID` uses the 1-based line where the item or paragraph starts.

- [ ] **Step 1: Write failing tests** `TestParseExtractsTopLevelListItemsWithLines` (input with a heading, two bullets, one nested bullet, a numbered item -> 3 rules, nested folded into parent, lines correct), `TestParseSkipsCodeFencesTablesAndHeadings`, `TestParseTruncatesLongRuleAtRuneBoundary` (multi-byte text), `TestParseDeduplicatesWithinFile`, `TestParseKeepsParagraphRules` (CLAUDE.md style paragraph), `TestBuiltinHasStableID`, `TestLoadSkipsMissingFilesAndAppendsBuiltin` (fake `ReadFunc` returns AGENTS.md only), `TestLoadReadsAtGivenRef` (fake records `ref`; assert it is the base ref passed in), `TestLoadPropagatesReadError`, `TestGitReaderReadsFromBaseNotWorkingTree` (temp repo via `git init`, commit AGENTS.md with rule A on main, branch with AGENTS.md rewritten, `GitReader(dir)(ctx, mainSHA, "AGENTS.md")` returns rule A content; missing file returns `found=false, err=nil`; bogus ref returns an error).
- [ ] **Step 2: Run** `cd backend && go test ./internal/review/projectrules -v`. Expected: FAIL (package empty).
- [ ] **Step 3: Implement** `projectrules.go` per the signatures above. Use `exec.CommandContext` for git, as `internal/service/session/pr_files.go` does in `gitWorkspaceOutput`; do not import that package.
- [ ] **Step 4: Run** the same command. Expected: PASS. Then sanity-check against the real repo: add a throwaway `go test` helper or `go run` snippet outside the repo tree that calls `Parse` on `AGENTS.md`, `CLAUDE.md`, `DESIGN.md` and prints counts (expect roughly 60-70, 3-5, 200-260); record the numbers in the PR description. Do not commit the snippet.
- [ ] **Step 5: Commit**

```bash
git add backend/internal/review/projectrules
git commit -m "feat: extract project rules from repository guidance files"
```

### Task 3: Storage for per-run rule checks

**Files:**
- Create: `backend/internal/storage/sqlite/migrations/<generated>_review_rule_check.sql` via `npm run migration:create -- review_rule_check`
- Modify: `backend/internal/storage/sqlite/migrate_burned_versions_test.go` (append ID and filename to `shippedMigrations`)
- Modify: `backend/internal/storage/sqlite/queries/review.sql`
- Regenerate: `backend/internal/storage/sqlite/gen/*` via `npm run sqlc`
- Modify: `backend/internal/storage/sqlite/store/review_store.go`
- Test: `backend/internal/storage/sqlite/store/review_rule_check_store_test.go`

**Interfaces:**
- Consumes: Task 1 types.
- Produces (methods on `*sqlite.Store`):
  - `InsertReviewRun` unchanged in signature; it now also inserts `r.RuleChecks` (all stored as `pending` regardless of input status) in the same write transaction. Duplicate-run error behaviour unchanged.
  - `RecordReviewRuleResults(ctx context.Context, runID string, results []domain.ReviewRuleResult) (bool, error)`: sets each listed rule's status; applies only while the run is `launching` or `running`; returns false (and writes nothing) otherwise; unknown `RuleID` returns an error wrapping `domain.ErrInvalidReviewRule` (new sentinel in `domain/review.go`, `errors.New("domain: unknown review rule id")`).
  - Every read that returns `domain.ReviewRun` (`GetReviewRun`, `GetReviewRunBySessionPRAndSHA`, `GetReviewRunBySessionPRSHAAndHarness`, `ListReviewRunsBySession`, `ListActiveReviewRunsBySession`, `ListActiveReviewRuns`, `ListReviewRunsByBatch`, `ListPendingReviewRunNotices`) returns `RuleChecks` non-nil, ordered by `position`.

Schema (migration Up): table `review_rule_check(run_id TEXT NOT NULL REFERENCES review_run(id) ON DELETE CASCADE, position INTEGER NOT NULL, rule_id TEXT NOT NULL, kind TEXT NOT NULL, source TEXT NOT NULL, source_line INTEGER NOT NULL DEFAULT 0, text TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','passed','failed')), PRIMARY KEY (run_id, position), UNIQUE (run_id, rule_id))`; Down drops the table. No CDC trigger (reason: the guarded completion transition updates `review_run` right after the rule write and already emits `review_run_updated`; say so in a SQL comment).

Queries to add to `review.sql` (names fixed): `InsertReviewRuleCheck :exec`, `ListReviewRuleChecksByRun :many`, `ListReviewRuleChecksBySession :many` (join `review_run` on `session_id`), `UpdateReviewRuleCheckStatus :execrows` (`WHERE run_id = ? AND rule_id = ? AND EXISTS (SELECT 1 FROM review_run WHERE id = ? AND status IN ('launching','running'))`). Batch-attach helper `attachRuleChecks(ctx, runs []domain.ReviewRun) ([]domain.ReviewRun, error)` in `review_store.go`: one `ListReviewRuleChecksBySession`-style query per distinct session (or `ListReviewRuleChecksByRun` for single-run reads), grouped by run id.

- [ ] **Step 1: Write failing tests** `TestInsertReviewRunPersistsRuleChecksAsPending`, `TestGetReviewRunReturnsEmptyRuleChecksForLegacyRun` (`RuleChecks` is `[]`, not nil), `TestRecordReviewRuleResultsUpdatesOnlyWhileActive` (running -> true and statuses change; after completion transition -> false and statuses unchanged), `TestRecordReviewRuleResultsRejectsUnknownRuleID` (`errors.Is(err, domain.ErrInvalidReviewRule)`, no partial write), `TestListReviewRunsBySessionAttachesRulesPerRun` (two runs, distinct rules), `TestRuleChecksDeletedWithRun`. Use the existing store test helpers in `store_test.go` / `review_run_helpers_test.go` to create a session, review and run.
- [ ] **Step 2: Run** `cd backend && go test ./internal/storage/sqlite/store -run 'RuleCheck|RuleResults' -v`. Expected: FAIL.
- [ ] **Step 3: Create the migration** with `npm run migration:create -- review_rule_check`, write the SQL above, append to `shippedMigrations`, add queries, then `npm run sqlc`. Implement store changes. Add `domain.ErrInvalidReviewRule`.
- [ ] **Step 4: Run** the step 2 command, then `cd backend && go test ./internal/storage/...`. Expected: PASS (includes migration tests and the burned-versions test).
- [ ] **Step 5: Commit**

```bash
git add backend/internal/storage/sqlite backend/internal/domain/review.go
git commit -m "feat: store per-run project rule checks"
```

### Task 4: Engine loads and persists rules when a run is created

**Files:**
- Modify: `backend/internal/ports/reviewer.go` (`ReviewTask` gains `Rules []domain.ReviewRuleCheck`)
- Modify: `backend/internal/review/review.go` (`Deps.Rules RuleLoader`, `Engine.rules`, run creation at about line 612-628, `reviewQueue` at about line 1580)
- Modify: `backend/internal/daemon/lifecycle_wiring.go` (set `Rules` in `reviewcore.Deps`)
- Test: `backend/internal/review/review_test.go`

**Interfaces:**
- Consumes: `projectrules.Loader`, `domain.ReviewRuleCheck`, `PullRequest.BaseSHA` (`domain/pr.go`).
- Produces:
  - `type RuleLoader interface { Load(ctx stdctx.Context, workspacePath, baseRef string) ([]domain.ReviewRuleCheck, error) }` in package `review` (core).
  - Production implementation in `projectrules`: `func NewWorkspaceLoader() *WorkspaceLoader` where `Load` builds `Loader{Read: GitReader(workspacePath)}` and calls `Load(ctx, baseRef)`. Add it in Task 2's file when implementing this task.
  - Behavior: when `Deps.Rules` is nil the engine uses only `projectrules.Builtin()` (so the tests rule always applies); otherwise `Load(worker.Metadata.WorkspacePath, pr.BaseSHA)` where `pr` is the PR whose URL equals `reviewState.PRURL` from `e.prs.ListPRsBySession`; if `BaseSHA` is empty fall back to `TargetBranch` resolved as `origin/<TargetBranch>`; if both are empty return an error. A load error aborts that trigger with `fmt.Errorf("load project rules for %s: %w", prURL, err)` before `InsertReviewRun` (no run, no reviewer launched, nothing silently skipped).
  - `run.RuleChecks` is set before `InsertReviewRun`; `reviewQueue` copies `run.RuleChecks` into each `ports.ReviewTask.Rules`.

- [ ] **Step 1: Write failing tests** in `review_test.go` (extend `fakeStore.InsertReviewRun` / `GetReviewRun` to keep `RuleChecks`; add a `fakeRuleLoader{rules, err, gotWorkspace, gotRef}`): `TestTriggerPersistsProjectRulesOnTheNewRun` (run inserted with the loader's rules plus nothing else; `gotRef` equals the PR `BaseSHA`, not `HeadSHA`), `TestTriggerWithoutLoaderStillRecordsBuiltinTestsRule`, `TestTriggerFailsWithoutLaunchingWhenRulesCannotBeLoaded` (error contains "load project rules", launcher not called, no run inserted), `TestReviewQueueCarriesRulesToTasks`.
- [ ] **Step 2: Run** `cd backend && go test ./internal/review -run 'Rules|ReviewQueue' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** as specified; wire `Rules: projectrules.NewWorkspaceLoader()` in `lifecycle_wiring.go`.
- [ ] **Step 4: Run** `cd backend && go test ./internal/review/... ./internal/daemon/... -count=1`. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add backend/internal/ports backend/internal/review backend/internal/daemon
git commit -m "feat: attach project rules to each review run"
```

### Task 5: Reviewer prompt lists the rules and asks for per-rule results

**Files:**
- Modify: `backend/internal/review/prompt.go` (`reviewTexts`, `reviewSubmitExamples`, `reviewSystemPrompt`, new `reviewRulesText(spec LaunchSpec) string`)
- Test: `backend/internal/review/prompt_test.go`

**Interfaces:**
- Consumes: `ports.ReviewTask.Rules` via `spec.ReviewQueue`. For a single-run spec with no queue, `LaunchSpec` gets `Rules []domain.ReviewRuleCheck` (set in `reviewLaunchSpec` from `run.RuleChecks`); `reviewRulesText` uses `spec.ReviewQueue` tasks when the queue has more than one task, else `spec.Rules`.
- Produces prompt content (exact strings the tests pin):
  - Section header `Project rules to verify (run <run-id>):` followed by one line per rule: `- [<id>] (<source>) <text>`.
  - Instruction text containing: `Check every rule above, one by one, against the changed code at the queued commit`, `Mark a rule passed when the change complies or does not touch what it governs`, `Mark a rule failed when the change violates it`, `If any rule fails, your verdict must be changes_requested even if everything else is fine`, `For delegient:tests, fail the rule when behavior changed without tests in this PR`.
  - Submit example gains one flag per rule shape: `--rule <rule-id>=<passed|failed>` repeated for every rule id listed, e.g. `--rule 'AGENTS.md:57=passed'` style placeholder `--rule <rule-id>=<passed|failed> ...` and the sentence `Pass --rule once for every rule id listed; a submission that omits any rule is rejected.` Rule ids contain `:` and `.`; the example must quote them in single quotes where the shell requires.
  - `reviewSystemPrompt` currently says missing tests and mechanical checks "are not required changes"; change that sentence to exempt the rules: missing tests count only through the `delegient:tests` rule, and a failed project rule is always a required change posted as an inline comment on the most relevant changed line (or in the summary for the tests rule, which has no single line).
  - When there are no rules (legacy or tests without loader) `reviewRulesText` returns `""` and the `--rule` text is omitted, so existing prompt tests keep passing.

- [ ] **Step 1: Write failing tests**: `TestReviewTextsListsProjectRulesWithIdsAndSources` (two rules incl. builtin; assert both rendered lines and all instruction phrases), `TestReviewTextsRepeatsRulesPerQueuedRun` (queue of two runs; header appears twice with each run id), `TestReviewTextsOmitsRuleSectionWhenNoRules`, `TestReviewSystemPromptRequiresFailedRulesAsChanges` (system prompt contains `delegient:tests` and does not contain the old unconditional "Missing tests, style preferences" exclusion wording). Update any existing assertion broken by the reworded sentence.
- [ ] **Step 2: Run** `cd backend && go test ./internal/review -run 'ReviewTexts|ReviewSystemPrompt|SingleLineSubmit|ReviewPrompt' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** the prompt changes. Keep the heredoc and base64 variants working: the `--rule` flags are plain arguments appended before `--body -` in every harness variant in `reviewSubmitExamples`.
- [ ] **Step 4: Run** `cd backend && go test ./internal/review/... -count=1`. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add backend/internal/review
git commit -m "feat: ask the reviewer to check each project rule"
```

### Task 6: Submit enforces completeness and blocks approval on failed rules

**Files:**
- Modify: `backend/internal/service/review/review.go` (`Store` gains `RecordReviewRuleResults`; `SubmittedReview` gains `RuleResults []domain.ReviewRuleResult`; `submitOne`)
- Test: `backend/internal/service/review/review_test.go` (extend `fakeStore` with `RecordReviewRuleResults` that mutates `run.RuleChecks`)

**Interfaces:**
- Consumes: `Store.GetReviewRun` returning `run.RuleChecks` (Task 3), `Store.RecordReviewRuleResults(ctx, runID string, results []domain.ReviewRuleResult) (bool, error)`.
- Produces: `func effectiveVerdict(run domain.ReviewRun, results []domain.ReviewRuleResult, verdict domain.ReviewVerdict, body string) (domain.ReviewVerdict, string, error)` (unexported) with this contract:
  - If `len(run.RuleChecks) == 0`: returns inputs unchanged, ignores `results` (legacy runs).
  - Otherwise every `RuleChecks[i].ID` must appear exactly once in `results`, no unknown ids, each status `Valid()`; violations return `fmt.Errorf("%w: ...", ErrInvalid)` naming up to 10 missing or unknown ids.
  - If any result is `failed`: verdict becomes `changes_requested`; body becomes the reviewer's body (if any) followed by `\n\n## Project rules not met\n` and one `- [<id>] (<source>) <text>` line per failed rule.
  - On `ReviewRunCompleted` resubmission the same function runs against the stored statuses merged with the submitted ones, so a retry of a coerced submission matches the recorded verdict and body (the stored body already contains the appended section: compare by checking `strings.HasPrefix(run.Body, originalBody)` or, simpler, skip the body comparison when the stored run has failed rules and the submitted body is a prefix of it).
  - Order in the running branch: validate with `effectiveVerdict` -> `RecordReviewRuleResults` (returns false -> `errRunSuperseded`) -> `TransitionReviewRun` with the effective verdict/body. Emit telemetry `"verdict"` with the effective verdict and add `"rules_failed": <int>`.
  - Existing validation `changes_requested requires a body` runs after coercion, so a coerced run always has a body.

- [ ] **Step 1: Write failing tests**: `TestSubmitApprovedWithFailedRuleIsRecordedAsChangesRequested` (run with 2 rules, one failed; recorded verdict `changes_requested`, body contains `## Project rules not met` and the failed rule id, statuses stored), `TestSubmitRejectsMissingRuleResults` (error `errors.Is(err, ErrInvalid)`, message lists missing id, run still `running`, no statuses written), `TestSubmitRejectsUnknownRuleID`, `TestSubmitApprovedWhenAllRulesPass` (verdict stays `approved`, `RulesAllPassed()` true), `TestSubmitLegacyRunWithoutRulesBehavesAsBefore` (no `RuleResults`, approved recorded), `TestSubmitResubmissionOfCoercedRunIsIdempotent` (call twice with identical approved+failed input; second returns the recorded run without error), `TestSubmitMissingTestsRuleBlocksApproval` (builtin `delegient:tests` failed -> `changes_requested`; acceptance criterion "sub-PR without tests is not approved").
- [ ] **Step 2: Run** `cd backend && go test ./internal/service/review -run 'Submit' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** `effectiveVerdict` and wire it into `submitOne`; add the `Store` method to the interface (the real `*sqlite.Store` already satisfies it from Task 3).
- [ ] **Step 4: Run** `cd backend && go test ./internal/service/review/... ./internal/lifecycle/... -count=1`. Expected: PASS (`lifecycle/review_done.go` consumes verdicts; confirm it still reads the effective verdict).
- [ ] **Step 5: Commit**

```bash
git add backend/internal/service/review
git commit -m "feat: never approve a review while a project rule fails"
```

### Task 7: API and CLI carry rule results

**Files:**
- Modify: `backend/internal/httpd/controllers/reviews.go` (types `SubmitRuleCheck`, fields on `SubmitReviewItem`/`SubmitReviewInput`, mapping in `submit`)
- Modify: `backend/internal/httpd/apispec/specgen/build.go` (`schemaNames`: `"ControllersSubmitRuleCheck": "SubmitRuleCheck"`, `"DomainReviewRuleCheck": "ReviewRuleCheck"`)
- Modify: `backend/internal/cli/review.go` (mirror DTOs, `--rule` flag, `reviewRun.RuleChecks`)
- Regenerate: `backend/internal/httpd/apispec/openapi.yaml`, `frontend/src/api/schema.ts` via `npm run api`
- Test: `backend/internal/httpd/controllers/reviews_test.go`, `backend/internal/cli/review_test.go`

**Interfaces:**
- Consumes: `reviewsvc.SubmittedReview.RuleResults` (Task 6).
- Produces:
  - `type SubmitRuleCheck struct { RuleID string \`json:"ruleId" description:"Id of a project rule listed in the review task."\`; Status string \`json:"status" description:"passed or failed."\` }`
  - `SubmitReviewItem.RuleChecks []SubmitRuleCheck \`json:"ruleChecks,omitempty"\`` and the same field on `SubmitReviewInput` (top-level form for single submissions). Controller maps to `[]domain.ReviewRuleResult`; an invalid status string is passed through and rejected by the service (`REVIEW_INVALID`, 422).
  - CLI: `--rule` is a `StringArray` flag, each value `<id>=<passed|failed>`; split on the LAST `=` is wrong because ids may not contain `=`, so split on the first `=`. Malformed value or status other than `passed`/`failed` returns `usageError`. Not allowed with `--reviews` (the batch JSON carries `ruleChecks` per item instead; extend `readReviewItems` to accept the field). CLI `reviewRun` gains `RuleChecks []reviewRuleCheck` so `delegient review ls --json` shows them; success output line unchanged, except it appends ` (N rule(s) failed; recorded as changes_requested)` when the returned verdict differs from the submitted one.

- [ ] **Step 1: Write failing tests**: controller `TestSubmitMapsRuleChecksToService` (fake `Svc` captures `SubmittedReview.RuleResults`), `TestSubmitBatchMapsRuleChecksPerItem`; CLI table test `TestReviewSubmitSendsRuleFlags` (httptest server asserts JSON body `ruleChecks` array), `TestReviewSubmitRejectsMalformedRuleFlag` (exit 2 usage error), `TestReviewSubmitRuleFlagConflictsWithReviewsFlag`, `TestReviewSubmitReportsCoercedVerdict`.
- [ ] **Step 2: Run** `cd backend && go test ./internal/httpd/controllers ./internal/cli -run 'Submit|Review' -v`. Expected: FAIL.
- [ ] **Step 3: Implement**, then `npm run api`.
- [ ] **Step 4: Run** `cd backend && go test ./internal/httpd/... ./internal/cli/... -count=1` and `npm run frontend:typecheck`. Expected: PASS; `git diff --stat` shows `openapi.yaml` and `schema.ts` changed and `ruleChecks` present in `ReviewRun`.
- [ ] **Step 5: Commit**

```bash
git add backend/internal/httpd backend/internal/cli frontend/src/api/schema.ts
git commit -m "feat: expose project rule results on review runs and submit"
```

### Task 8: Docs and full verification

**Files:**
- Modify: `docs/architecture.md` (one paragraph near the review-run lifecycle text around line 275: rules loaded from the PR base commit, stored in `review_rule_check`, enforced at submit)

- [ ] **Step 1: Add the paragraph** (what rule files are read, from which commit, the built-in tests rule, coercion on submit, where results are exposed).
- [ ] **Step 2: Run the full local CI set**: `cd backend && go build ./... && go vet ./... && go test ./... && go test -race ./internal/review/... ./internal/service/review/...`, then from the root `npm run lint` and `npm run frontend:typecheck`. Expected: all green. Confirm `git status` has no generated drift: re-run `npm run sqlc && npm run api` and verify `git diff` is empty.
- [ ] **Step 3: Commit**

```bash
git add docs/architecture.md
git commit -m "docs: describe project rule checks in the review flow"
```
- [ ] **Step 4: Open the PR** with base `feat/19-orchestrator-workflow`, following `.agents/skills/pr-description/SKILL.md` (verified category change counts; no UI evidence needed). Link `Part of #19` and `Closes #31` is NOT used (merge target is not the default branch); write `Refs #31`. No AI attribution in the body.

## Self-Review

- Spec coverage: rules list handed to reviewer (Tasks 2, 4, 5); per-rule passed/failed with source file (Tasks 1, 5, 6); failed rule never approves (Task 6); tests delivered (built-in rule, Tasks 2, 5, 6); stored for the panel with text/source/status incl. pending (Tasks 1, 3, 7). Acceptance 1 and 2 map to `TestSubmitApprovedWithFailedRuleIsRecordedAsChangesRequested` and `TestSubmitMissingTestsRuleBlocksApproval`.
- Type consistency: `ReviewRuleCheck`, `ReviewRuleResult`, `BuiltinTestsRuleID`, `RecordReviewRuleResults`, `RuleResults`, `ErrInvalidReviewRule` used identically across tasks.
- Out of scope, deliberately: UI panel (#34), auto-merge gating (#32), per-project rule-file configuration, rule applicability filtering by changed paths.
