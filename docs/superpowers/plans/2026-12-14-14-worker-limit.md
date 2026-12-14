# Per-project worker limit and spawn queue Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Each project caps how many workers run at once (1, 3, 5, 10, 20 or unlimited; default 5); spawns asked for by an orchestrator past the cap, or before their plan dependencies are merged, wait in a daemon-side queue and start on their own, visible on the board and in the Flujo de trabajo.

**Architecture:** A new `service/workerqueue` package owns admission (place check under a per-project lock with in-flight reservations), a SQLite-backed queue, and a dispatcher that re-evaluates a project's queue on CDC events, plan registration, config changes, startup and a periodic tick, then calls `Manager.Spawn` with the stored request. Sessions keep their current lifecycle: a queued task is not a session until it starts. The UI reads one endpoint per project and joins entries to workflow nodes by sub-issue number.

**Tech Stack:** Go daemon (chi controllers, SQLite + sqlc, CDC broadcaster), OpenAPI codegen (`npm run api`), React + TanStack Query, i18next (10 locales), Vitest.

**Spec:** `docs/superpowers/specs/2026-12-14-14-worker-limit-design.md`

## Global Constraints

- Allowed limits: 1, 3, 5, 10, 20, unlimited. Missing value = 5. Any other value is rejected by `ProjectConfig.Validate`.
- A worker occupies a place while `Kind == worker` and neither terminated (`IsTerminated` or status `terminated`) nor `merged`. Hibernated workers keep their place.
- Only orchestrator-asked spawns (`parentSessionId` is an orchestrator session) or explicit `whenFull: "queue"` requests can be queued. Everything else starts as today. Requests with attachments, non-worker kinds or no project are never queued.
- Dependencies gate only orchestrator-asked spawns whose `issueId` is a node of an active plan of that project.
- Agent-facing texts are English and exactly as written in this plan; they were approved with the spec. UI texts go through i18n in all 10 locales (`en es de fr ja ko pt-BR ru tr zh-CN`).
- No AI attribution in commits, PRs or merge messages. Code, branches and commits in English.
- Read `DESIGN.md` before any UI task; build from `components/ui/*` primitives.
- New migration via `npm run migration:create -- <name>` and append its version to `shippedMigrations` in `migrate_burned_versions_test.go`; regenerate with `npm run sqlc`; regenerate the API with `npm run api`.

## Review Focus

- Two orchestrator spawns arriving at the same instant with one place left must start one and queue the other (reservations under the project lock) — Task 4.
- Daemon restart with entries queued: entries survive and start once places free — Task 5.
- An orchestrator re-registers its plan without a node that is queued: the entry disappears without a notice — Task 5.
- Lowering the limit below the running count stops nothing and starts nothing until active < limit — Task 3.
- A queued entry whose start fails leaves the queue and the orchestrator is told, instead of retrying forever — Task 5.

---

### Task 1: Worker limit setting

**Files:**
- Modify: `backend/internal/domain/projectconfig.go` (field next to `AutoMergeSubPRs`, method, `Validate`)
- Test: `backend/internal/domain/projectconfig_worker_limit_test.go`
- Regenerate: `backend/internal/httpd/apispec/openapi.yaml`, `frontend/src/api/schema.ts`

**Interfaces:**
- Produces: `ProjectConfig.MaxParallelWorkers *int` with JSON `maxParallelWorkers,omitempty`; `0` means unlimited, nil means 5.
- Produces: `func (c ProjectConfig) WorkerLimit() (limit int, unlimited bool)`; `const DefaultMaxParallelWorkers = 5`; `var AllowedMaxParallelWorkers = []int{0, 1, 3, 5, 10, 20}`.

