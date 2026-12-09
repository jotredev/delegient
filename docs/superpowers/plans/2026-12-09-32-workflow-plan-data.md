# Workflow Plan Data (daemon) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The daemon stores, derives and serves every datum the «Flujo de trabajo» view draws (plan graph, per-node state, time segments, estimates, rounds, usage, tool calls, servers) and pushes live changes over the existing CDC/SSE channel.

**Architecture:** New SQLite tables (`workflow_plans`, `workflow_nodes`, `workflow_node_deps`, `workflow_time_segments`, plus two recorder tables) own the relation sub-issue <-> worker session <-> reviewer <-> dependencies. A daemon-side `Tracker` subscribes to the in-process CDC broadcaster, re-derives each node's state from durable facts (session, PR, checks, review runs) and appends/closes time segments; DB triggers on the new tables emit the CDC event the app already listens to. Read models are assembled at request time (no stored display status), served by new `/api/v1/workflow-plans*` routes.

**Tech Stack:** Go (chi, goose migrations, sqlc v1.31.1), SQLite triggers to `change_log`, OpenAPI via `specgen/build.go` + `openapi-typescript`, TypeScript (`event-transport.ts`, TanStack Query).

**Spec:** GitHub issue #32 (child of #19; see #19 «Vista "Flujo de trabajo"», «Reglas»); cross-refs #4 (cost/time aggregation, out of scope), #31 (reviewer rule results), #33/#34 (consumers), #14 (queue).

## What exists today