- [ ] **Step 1: Write failing tests** — `TestWorkerLimitDefaultsToFive` (nil → `5,false`), `TestWorkerLimitZeroIsUnlimited` (`0` → `0,true`), `TestWorkerLimitKeepsAllowedValues` (1,3,5,10,20), `TestValidateRejectsWorkerLimitOutsideTheList` (2, 7, -1, 21 → error naming `maxParallelWorkers`).
- [ ] **Step 2:** `cd backend && go test ./internal/domain/ -run WorkerLimit` → FAIL (undefined).
- [ ] **Step 3:** Implement the field, constants, `WorkerLimit()` and the `Validate` branch.
- [ ] **Step 4:** Tests pass; `npm run api` regenerates spec and `schema.ts`; `git diff --stat` shows only the field added there.
- [ ] **Step 5:** Commit `feat: add the per-project worker limit setting`.

### Task 2: Queue storage

**Files:**
- Create: `backend/internal/domain/queued_spawn.go`, migration `<ts>_worker_spawn_queue.sql`, `backend/internal/storage/sqlite/queries/worker_spawn_queue.sql`, `backend/internal/storage/sqlite/store/worker_spawn_queue_store.go`
- Modify: `migrate_burned_versions_test.go`
- Test: `backend/internal/storage/sqlite/store/worker_spawn_queue_store_test.go`, `migrate_worker_spawn_queue_test.go`

**Interfaces:**
- Produces:
  ```go
  type QueuedSpawnID int64
  type QueueReason string // "capacity" | "dependencies"
  type QueuedSpawnRequest struct { // serializable subset of ports.SpawnConfig, stored as JSON
      IssueID IssueID; ParentSessionID SessionID; TrackerProvider TrackerProvider; Harness AgentHarness
      Branch, BaseBranch, Prompt, DisplayName, Model, Effort, AccountID, AutoCompactWindow string
      Mode SessionMode; ApprovalMode PermissionMode; RequestedOutput RequestedOutput
      DisplayNameExplicit, TerminateOnPRMerge, EffortOverride, FastMode, Async bool
  }
  type QueuedSpawn struct { ID QueuedSpawnID; ProjectID ProjectID; IssueNumber int /*0 = none*/; Request QueuedSpawnRequest; Reason QueueReason; WaitingOn []int; CreatedAt time.Time }
  ```
- Produces on `*store.Store`: `EnqueueSpawn(ctx, QueuedSpawn) (QueuedSpawn, error)`, `ListQueuedSpawns(ctx, ProjectID) ([]QueuedSpawn, error)` (oldest first), `ListQueuedProjects(ctx) ([]ProjectID, error)`, `FindQueuedSpawnByIssue(ctx, ProjectID, int) (QueuedSpawn, bool, error)`, `SetQueuedSpawnReason(ctx, QueuedSpawnID, QueueReason, []int) error`, `DeleteQueuedSpawn(ctx, QueuedSpawnID) (bool, error)`.
- Table `worker_spawn_queue(id INTEGER PK, project_id TEXT NOT NULL REFERENCES projects ON DELETE CASCADE, issue_number INTEGER NOT NULL DEFAULT 0, request_json TEXT NOT NULL, reason TEXT NOT NULL CHECK (reason IN ('capacity','dependencies')), waiting_on_json TEXT NOT NULL DEFAULT '[]', created_at TEXT NOT NULL)` plus a unique index on `(project_id, issue_number) WHERE issue_number > 0`.

- [ ] **Step 1: Write failing tests** — round trip keeps every `QueuedSpawnRequest` field; list is oldest first; a second enqueue of the same project+issue fails with the unique constraint; deleting the project removes its entries; migration test checks the table, the check constraint and that down drops it.
- [ ] **Step 2:** Run the store and migration tests → FAIL.
- [ ] **Step 3:** Create the migration, queries, `npm run sqlc`, implement the store methods.
- [ ] **Step 4:** `go test ./internal/storage/sqlite/... -run 'SpawnQueue|QueuedSpawn'` → PASS.
- [ ] **Step 5:** Commit `feat: store queued worker spawns`.

### Task 3: Places and dependencies

**Files:**
- Create: `backend/internal/domain/worker_place.go`, `backend/internal/service/workerqueue/capacity.go`
- Modify: `backend/internal/service/workflow/facts.go` (new exported method next to `depsIntegrated`)
- Test: `domain/worker_place_test.go`, `service/workerqueue/capacity_test.go`, `service/workflow/waiting_on_test.go`

**Interfaces:**
- Produces: `func OccupiesWorkerPlace(rec SessionRecord) bool` (domain).
- Produces: `type Capacity struct { Active int; Limit int; Unlimited bool }` with `func (c Capacity) Full(reserved int) bool` → `!c.Unlimited && c.Active+reserved >= c.Limit`.
- Produces: `func (r *SnapshotReader) WaitingOn(ctx context.Context, projectID domain.ProjectID, issueNumber int) (waitingOn []int, inPlan bool, err error)` — looks up the node with that `SubIssueNumber` among `ListActiveNodesForProject`, and returns the `SubIssueNumber`s of its dependencies whose sub-PR is not merged into the plan's issue branch, using the same rule as `depsIntegrated`.

- [ ] **Step 1: Write failing tests** —
  - `OccupiesWorkerPlace`: true for a working worker, a `pr_open` worker and a hibernated worker; false for an orchestrator, a terminated worker, a `merged` worker.
  - `Capacity.Full`: limit 3 with 2 active and 0 reserved → false; with 1 reserved → true; unlimited → never; limit 3 with 5 active (limit lowered) → true.
  - `WaitingOn`: issue not in any plan → `inPlan=false`; node without deps → `[]`; deps #3 merged into the issue branch and #4 not → `[4]`; #4 merged into the default branch instead → still `[4]`.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run → PASS.
- [ ] **Step 5:** Commit `feat: count worker places and unmerged dependencies`.

### Task 4: Admission on spawn

**Files:**
- Create: `backend/internal/service/workerqueue/service.go`
- Modify: `backend/internal/httpd/controllers/dto.go` (`SpawnSessionRequest.WhenFull string json:"whenFull,omitempty" enum:"queue"`; new `QueuedSpawnView`; `SpawnSessionResponse` gains `Queued *QueuedSpawnView json:"queued,omitempty"`), `controllers/sessions.go` (call admission before `c.Svc.Spawn`; respond `202` when queued), daemon wiring
- Test: `service/workerqueue/service_test.go`, `controllers/sessions_queue_test.go`

**Interfaces:**
- Consumes: Task 1 `WorkerLimit`, Task 2 store, Task 3 `OccupiesWorkerPlace`, `Capacity`, `WaitingOn`.
- Produces:
  ```go
  type AdmitInput struct { ProjectID domain.ProjectID; IssueNumber int; ParentSessionID domain.SessionID; WantsQueue bool; HasAttachments bool; Kind domain.SessionKind; Request domain.QueuedSpawnRequest }
  type Ticket struct { Queued bool; Entry domain.QueuedSpawn; Position int; Capacity Capacity; Release func() }
  func (s *Service) Admit(ctx context.Context, in AdmitInput) (Ticket, error)
  func (s *Service) Capacity(ctx context.Context, projectID domain.ProjectID) (Capacity, error)
  ```
  `Admit` holds a per-project mutex. When the request is not subject to queuing (see Global Constraints) it returns `Queued:false` with a no-op `Release`. Otherwise it checks dependencies first (orchestrator-asked only), then `Capacity.Full(reserved)`. If both pass it adds one reservation and returns `Queued:false` with `Release` removing it. Otherwise it enqueues (or returns the existing entry for the same issue) and returns `Queued:true`. The controller calls `Release` after `Spawn` returns.
- `QueuedSpawnView` JSON: `id, projectId, issueNumber?, displayName, reason, waitingOn, position, createdAt, requestedBy?, active, limit (null = unlimited)`.

- [ ] **Step 1: Write failing tests** —
  - limit 3, 2 active, orchestrator parent → starts; the next concurrent `Admit` before `Release` → queued `capacity`.
  - Same with no parent and no `WantsQueue` → starts even when full.
  - `WantsQueue` from the app when full → queued.
  - Orchestrator parent, issue whose dependency #4 is unmerged, places free → queued `dependencies` with `WaitingOn [4]`.
  - Same issue asked twice → second returns the same entry ID.
  - Attachments or `Kind orchestrator` → never queued.
  - Controller: queued request answers `202` with `queued.reason == "capacity"` and no `session`.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement; regenerate with `npm run api`.