| Datum in #32 | Recorded today? | Where | Gap -> task |
|---|---|---|---|
| Plan relation sub-issue <-> worker session | Partial | `sessions.issue_id` (migration 0001), `sessions.diff_base_ref`, `pr.target_branch` (0004), `session_worktrees.base_ref` (0096). The orchestrator -> worker link is only resolved at spawn time for the prompt (`session_manager/manager.go` `activeOrchestratorSessionID`), never persisted. No plan, no sub-issue number/title, no issue branch | Missing -> Tasks 1-3, 5 |
| Worker <-> reviewer session | Yes (by join) | `review` (one row per worker session + harness, `review.session_id`), `review_run` (`0012`); reviewers have NO `sessions` row (`queries/review.sql` comment) | Derive via join; add no column. `reviewerId` = `review.id` |
| Dependencies between sub-issues | Missing | Only `--base` stacking (`DelegateTaskInput.BaseBranch`); queue/deps are #14 (not built) | Tasks 2, 8 |
| Time per state (segments) | Missing | Only the latest `sessions.activity_state` + `activity_last_at`; derived status is never stored (AGENTS.md hard rule); `review_run.created_at` only | Tasks 4, 5 |
| Orchestrator estimate | Missing | nowhere | Tasks 2, 8 (`estimateSeconds`) |
| Commands (what/time/duration/exit/output) | Chat mode only | `conversation_activities` kind `command` (`domain/conversation.go` `ActivityKindCommand`, `CommandOutput`, `detail.exitCode` set in `codexappserver/normalize.go:1232`, start/end via `created_at`/`updated_at`). TUI mode: only transient in-memory `domain.SessionStep` (tool name + times, "never persisted"), no command text/output/exit | Missing for TUI -> Task 10 |
| Skills used | Missing | Only skill listing (`controllers/conversations_skills.go`); Claude `Skill` tool calls are hook `tool_name` facts (`cli/hooks.go` `activityMeta`) that are dropped | Task 10 |
| MCP uses | Chat mode only | `ActivityKindMCPTool` in `conversation_activities`; TUI: hook `tool_name` `mcp__<server>__<tool>` dropped | Task 10 |
| Servers started | Partial / not durable | `previewserver.Manager` keeps one run per session in memory plus `persistedProcess` json (pid, port, startedAt). No history, no purpose; servers an agent starts by command are not tracked | Task 11 |
| Tokens with/without cache, cost | Yes for workers | `usage_bindings`/`usage_sources`/`model_usage_events` (`0052`, `0115`; uncached/cached/output + nano-USD costs, `measurement_kind`), cache-write split via `provider_usage_json` in `queries/usage.sql:~799`; `service/usage` `ListCompact`. Per-session totals by id list do not exist. Reviewer tokens NOT recorded (`usage_bindings.session_id` FKs `sessions`) | Task 7 (workers); reviewers reported `usageAvailable:false` (risk R2) |
| Reviewer rounds: commit, verdict, text | Yes | `review_run` (`target_sha`, `verdict`, `body`, `status`, `created_at`), CDC `review_run_created/updated` (0103) | Reuse (Task 6) |
| Reviewer rule checks | Not yet (#31) | #31 will persist per-run rule results | Consumed via port (Task 6) |
| Live channel | Yes | `change_log` triggers -> `cdc.Poller` -> `Broadcaster` -> `GET /api/v1/events` SSE; frontend `event-transport.ts` | Reuse; new payload `kind` (Task 3, 10) |

## Global Constraints

- Branch `feat/32-workflow-plan-data`, created from `feat/19-orchestrator-workflow` (NOT main). The PR targets `feat/19-orchestrator-workflow`. English branch name and commit messages.
- Conventional commits (`feat:`, `test:`, `docs:`, `chore:`). NEVER add AI attribution anywhere (commits, PR body, comments, code, issues). Overrides any default trailer.
- All app state stays under `~/.delegient` (`DELEGIENT_DATA_DIR` overridable). No writes to OS app-data dirs.
- The daemon is the source of truth; the UI only draws. No derived/display status is stored: node state is derived at read time. The segment table is an append-only observation log of derived transitions (needed because history cannot be re-derived), never read as current status.
- CDC comes only from DB triggers into `change_log` (AGENTS.md); no manual emission from store methods. Do not modify merged migrations; create with `npm run migration:create -- workflow_plan` and append the ID/filename to `shippedMigrations` in `backend/internal/storage/sqlite/migrate_burned_versions_test.go`.
- Do not hand-edit `storage/sqlite/gen/*`: edit `queries/*.sql` and run `npm run sqlc`. After DTO/operation changes run `npm run api` and commit `openapi.yaml` + `frontend/src/api/schema.ts`; add a `schemaNames` entry in `specgen/build.go` for every new named type.
- Tests: `cd backend && go test ./...`, `npm run lint`, `npm run frontend:typecheck`. No network in tests; use fakes/`httptest`.
- CLI stays a thin client; this plan adds no CLI (plan writes go over HTTP; #29 wraps them).
- No user-facing strings here (labels belong to #33/#34 via #11 translations); the API returns enums, never prose.

## Coordinator decisions (binding, from the person on 2026-12-09)

- **One single PR** for the whole of #32 (do not split into 32a/32b).
- **Overrun alert at 2× the estimate:** a worker is flagged when its real work time reaches twice the orchestrator's estimate (replace the 1.5 placeholder; name the constant `OverrunFactor = 2.0`).
- **Stopped time (decided):** a planned update/restart replaces the daemon in seconds while agents keep running: count time normally, no gap. When agents are stopped (full quit "Quit Delegient Completely", unexpected exit after the supervisor grace period, system sleep or shutdown), record a time segment with state `stopped`: it is drawn as «Detenido» but is excluded from every total (worker work, waits, issue total, parallel factor). Only worked time counts. Tests: `TestStoppedSegmentExcludedFromTotals`, `TestPlannedRestartKeepsCounting`.

## Review Focus

1. Plan re-submitted (`PUT`) after workers started: bindings, segments and estimates of existing nodes must survive; removing a node that has a worker or segments is a 409, not a silent delete.
2. Dependency cycle, self-dependency, duplicate sub-issue number, dependency on an unknown node: 400 `WORKFLOW_PLAN_INVALID`, nothing persisted.
3. Event storm: a streaming worker emits `session_updated` per message; the Tracker must write nothing (no segment, no `updated_at` bump, no CDC event) when the node fingerprint is unchanged.
4. Worker session archived/deleted/exited: node keeps its history, state `terminated`/`failed`, open segment is closed; deleting the session row must not cascade-delete the node (`ON DELETE SET NULL`).
5. Daemon restart mid-plan: plan and open segments read back identical; reconcile re-derives and only writes on change; negative/zero durations clamp to 0 and two events with the same timestamp keep a stable order.

---

## File Structure

Create:
- `backend/internal/domain/workflow.go` - IDs, enums, `WorkflowPlan`, `WorkflowNode`, segment and aggregate types, `ParseIssueNumber`.
- `backend/internal/domain/workflow_state.go` - pure `DeriveNodeState`, `DeriveReviewerState`, `AggregateTime`.
- `backend/internal/storage/sqlite/migrations/<id>_workflow_plan.sql` - tables, indexes, CDC triggers.
- `backend/internal/storage/sqlite/queries/workflow.sql` - sqlc queries.
- `backend/internal/storage/sqlite/store/workflow_store.go` (+ `_test.go`).
- `backend/internal/service/workflow/{service.go,tracker.go,reader.go,service_test.go,tracker_test.go,reader_test.go}`.
- `backend/internal/httpd/controllers/workflow.go` (+ `_test.go`) and DTOs in `controllers/dto.go`.
- `backend/internal/storage/sqlite/migrations/<id>_session_tool_calls_and_servers.sql`, `queries/session_tool_calls.sql`, `store/session_tool_call_store.go`.
- `frontend/src/renderer/lib/workflow-plan.ts` (query keys) and a test.

Modify: `queries/usage.sql` (per-session totals), `cli/hooks.go` + `adapters/agent/claudecode/hooks.go` (tool-call facts), `previewserver/manager.go` (server run recorder), `httpd/api.go`, `httpd/apispec/specgen/build.go`, `backend/internal/daemon/*wiring*.go`, `frontend/src/renderer/lib/event-transport.ts`, `docs/STATUS.md`, `docs/architecture.md`.

## Public contract for #33 / #34 (frozen by this plan)

Routes (all under `/api/v1`):

| Method + path | Operation id | Used by |
|---|---|---|
| `GET /sessions/{sessionId}/workflow-plan` | `getSessionWorkflowPlan` | #33 tab (404 `WORKFLOW_PLAN_NOT_FOUND` = no tab yet) |
| `GET /workflow-plans/{planId}` | `getWorkflowPlan` | #33/#34 |
| `GET /workflow-plans?projectId=` | `listWorkflowPlans` | #33 |
| `GET /workflow-plans/{planId}/time` | `getWorkflowPlanTime` | #34 Tiempo tabs + Gantt |
| `PUT /workflow-plans` | `putWorkflowPlan` | orchestrator via #29 |
| `GET /sessions/{sessionId}/tool-calls?kind=command\|skill\|mcp&limit=&before=` | `listSessionToolCalls` | #34 Actividad |
| `GET /sessions/{sessionId}/servers` | `listSessionServers` | #34 Actividad |

Live event: existing SSE `GET /api/v1/events`, frame `event: session_updated`, payload
`{"kind":"workflow_plan","planId":"<id>","projectId":"<id>","issueNumber":<int>}` (the `change_log.session_id` is the orchestrator session id). No new `event_type`, so no `change_log` CHECK rebuild (precedent: `kind:"model_catalog"`, migration 0150). The client refetches the plan (and time) on this event; running clocks are drawn client-side from `serverNow` + open segment `startedAt`.

`WorkflowPlanResponse` JSON (camelCase, timestamps RFC3339):
```json
{"plan":{"id":"","projectId":"","orchestratorSessionId":"","status":"planning|running|syncing|ready|integrated|abandoned",
 "issue":{"number":0,"url":"","title":"","branch":""},"defaultBranch":"main",
 "finalPr":{"url":"","number":0,"state":"draft|open|merged|closed","ci":"unknown|pending|passing|failing","mergeability":"","reviewDecision":""},
 "estimateSeconds":null,"startedAt":null,"finishedAt":null,"serverNow":"","updatedAt":"",
 "nodes":[{"id":"","kind":"worker|sync|e2e","position":0,
  "subIssue":{"number":0,"url":"","title":""},"branch":"",
  "state":"waiting_deps|queued|working|waiting_ci|in_review|fixing|waiting_human|ready_to_integrate|integrated|failed|terminated",
  "stateSince":"","workerSessionId":null,"agent":"","model":"","effort":"",
  "dependsOn":["nodeId"],"dependencies":[{"nodeId":"","state":"","integrated":false}],
  "pr":{"url":"","number":0,"state":"","ci":"","mergeability":"","reviewDecision":"","targetBranch":"","integrable":{"ci":true,"approved":true,"noConflicts":true,"checksRan":true}},
  "reviewer":{"reviewId":"","agent":"","state":"waiting_pr|reviewing|approved|changes_requested","rounds":[
     {"runId":"","round":1,"commit":"","status":"","verdict":"approved|changes_requested|comment|","body":"","createdAt":"",
      "ruleChecks":[{"id":"AGENTS.md:57","kind":"project|builtin","source":"AGENTS.md","sourceLine":57,"text":"","status":"pending|passed|failed"}]}],
     "ruleChecksAvailable":false},
  "estimateSeconds":null,
  "timing":{"workSeconds":0,"waitSeconds":0,"reworkSeconds":0,"elapsedSeconds":0,"overrun":false},
  "usage":{"available":true,"uncachedInputTokens":0,"cacheReadTokens":0,"cacheWriteTokens":0,"outputTokens":0,"cacheHitRatio":0.0,"costNanos":0,"costKind":"reported|calculated|none"}}],
 "totals":{"issueElapsedSeconds":0,"agentWorkSeconds":0,"waitSeconds":0,"reworkSeconds":0,"parallelFactor":0.0,"estimateSeconds":null,"overrun":false,"usage":{"...same shape..."}}}}
```
`GET .../time` returns `{"serverNow":"","segments":[{"id":0,"nodeId":"","subjectKind":"worker|reviewer","subjectId":"","state":"","startedAt":"","endedAt":null}],"perNode":[{"nodeId":"","workSeconds":0,"waitSeconds":0,"reworkSeconds":0,"elapsedSeconds":0}],"totals":{...}}` (open segments have `endedAt:null`).

Relation to #31 (reconciled by the coordinator, binding): #31 adds `ReviewRun.RuleChecks []domain.ReviewRuleCheck` (JSON `ruleChecks`; fields `id`, `kind` `project|builtin`, `source`, `sourceLine`, `text`, `status` `pending|passed|failed`) and the helpers `FailedRules()` / `RulesAllPassed()`. This plan reuses that type and those JSON names unchanged; it does NOT define its own rule-check type or a reader port: it reads `RuleChecks` from the review runs it already loads. A run with an empty `ruleChecks` (created before #31, or #31 not merged yet) is returned with `ruleChecksAvailable:false` and is not treated as a failed review.

---

### Task 1: Domain types, issue-number parsing, state derivation

**Files:**
- Create: `backend/internal/domain/workflow.go`, `backend/internal/domain/workflow_state.go`
- Test: `backend/internal/domain/workflow_state_test.go`

**Interfaces:**
- Produces:
  - `type WorkflowPlanID string`, `type WorkflowNodeID string`
  - `type WorkflowNodeKind string` (`WorkflowNodeWorker`, `WorkflowNodeSync`, `WorkflowNodeE2E`)
  - `type WorkflowNodeState string` consts: `NodeWaitingDeps, NodeQueued, NodeWorking, NodeWaitingCI, NodeInReview, NodeFixing, NodeWaitingHuman, NodeReadyToIntegrate, NodeIntegrated, NodeFailed, NodeTerminated`; methods `IsWork() bool` (working, fixing), `IsRework() bool` (fixing), `IsWait() bool` (waiting_deps, queued, waiting_ci, in_review, waiting_human, ready_to_integrate).
  - `type WorkflowPlanStatus string`
  - `type NodeFacts struct { Session *Session; PRs []PRFacts; IssueBranch string; DepsIntegrated bool; HasDeps bool; ReviewRunning bool; ChangesRequested bool; ChecksRan bool }`
  - `func DeriveNodeState(f NodeFacts) WorkflowNodeState`
  - `type WorkflowSegment struct { ID int64; NodeID WorkflowNodeID; SubjectKind string; SubjectID string; State string; StartedAt time.Time; EndedAt *time.Time }`
  - `type TimeAggregate struct { WorkSeconds, WaitSeconds, ReworkSeconds, ElapsedSeconds int64 }`
  - `func AggregateTime(segs []WorkflowSegment, now time.Time) TimeAggregate`
  - `const OverrunWarnRatio = 1.5`; `func Overrun(workSeconds int64, estimate *int64) bool`
  - `func ParseIssueNumber(id IssueID) (int, bool)`
  - `uses `domain.ReviewRuleCheck` from #31 (do not redefine it)`
- Consumes: existing `domain.Session`, `domain.PRFacts`, `domain.SessionStatus` values.

- [ ] **Step 1: Write failing tests** in `workflow_state_test.go`: table test `TestDeriveNodeState` with rows `{no session, deps pending} -> waiting_deps`; `{no session, deps ok} -> queued`; `{Status working, no PR} -> working`; `{PR open into IssueBranch, ci pending} -> waiting_ci`; `{ci_failed, activity working} -> fixing`; `{changes_requested, activity working} -> fixing`; `{review pending, ReviewRunning} -> in_review`; `{needs_input} -> waiting_human`; `{approved, ci passing, mergeable, ChecksRan} -> ready_to_integrate`; `{PR merged into IssueBranch} -> integrated`; `{PR merged into a branch other than IssueBranch} -> not integrated`; `{IsTerminated, no merged PR} -> terminated`; `{Status exited} -> failed`. `TestAggregateTime`: open segment counted to `now`, `fixing` counted in both `WorkSeconds` and `ReworkSeconds`, waits split, `EndedAt < StartedAt` clamps to 0. `TestOverrun`: 90 s work vs estimate 60 -> true at ratio 1.5 boundary (`>`), nil estimate -> false. `TestParseIssueNumber`: `"41"`, `"#41"`, `"https://github.com/o/r/issues/41"` -> 41; `""`, `"abc"` -> false.
- [ ] **Step 2: Run** `cd backend && go test ./internal/domain/ -run 'TestDeriveNodeState|TestAggregateTime|TestOverrun|TestParseIssueNumber' -v` -> FAIL (undefined).
- [ ] **Step 3: Implement** the types and functions above. `DeriveNodeState` reads `Session.Status`, `Session.IsTerminated`, `Session.Activity` and `PRFacts` whose target branch equals `IssueBranch` (sub-PR); verify the target-branch field name on `PRFacts` (migration 0004 `pr.target_branch`) before use and add it to `PRFacts` only if absent. Precedence: integrated > terminated/failed > waiting_human > fixing > in_review > ready_to_integrate > waiting_ci > working > queued/waiting_deps. Cross-check against #19 point 9: `ready_to_integrate` requires `ChecksRan`.
- [ ] **Step 4: Run** the same command -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend/internal/domain/workflow.go backend/internal/domain/workflow_state.go backend/internal/domain/workflow_state_test.go
git commit -m "feat(domain): add workflow plan types and node state derivation"
```

### Task 2: Migration, sqlc queries and store for plan, nodes, dependencies

**Files:**
- Create: `backend/internal/storage/sqlite/migrations/<id>_workflow_plan.sql` (via `npm run migration:create -- workflow_plan`), `queries/workflow.sql`, `store/workflow_store.go`
- Modify: `migrate_burned_versions_test.go` (append ID + filename), regenerated `gen/*`
- Test: `store/workflow_store_test.go`

**Interfaces:**
- Produces (on `*store.Store`):
  - `UpsertWorkflowPlan(ctx, in domain.WorkflowPlanInput) (domain.WorkflowPlan, error)` - idempotent by `(project_id, issue_number)`; replaces node set per rules below.
  - `GetWorkflowPlan(ctx, id domain.WorkflowPlanID) (domain.WorkflowPlan, error)` (`domain.ErrNotFound` style used in sibling stores)
  - `GetWorkflowPlanByOrchestrator(ctx, sessionID domain.SessionID) (domain.WorkflowPlan, error)` (newest non-abandoned)
  - `ListWorkflowPlans(ctx, projectID domain.ProjectID) ([]domain.WorkflowPlan, error)`
  - `BindNodeWorker(ctx, nodeID domain.WorkflowNodeID, sessionID domain.SessionID) error`
  - `ListActiveNodesForProject(ctx, projectID domain.ProjectID) ([]domain.WorkflowNode, error)`; `FindNodeByWorker(ctx, sessionID) (domain.WorkflowNode, bool, error)`
- Schema: `workflow_plans(id PK, project_id FK projects, orchestrator_session_id FK sessions ON DELETE SET NULL, issue_number, issue_url, issue_title, issue_branch, default_branch, final_pr_url, status, estimate_seconds NULL, started_at NULL, finished_at NULL, created_at, updated_at, UNIQUE(project_id, issue_number))`; `workflow_nodes(id PK, plan_id FK CASCADE, kind, position, sub_issue_number, sub_issue_url, sub_issue_title, branch, worker_session_id FK sessions ON DELETE SET NULL, estimate_seconds NULL, fingerprint TEXT, state_cache_note NOT PRESENT, created_at, updated_at, UNIQUE(plan_id, sub_issue_number))`; `workflow_node_deps(node_id FK CASCADE, depends_on_node_id FK CASCADE, PRIMARY KEY(node_id, depends_on_node_id), CHECK(node_id <> depends_on_node_id))`. The reviewer relation is NOT a column (join `review.session_id = workflow_nodes.worker_session_id`). `fingerprint` is an opaque change-detector, not a status.

- [ ] **Step 1: Write failing tests** in `workflow_store_test.go` (use the existing sqlite test helper in `storage/sqlite/sqlitetest`): `TestUpsertWorkflowPlanRoundTrip` (plan with 3 nodes, deps `c->a`, `c->b`; read back equal, deps ordered by position); `TestUpsertWorkflowPlanIdempotentKeepsBinding` (bind worker to node a, re-upsert same plan with changed estimate: binding kept, estimate updated, node IDs stable); `TestUpsertWorkflowPlanRemoveBoundNodeConflicts` (returns `domain.ErrWorkflowNodeInUse`); `TestUpsertWorkflowPlanRejectsCycle` (a->b->a returns `domain.ErrWorkflowPlanInvalid`, tables unchanged); `TestWorkflowPlanSurvivesReopen` (close DB, reopen same file via the helper, plan equal); `TestSessionDeleteKeepsNode` (delete worker session row: node remains with `WorkerSessionID == ""`).
- [ ] **Step 2: Run** `cd backend && go test ./internal/storage/sqlite/store/ -run 'WorkflowPlan|SessionDeleteKeepsNode' -v` -> FAIL.
- [ ] **Step 3: Implement** migration (goose Up/Down, `-- +goose StatementBegin` blocks like 0012), write `queries/workflow.sql`, run `npm run sqlc`, implement the store methods in one transaction each. Cycle check lives in `domain.ValidateWorkflowPlanInput(in) error` (add to `workflow.go`, with its own table test in `workflow_state_test.go`); duplicate sub-issue numbers and unknown dependency keys also return `ErrWorkflowPlanInvalid`. Deps in the input are keyed by `subIssueNumber`.
- [ ] **Step 4: Run** the command above plus `go test ./internal/storage/sqlite/ -run Migrat -v` (burned-versions test) -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend/internal/storage/sqlite backend/internal/domain
git commit -m "feat(storage): persist workflow plans, nodes and dependencies"
```

### Task 3: CDC triggers for plan changes

**Files:**
- Modify: the Task 2 migration (same unreleased file; if it was already committed on this branch only, edit it; it has not shipped)
- Test: `backend/internal/storage/sqlite/store/workflow_cdc_test.go`

**Interfaces:**
- Produces: AFTER INSERT/UPDATE triggers on `workflow_plans`, `workflow_nodes`, `workflow_node_deps` (INSERT/DELETE), `workflow_time_segments` (Task 4 adds the table; add its triggers there) inserting into `change_log (project_id, session_id, event_type, payload, created_at)` with `event_type='session_updated'`, `session_id = plan.orchestrator_session_id`, payload `json_object('kind','workflow_plan','planId',…,'projectId',…,'issueNumber',…)`. Same shape as `agent_model_catalog_cdc_*` in migration 0150.

- [ ] **Step 1: Write failing tests**: `TestWorkflowPlanInsertEmitsCDC` (one `change_log` row, `event_type='session_updated'`, `json_extract(payload,'$.kind')='workflow_plan'`, planId matches), `TestWorkflowNodeBindEmitsCDC`, `TestNoCDCWhenNodeUnchanged` (re-upsert identical plan: zero new rows, so UPDATE triggers use `WHEN OLD.x IS NOT NEW.x` per column).
- [ ] **Step 2: Run** `cd backend && go test ./internal/storage/sqlite/store/ -run 'WorkflowCDC|EmitsCDC|NoCDC' -v` -> FAIL.
- [ ] **Step 3: Add triggers** to the migration; `change_log.project_id` is NOT NULL so nodes/deps triggers join through `workflow_plans`.
- [ ] **Step 4: Run** -> PASS; also `go test ./internal/cdc/... ./internal/httpd/ -run Events` -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend/internal/storage/sqlite
git commit -m "feat(storage): emit workflow_plan change events from triggers"
```

### Task 4: Time segment table and store

**Files:**
- Modify: the workflow migration (add table + triggers), `queries/workflow.sql`, `store/workflow_store.go`
- Test: `store/workflow_store_test.go`

**Interfaces:**
- Schema: `workflow_time_segments(id INTEGER PK AUTOINCREMENT, plan_id FK CASCADE, node_id FK CASCADE NULL, subject_kind TEXT CHECK IN ('worker','reviewer'), subject_id TEXT, state TEXT, started_at TIMESTAMP, ended_at TIMESTAMP NULL)`; partial unique index `ON (node_id, subject_kind) WHERE ended_at IS NULL` (at most one open segment per node+subject).
- Produces (on `*store.Store`):
  - `TransitionNodeSegment(ctx, nodeID domain.WorkflowNodeID, subjectKind, subjectID, state string, at time.Time, fingerprint string) (changed bool, err error)` - in one tx: if fingerprint equals the stored one return `false` with no write; else update fingerprint, and if the state differs from the open segment's close it at `max(at, startedAt)` and open the new one; bumps `workflow_nodes.updated_at` (fires CDC via trigger).
  - `CloseOpenSegments(ctx, nodeID, at time.Time) error`
  - `ListWorkflowSegments(ctx, planID domain.WorkflowPlanID) ([]domain.WorkflowSegment, error)` ordered by `started_at, id`.
  - `SetWorkflowPlanTimes(ctx, planID, startedAt, finishedAt *time.Time, status domain.WorkflowPlanStatus) error`

- [ ] **Step 1: Write failing tests**: `TestTransitionOpensThenClosesSegment`, `TestTransitionSameFingerprintWritesNothing` (assert `changed==false`, `change_log` count unchanged), `TestTransitionSameStateNewFingerprintKeepsSegment` (fingerprint changed, state same: no new segment but CDC fires), `TestTransitionClampsBackwardsTime`, `TestOnlyOneOpenSegmentPerNode` (direct insert of a second open segment fails on the partial index).
- [ ] **Step 2: Run** `cd backend && go test ./internal/storage/sqlite/store/ -run 'Transition|OpenSegment' -v` -> FAIL.
- [ ] **Step 3: Implement** queries (`npm run sqlc`) and store methods.
- [ ] **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend/internal/storage/sqlite
git commit -m "feat(storage): record per-node time segments"
```

### Task 5: Tracker (state derivation, segments, spawn binding, reconcile)

**Files:**
- Create: `backend/internal/service/workflow/tracker.go`
- Test: `backend/internal/service/workflow/tracker_test.go`

**Interfaces:**
- Consumes: `cdc.Event`, `cdc.Broadcaster.Subscribe(func(cdc.Event)) (unsubscribe func())`; Task 4 store methods; `domain.DeriveNodeState`.
- Produces:
  - `type TrackerStore interface { ActiveNodesForProject; FindNodeByWorker; BindNodeWorker; TransitionNodeSegment; CloseOpenSegments; GetWorkflowPlan; SetWorkflowPlanTimes }` (the exact method set from Tasks 2/4)
  - `type SessionFactsReader interface { NodeFacts(ctx context.Context, node domain.WorkflowNode, plan domain.WorkflowPlan) (domain.NodeFacts, domain.SessionRecord, error) }` (adapter over the session read model and `review_run`)
  - `func NewTracker(store TrackerStore, facts SessionFactsReader, clock func() time.Time, log *slog.Logger) *Tracker`
  - `func (t *Tracker) Handle(ctx context.Context, e cdc.Event)`; `func (t *Tracker) Reconcile(ctx context.Context) error`; `func (t *Tracker) Start(ctx context.Context, sub interface{ Subscribe(func(cdc.Event)) func() }) (stop func())`

- [ ] **Step 1: Write failing tests** with fakes: `TestHandleIgnoresWorkflowPlanEvents` (payload `kind=workflow_plan` -> store untouched; prevents a trigger loop); `TestSessionCreatedBindsNodeByIssue` (session with `IssueID "#41"` + plan node 41 in same project -> `BindNodeWorker` called once; a session in another project or with no match -> not called); `TestPRMergedIntoIssueBranchTransitionsToIntegrated`; `TestChangesRequestedTransitionsToFixing`; `TestEventStormWritesOnce` (500 identical `session_updated` events -> one `TransitionNodeSegment` call that reports `changed`, rest short-circuit via unchanged fingerprint; assert fingerprint is computed from state + PR/CI/review/rounds, not timestamps); `TestReconcileClosesSegmentsOfTerminatedSession`; `TestPlanFinishedWhenAllNodesIntegratedAndFinalPRMerged` (sets `finished_at` and status `integrated`).
- [ ] **Step 2: Run** `cd backend && go test ./internal/service/workflow/ -run 'Handle|Reconcile|EventStorm' -v` -> FAIL.
- [ ] **Step 3: Implement.** `Handle` resolves affected nodes from `e.SessionID` (worker session or orchestrator session) and, for `review_run_*`, via `FindNodeByWorker(e.SessionID)`; per-plan mutex serialises; reviewer segments use `subjectKind="reviewer"` with state `reviewing` while a run is `queued|launching|running`. Fingerprint = sha256 of `state|pr url+state+ci+mergeability+reviewDecision|latest run id+status+verdict|depsIntegrated`. Sets `plan.started_at` on the first non-waiting state. `Reconcile` runs once at daemon start (re-derive every active node; write only on change).
- [ ] **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend/internal/service/workflow
git commit -m "feat(workflow): track node state and time segments from change events"
```

### Task 6: Plan read model (assembly service)

**Files:**
- Create: `backend/internal/service/workflow/reader.go`
- Test: `backend/internal/service/workflow/reader_test.go`

**Interfaces:**
- Consumes: Task 2/4 reads; session read model (`service/session`); `review`/`review_run` reads (`store/review_store.go`: list runs by session); `usage` totals (Task 7); `ReviewRun.RuleChecks` (#31).
- Produces:
  - Rule checks come from `ReviewRun.RuleChecks` (#31); no extra port.
  - `type UsageTotalsReader interface { SessionUsageTotals(ctx context.Context, ids []domain.SessionID) (map[domain.SessionID]domain.SessionUsageTotals, error) }`
  - `type PlanView struct{...}` mirroring `WorkflowPlanResponse` (domain-level; controllers map to DTOs)
  - `func (s *Service) PlanForSession(ctx, sessionID domain.SessionID) (PlanView, error)`; `PlanByID`; `ListPlans`; `Time(ctx, planID) (TimeView, error)`

- [ ] **Step 1: Write failing tests**: `TestPlanViewDependencyChips` (node c depends on a,b; a integrated -> `dependencies` carry state + `integrated`), `TestRoundsNumberedPerReviewerAscending` (review runs -> `round` 1..n with `commit = target_sha`), `TestRuleChecksLegacyRun` (run without rule checks -> `ruleChecks:[]`, `ruleChecksAvailable:false`, not counted as a failed review), `TestRuleChecksAttached` (run with #31 rule checks -> passed through unchanged), `TestTotalsSumNodes` (issue totals = sum of node timing; `parallelFactor = agentWorkSeconds / issueElapsedSeconds`, 0 when elapsed is 0), `TestUsageUnavailableForReviewer`, `TestIntegrableConditions` (ci passing + approved + no conflicts + `checksRan`; no checks ran -> `integrable.checksRan=false`), `TestPlanSurvivesTerminatedWorker` (session archived -> node still returned with state `terminated`).
- [ ] **Step 2: Run** `cd backend && go test ./internal/service/workflow/ -run 'PlanView|Rounds|RuleChecks|Totals|Integrable' -v` -> FAIL.
- [ ] **Step 3: Implement** the read service (no caching, derived state computed here with `domain.DeriveNodeState`, `stateSince` = open segment `startedAt`, `serverNow` from the injected clock).
- [ ] **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend/internal/service/workflow
git commit -m "feat(workflow): assemble plan read model"
```

### Task 7: Per-session usage totals (tokens with/without cache, cost)

**Files:**
- Modify: `backend/internal/storage/sqlite/queries/usage.sql`, `store/usage_store.go`, `domain/usage.go`
- Test: `store/usage_store_test.go`

**Interfaces:**
- Produces: `type SessionUsageTotals struct { UncachedInputTokens, CacheReadTokens, CacheWriteTokens, OutputTokens int64; CostNanos int64; CostKind string }` (`reported|calculated|none`, from `measurement_kind` and whether events are priced); `(*Store).SessionUsageTotals(ctx, ids []domain.SessionID) (map[domain.SessionID]domain.SessionUsageTotals, error)`; `(*SummaryReader).SessionUsageTotals` delegating. Query: `SumSessionUsageTotals` with `sqlc.slice('session_ids')`, reusing the cache-write expression from `queries/usage.sql:~799`. `UsageTotalsReader` in Task 6 is satisfied by it.

- [ ] **Step 1: Write failing tests**: `TestSessionUsageTotalsSeparatesCacheBuckets` (fixture events with uncached 100, cache read 40, cache write 10, output 20, priced 5_000_000 nanos -> exact values; `cacheHitRatio` is computed in the reader as `cacheRead / (cacheRead + uncached + cacheWrite)`); `TestSessionUsageTotalsUnpricedIsNone` (no costs -> `CostKind "none"`, `CostNanos 0`); `TestSessionUsageTotalsEmptyIDs` (returns empty map without a query).
- [ ] **Step 2: Run** `cd backend && go test ./internal/storage/sqlite/store/ -run SessionUsageTotals -v` -> FAIL.
- [ ] **Step 3: Implement** query + store method; `npm run sqlc`.
- [ ] **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend/internal/storage/sqlite backend/internal/domain/usage.go backend/internal/service/usage
git commit -m "feat(usage): sum tokens and cost per session"
```

### Task 8: Plan write service and validation

**Files:**
- Create: `backend/internal/service/workflow/service.go`
- Test: `backend/internal/service/workflow/service_test.go`

**Interfaces:**
- Produces: `type PutPlanInput struct { ProjectID domain.ProjectID; OrchestratorSessionID domain.SessionID; IssueNumber int; IssueURL, IssueTitle, IssueBranch, DefaultBranch, FinalPRURL string; EstimateSeconds *int64; Status domain.WorkflowPlanStatus; Nodes []PutNodeInput }`; `type PutNodeInput struct { Kind domain.WorkflowNodeKind; SubIssueNumber int; SubIssueURL, SubIssueTitle, Branch string; EstimateSeconds *int64; DependsOn []int }` (dependencies by sub-issue number); `func (s *Service) PutPlan(ctx, in PutPlanInput) (PlanView, error)`.
- Rules: orchestrator session must exist, have `Kind == KindOrchestrator` and belong to `ProjectID` (else `apierr.Invalid("WORKFLOW_PLAN_INVALID", ...)`); estimates >= 0; at most 200 nodes; at most one `sync` node.

- [ ] **Step 1: Write failing tests**: `TestPutPlanRejectsWorkerSessionAsOrchestrator`, `TestPutPlanRejectsCycleAndUnknownDep`, `TestPutPlanRejectsNegativeEstimate`, `TestPutPlanRemovingBoundNodeIs409` (maps `ErrWorkflowNodeInUse` to `apierr` conflict `WORKFLOW_NODE_IN_USE`), `TestPutPlanBindsAlreadyRunningWorkers` (a session with matching `IssueID` already exists in the project -> bound immediately, so a plan created after spawn still links).
- [ ] **Step 2: Run** `cd backend && go test ./internal/service/workflow/ -run PutPlan -v` -> FAIL.
- [ ] **Step 3: Implement** `PutPlan` over the store and, after the upsert, one `Reconcile` pass for that plan so the first segment is written.
- [ ] **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend/internal/service/workflow
git commit -m "feat(workflow): validate and store orchestrator plans"
```

### Task 9: HTTP API, OpenAPI, daemon wiring

**Files:**
- Create: `backend/internal/httpd/controllers/workflow.go`
- Modify: `controllers/dto.go`, `httpd/api.go` (controller + `Deps` fields), `httpd/apispec/specgen/build.go` (operations + `schemaNames`), `backend/internal/daemon/*_wiring.go` (construct service, `Tracker.Reconcile` at start, `Tracker.Start(ctx, broadcaster)` stopped on shutdown), regenerated `openapi.yaml`, `frontend/src/api/schema.ts`
- Test: `controllers/workflow_test.go`; existing `apispec/parity_test.go`

**Interfaces:**
- Consumes: Task 6/8 services.
- Produces: the routes in "Public contract" for plans (`getSessionWorkflowPlan`, `getWorkflowPlan`, `listWorkflowPlans`, `getWorkflowPlanTime`, `putWorkflowPlan`). DTOs: `WorkflowPlanResponse`, `WorkflowNodeResponse`, `WorkflowReviewerResponse`, `WorkflowRoundResponse`, `WorkflowRuleCheckResponse`, `WorkflowUsageResponse`, `WorkflowTimeResponse`, `PutWorkflowPlanRequest`. Errors: `WORKFLOW_PLAN_NOT_FOUND` (404), `WORKFLOW_PLAN_INVALID` (400), `WORKFLOW_NODE_IN_USE` (409); unwired -> `apispec.NotImplemented`.

- [ ] **Step 1: Write failing tests** with `httptest` and fake services: `TestGetSessionWorkflowPlan404`, `TestGetSessionWorkflowPlanJSONShape` (assert the exact keys from the contract: `plan.nodes[0].reviewer.rounds[0].ruleChecks`, `serverNow`, `timing.overrun`, `usage.costKind`), `TestPutWorkflowPlanInvalid400`, `TestPutThenGetRoundTrip`, `TestTimeResponseOpenSegmentHasNullEndedAt`.
- [ ] **Step 2: Run** `cd backend && go test ./internal/httpd/... -run 'Workflow|RouteSpecParity' -v` -> FAIL.
- [ ] **Step 3: Implement** controller, DTO mapping, operations in `build.go`, wiring; run `npm run api`; commit generated files.
- [ ] **Step 4: Run** `cd backend && go test ./internal/httpd/... ./internal/daemon/... && cd .. && npm run frontend:typecheck` -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend/internal/httpd backend/internal/daemon frontend/src/api/schema.ts
git commit -m "feat(api): serve workflow plans and time segments"
```

### Task 10: Tool-call recorder (commands, skills, MCP) for TUI sessions, plus API

Separable PR candidate (see Risks R1).

**Files:**
- Create: migration `<id>_session_tool_calls.sql`, `queries/session_tool_calls.sql`, `store/session_tool_call_store.go`, `controllers/workflow_activity.go`
- Modify: `cli/hooks.go`, `adapters/agent/claudecode/hooks.go` (forward capped tool input/response), hook ingestion in `service/hookprocess` or the activity-signal path (locate with `grep -rn ToolUseID backend/internal`), `specgen/build.go`, `dto.go`
- Test: `store/session_tool_call_store_test.go`, `cli/hooks_test.go`, `controllers/workflow_activity_test.go`

**Interfaces:**
- Schema: `session_tool_calls(id INTEGER PK, session_id FK CASCADE, tool_use_id TEXT, kind CHECK IN ('command','skill','mcp','tool'), name TEXT, mcp_server TEXT, summary TEXT, command TEXT (<=4 KiB), output_excerpt TEXT (head+tail <=16 KiB), exit_code INTEGER NULL, failed INTEGER, started_at, ended_at NULL, UNIQUE(session_id, tool_use_id))`.
- Produces: `domain.ToolCall`; `(*Store).UpsertToolCall(ctx, domain.ToolCall) error`; `(*Store).ListToolCalls(ctx, sessionID, kind string, before time.Time, limit int) ([]domain.ToolCall, error)`; `func ClassifyTool(toolName string, input []byte) (kind, server, name string)` in `domain` (`Bash`->command; `Skill`->skill with `input.skill`; `mcp__<server>__<tool>`->mcp). Route `GET /sessions/{sessionId}/tool-calls`: for chat-mode sessions it maps `conversation_activities` (`command`, `mcp_tool`) read-only into the same `ToolCallResponse` (`id,kind,name,mcpServer,summary,command,output,outputTruncated,exitCode,failed,startedAt,endedAt,durationMs`); for TUI it reads the new table. The plain-language "what it does" line is NOT produced by the daemon (it is `summary`, the tool's own description when the agent supplies one; #34 may render fallback copy).
- Privacy: only `Bash` command text/response and tool names are kept; file contents and prompts from other tools are dropped; the same truncation constants as `maxActivityMetaLen` in `cli/hooks.go`.

- [ ] **Step 1: Write failing tests**: `TestClassifyTool` (`mcp__github__create_issue` -> mcp/github/create_issue; `Skill` with `{"skill":"brainstorming"}` -> skill/brainstorming; `Bash` -> command), `TestUpsertToolCallMergesPostIntoPre` (PreToolUse then PostToolUse with same `tool_use_id` -> one row with exit code and `ended_at`), `TestOutputExcerptKeepsHeadAndTail`, `TestHookForwardsBashResponseButNotFileBodies`, `TestListToolCallsChatSessionUsesConversationActivities`, `TestListToolCallsPagination`.
- [ ] **Step 2: Run** `cd backend && go test ./internal/domain/ ./internal/storage/sqlite/store/ ./internal/cli/ ./internal/httpd/controllers/ -run 'ToolCall|ClassifyTool|Hook' -v` -> FAIL.
- [ ] **Step 3: Implement** table, store, classifier, hook forwarding for claude-code (other harnesses record `tool` name only until verified), controller + OpenAPI (`listSessionToolCalls`); `npm run sqlc && npm run api`.
- [ ] **Step 4: Run** the same command plus `go test ./internal/httpd/...` -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend frontend/src/api/schema.ts
git commit -m "feat(activity): record commands, skills and MCP calls per session"
```

### Task 11: Server-run history

**Files:**
- Create: migration `<id>_session_server_runs.sql` (separate file from Task 10), `store/session_server_store.go`
- Modify: `previewserver/manager.go` (optional `Recorder` interface called on start and on exit/stop), daemon wiring, `controllers/workflow_activity.go`, `specgen/build.go`, `dto.go`
- Test: `store/session_server_store_test.go`, `previewserver/manager_test.go`

**Interfaces:**
- Schema: `session_server_runs(id INTEGER PK, session_id FK CASCADE, port INTEGER, url TEXT, command TEXT, started_at, stopped_at NULL, exit_reason TEXT)`.
- Produces: `previewserver.Recorder { ServerStarted(ctx, domain.SessionServerRun) (id int64, err error); ServerStopped(ctx, id int64, at time.Time, reason string) error }`; route `GET /sessions/{sessionId}/servers` -> `{"servers":[{"id":0,"port":0,"url":"","command":"","running":true,"startedAt":"","stoppedAt":null}]}` (`running` = no `stoppedAt`).

- [ ] **Step 1: Write failing tests**: `TestManagerRecordsStartAndStop` (fake recorder sees start then stop with reason `stopped|exited`), `TestRecorderErrorDoesNotFailStart`, `TestListServersNewestFirst`, `TestStaleRunsClosedOnDaemonStart` (rows with `stopped_at NULL` and no live process are closed with reason `daemon_restart` via the existing reap path).
- [ ] **Step 2: Run** `cd backend && go test ./internal/previewserver/ ./internal/storage/sqlite/store/ -run 'Server' -v` -> FAIL.
- [ ] **Step 3: Implement** recorder hook, store, controller, OpenAPI; `npm run sqlc && npm run api`.
- [ ] **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit**
```bash
git add backend frontend/src/api/schema.ts
git commit -m "feat(preview): keep history of servers the daemon started"
```

### Task 12: Frontend live-update plumbing, docs, full verification

**Files:**
- Create: `frontend/src/renderer/lib/workflow-plan.ts` (`export const workflowPlanQueryKey = (planId: string) => ["workflow-plan", planId] as const`, `workflowSessionPlanQueryKey = (sessionId: string) => ["workflow-plan", "session", sessionId] as const`), `workflow-plan.test.ts`
- Modify: `frontend/src/renderer/lib/event-transport.ts` (next to the `model_catalog` branch, ~line 484: when `payload.kind === "workflow_plan"` and `payload.planId` is a string, batch-invalidate `["workflow-plan"]` prefix; no workspace refetch needed), `event-transport.test.ts`; `docs/STATUS.md`, `docs/architecture.md` (schema + CDC sections: new tables, `kind:"workflow_plan"`)

**Interfaces:**
- Produces: the query keys above (consumed by #33/#34 hooks, which call the generated client for the routes in the contract).

- [ ] **Step 1: Write failing tests** in `event-transport.test.ts`: `invalidates workflow plan queries on a workflow_plan session_updated event` (feed an SSE frame `event: session_updated` with `{"kind":"workflow_plan","planId":"p1"}`, expect `invalidateQueries({queryKey:["workflow-plan"]})` once for a burst of 5 frames); `ignores other kinds` (no invalidation).
- [ ] **Step 2: Run** `cd frontend && npm test -- event-transport` (use the repo's configured test script; check `frontend/package.json`) -> FAIL.
- [ ] **Step 3: Implement** keys, transport branch, and docs updates.
- [ ] **Step 4: Run full verification:** `cd backend && go test ./... && go test -race ./internal/service/workflow/ ./internal/storage/sqlite/... ; cd .. && npm run lint && npm run frontend:typecheck && npm run sqlc && npm run api && git status --short` -> all pass and no uncommitted regenerated files.
- [ ] **Step 5: Commit**
```bash
git add frontend docs
git commit -m "feat(frontend): refetch workflow plans on daemon change events"
```

---

## Risks and open questions

- **R1 (split recommended):** Tasks 10 and 11 (recorders for TUI commands/skills/MCP/servers) touch the hook path and `previewserver` and are independent of the plan graph. Recommend delivering Tasks 1-9 + 12 as PR "32a" (satisfies the three acceptance criteria) and Tasks 10-11 as PR "32b" targeting `feat/19-orchestrator-workflow`, so #33 is not blocked by hook work.
- **R2:** Reviewer tokens are not recorded (no session row, `usage_bindings.session_id` FKs `sessions`). The API reports `usage.available=false` for reviewers. Recording them needs usage bindings keyed by review id: out of scope, proposed as a #4 follow-up.
- **R3:** Skills are only knowable for Claude Code TUI (the `Skill` tool name). Chat mode and other harnesses report none; MCP in chat mode comes from existing `conversation_activities`.
- **R4:** Servers started by an agent through plain commands (for example `npm run dev`) are not tracked, only Delegient-managed preview servers.
- **R5:** Time during daemon downtime is not distinguished: open segments keep counting wall time, so `workSeconds` may include periods the agent was dead until reconcile marks the session exited. Decision needed: add an `unobserved` state that reconcile inserts for gaps? (Plan assumes no.)
- **R6:** `OverrunWarnRatio = 1.5` is a placeholder for "se pasa mucho de lo estimado"; confirm the threshold.
- **R7:** Worker-to-node binding keys on `sessions.issue_id`; the stored format (`#41` vs URL) must be verified in `cli/spawn.go`/session service (Task 1 `ParseIssueNumber` tolerates both). Workers spawned without `--issue` never bind (the orchestrator prompt in #29 must always pass it).
- **R8:** #31 dependency: rule-check names are #31's (`id, kind, source, sourceLine, text, status pending|passed|failed`). If #31 is not merged yet when this lands, the field is absent and every run reports `ruleChecksAvailable:false`.
- **R9:** `feat/19-orchestrator-workflow` does not exist locally or on origin yet (only `main`); create it from `main` first if #29/#30 have not.
- **R10:** The node `sync` (Sincronizacion con main) and the final-PR/endpoint nodes are plan-level data (`kind:"sync"` node, `finalPr`), not worker nodes; whether the sync node is always present is the open UI decision in #19.