- [ ] **Step 4:** `go test ./internal/service/workerqueue/ ./internal/httpd/controllers/ -run 'Admit|Queue'` → PASS.
- [ ] **Step 5:** Commit `feat: queue orchestrator spawns past the worker limit`.

### Task 5: Dispatcher and notices

**Files:**
- Create: `backend/internal/service/workerqueue/dispatcher.go`, `notices.go`
- Modify: `backend/internal/service/workflow/service.go` (`PutPlan` calls an optional `PlanChanged(projectID)` hook and prunes entries of removed nodes), `controllers/projects.go` (`setConfig` calls the hook on change), `backend/internal/daemon/workflow_wiring.go` (start next to the tracker)
- Test: `service/workerqueue/dispatcher_test.go`

**Interfaces:**
- Produces: `func (s *Service) Start(ctx context.Context, sub interface{ Subscribe(func(cdc.Event)) func() }) (stop func())` — reacts to `session_created`, `session_updated`, `pr_updated` for projects with entries, plus `Nudge(projectID)`, startup and a 30 s tick.
- Produces: `func (s *Service) Nudge(projectID domain.ProjectID)` and `func (s *Service) PrunePlanNodes(ctx context.Context, projectID domain.ProjectID, keepIssues []int) error`.
- Per project, oldest first: refresh each entry's reason and `WaitingOn`; start every entry that is ready while places remain, through the same reservation path as `Admit`; an entry waiting on dependencies does not block later ones.
- Start = delete the entry, then `Spawn(ctx, toSpawnConfig(entry))`, with `ports.WithMessageOrigin(ctx, "delegient")` on notices.
- Notices go to `Request.ParentSessionID` if still a live orchestrator, else the newest live orchestrator of the project (same rule as `report.newestOrchestrator`), else only a log line. Exact texts:
  - started: `Queued task <label> started as session <id>.`
  - start failed: `Queued task <label> failed to start: <error>.`
  - removed by the user (Task 6): `The user removed queued task <label> from the queue. Do not spawn it again unless the user asks.`
  - `<label>` is `#<issue>` when there is an issue, else the quoted display name.

- [ ] **Step 1: Write failing tests** with a fake spawner and fake clock —
  - limit 1, one active worker, one queued entry: worker becomes `merged` → entry starts, notice `Queued task #12 started as session p-7.` goes to its orchestrator.
  - entry waiting on #4: PR of #4 merged into the issue branch → starts.
  - entries A (deps unmet) then B (ready) → B starts, A stays.
  - restart: a new `Service` over the same store starts pending entries on `Start`.
  - spawner error → entry removed, failure notice sent, no retry on the next tick.
  - `PrunePlanNodes` drops the entry of a removed node and sends no notice.
  - no live orchestrator → task starts, nothing sent.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement and wire.
- [ ] **Step 4:** `go test -race ./internal/service/workerqueue/ ./internal/service/workflow/` → PASS.
- [ ] **Step 5:** Commit `feat: start queued workers when a place or dependency frees`.

### Task 6: Queue endpoint, removal and CLI

**Files:**
- Modify: `controllers/projects.go` (routes), `controllers/dto.go`, `backend/internal/cli/spawn.go` (queued output), new `backend/internal/cli/spawn_queue.go`, `backend/internal/skillassets/using-delegient/commands/spawn.md`
- Test: `controllers/worker_queue_test.go`, `cli/spawn_queue_test.go`

**Interfaces:**
- Produces: `GET /api/v1/projects/{id}/worker-queue` → `WorkerQueueView{ active int; limit *int; entries []QueuedSpawnView }`, each entry with `promptPreview string` (the task prompt the worker will receive, built by `session_manager.buildPrompt` exported as `PreviewTaskPrompt(cfg ports.SpawnConfig) string`) and `planned {agent, model, effort}` resolved now the same way `Spawn` resolves them.
- Produces: `DELETE /api/v1/projects/{id}/worker-queue/{entryId}`; the request says whether the caller is the user (app) or an orchestrator (`X-Delegient-Session` / parent id). Only a user removal sends the removal notice.
- CLI: `delegient spawn queue list [--project]` and `delegient spawn queue remove <entry-id>`.
- `delegient spawn` on `202` prints, exit 0, exactly:
  - capacity: `Worker limit of <limit> reached; the task is queued and starts on its own when a place frees.`
  - dependencies: `The task waits for #<n>[, #<m>] to be merged into the issue branch; it is queued and starts on its own.`

- [ ] **Step 1: Write failing tests** for the view shape, the 404 on an unknown entry, notice only on user removal, and the two exact CLI lines.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement; `npm run api`.
- [ ] **Step 4:** Run → PASS.
- [ ] **Step 5:** Commit `feat: list and remove queued workers`.

### Task 7: Orchestrator prompt

**Files:**
- Modify: `backend/internal/session_manager/prompt.go` (`promptProject.WorkerLimit int`, `WorkerLimitUnlimited bool`; the sub-issues line of `issueFlowPrompt`), `manager.go:7173` (fill them from `WorkerLimit()`)
- Test: `backend/internal/session_manager/prompt_issueflow_test.go`

**Interfaces:**
- The line `- Independent sub-issues run in parallel, within the project's worker limit. A dependent one waits: start it only after the PR it depends on is merged into the issue branch, so it starts from that code.` becomes, with a limit:
  `- Independent sub-issues run in parallel, up to <N> workers at once in this project. A worker keeps its place until its sub-PR is merged into the issue branch. Spawn every sub-issue once the plan is registered: past the limit, ` + "`delegient spawn`" + ` queues the task and Delegient starts it when a place frees, and tells you. A dependent sub-issue also waits in the queue until the PR it depends on is merged into the issue branch, so it starts from that code.`
  and unlimited:
  `- There is no limit on workers at once in this project. Spawn every sub-issue once the plan is registered. A dependent sub-issue waits in the queue until the PR it depends on is merged into the issue branch, so it starts from that code.`

- [ ] **Step 1: Write failing tests** asserting each exact line for limits 3 and unlimited, and that the old line is gone.
- [ ] **Step 2–4:** FAIL → implement → `go test ./internal/session_manager/ -run IssueFlow` PASS.
- [ ] **Step 5:** Commit `feat: tell the orchestrator the worker limit and queue`.

### Task 8: Settings selector

**Files:**
- Modify: `frontend/src/renderer/components/settings/ProjectAgentRoleControls.tsx` (worker block), `ProjectSettingsEditor.tsx` (draft field `maxParallelWorkers: string`), `ProjectSettingsForm.tsx` (read/write `config.maxParallelWorkers`), 10 locale files
- Test: `ProjectAgentRoleControls.test.tsx` or the existing settings test

**Interfaces:**
- Select with options `1, 3, 5, 10, 20, unlimited`; shows `5` when the config has none; saves `0` for unlimited and omits nothing else. Hint below: es `Solo cuenta el trabajo que puede ir en paralelo: una tarea que depende de otra espera a que esa se integre.`
- i18n keys: `settings.project.workerLimit.label` (es `Workers a la vez`), `.unlimited` (es `Ilimitado`), `.hint`.

- [ ] **Step 1:** Failing test: a project without the field shows `5`; choosing `Ilimitado` saves `maxParallelWorkers: 0`; choosing `3` saves `3`.
- [ ] **Step 2–4:** FAIL → implement → `npx vitest run --config vite.renderer.config.ts <test>` PASS; `npm run typecheck` clean.
- [ ] **Step 5:** Commit `feat: choose the worker limit in project settings`.

### Task 9: Board and manual start

**Files:**
- Create: `frontend/src/renderer/hooks/useWorkerQueue.ts`, `components/board/WaitingTasks.tsx`, `components/WorkerLimitDialog.tsx`
- Modify: `components/SessionsBoard.tsx` (header + section), `components/TaskComposer.tsx` (check before `POST /api/v1/sessions`), 10 locales
- Test: `useWorkerQueue.test.ts`, `WaitingTasks.test.tsx`, `TaskComposer` test

**Interfaces:**
- Produces: `useWorkerQueue(projectId: string | undefined, hostId?: string)` → `{ active, limit: number | null, entries: QueuedSpawnView[] }`, refetch every 5 s while mounted; `useRemoveQueuedSpawn()` mutation.
- Header key `board.header.activeOfLimit` (es `{{active}} de {{limit}} workers activos`); unlimited keeps `board.header.activeWorkers`.
- Section `board.waiting.title` (es `En espera`); row reason `board.waiting.capacity` (es `Sin sitio`) or `board.waiting.dependencies` (es `Espera a {{issues}}`); action `board.waiting.remove` (es `Quitar de la cola`).
- Dialog when the project is full and the task is a worker without attachments: `workerLimit.dialog.title` (es `Límite de workers alcanzado`), body with `{{active}} de {{limit}}`, buttons `workerLimit.dialog.queue` (es `Poner en cola`) → sends `whenFull: "queue"`, `workerLimit.dialog.startAnyway` (es `Iniciar igualmente`) → sends as today.

- [ ] **Step 1:** Failing tests: header shows `3 de 5 workers activos`; waiting row shows reason and removes on click; composer with a full project opens the dialog and each button sends the right body; not full → no dialog.
- [ ] **Step 2–4:** FAIL → implement → vitest PASS, typecheck clean.
- [ ] **Step 5:** Commit `feat: show workers against the limit and the waiting tasks`.

### Task 10: Flujo de trabajo

**Files:**
- Modify: `components/workflow/WorkerNode.tsx` (reason under the state), `panel/WorkerSummaryTab.tsx`, `panel/WorkerInstructionsTab.tsx`, `lib/workflow-panel-model.ts` (join helper), 10 locales
- Test: the matching `*.test.tsx` and `workflow-panel-model.test.ts`

**Interfaces:**
- Consumes: `useWorkerQueue` (Task 9).
- Produces: `queuedEntryFor(node: PlanNode, entries: QueuedSpawnView[]): QueuedSpawnView | null` (match by `subIssueNumber === issueNumber`, only while `node.workerSessionId` is empty).
- Card reason: `workflow.queue.capacity` (es `Sin sitio ({{active}} de {{limit}})`), `workflow.queue.dependencies` (es `Espera a {{issues}}`).
- Summary: reason, position (`workflow.queue.position`, es `Puesto {{position}} en la cola`), planned agent/model/effort from the entry, dependencies (existing block).
- Instructions: when there is no session but there is an entry, show the brief rows (as today when sectioned) and the `promptPreview` under `workflow.instructions.willReceive` (es `Lo que recibirá al arrancar`) instead of `notStarted`.

- [ ] **Step 1:** Failing tests: queued node shows `Sin sitio (5 de 5)`; dependency node shows `Espera a #4`; instructions tab shows the preview text; once `workerSessionId` is set nothing queue-related shows.
- [ ] **Step 2–4:** FAIL → implement → vitest PASS, typecheck clean.
- [ ] **Step 5:** Commit `feat: show queued workers in the workflow view`.

### Task 11: Whole-branch check

- [ ] `cd backend && go build ./... && go vet ./...`; `GOOS=linux golangci-lint run` → 0 issues.
- [ ] `go test -race ./internal/service/workerqueue/... ./internal/service/workflow/... ./internal/storage/sqlite/... ./internal/httpd/... ./internal/session_manager/ -run 'Queue|Admit|WorkerLimit|IssueFlow|WaitingOn|Place'` → PASS.
- [ ] `cd frontend && npm run typecheck && npm run typecheck:e2e`; vitest over the touched folders → PASS.
- [ ] Acceptance by hand against a dev daemon: limit 3, orchestrator asks 5 independent sub-issues → 3 start, 2 wait, they start as the first merge; a dependent sub-issue waits for its dependency.
