# #67 Stage 2: Stability Fixes from AO Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Re-implement four AO stability fixes on Delegient: orphaned chat hosts stop, PR CI stays current, quit settles turns calmly, and Send/Stop never stay stuck after switching chats.

**Architecture:** Each AO change is ported by idea onto Delegient's code, reading the AO commit (`git show <sha>`, available locally) and adapting it plus its tests. Two PRs on two branches, built in parallel; tasks inside one PR run in order.

**Tech Stack:** Go (daemon, sqlc, SQLite), React 19 + TanStack Query (Electron renderer), Vitest.

**Spec:** `docs/superpowers/specs/2026-12-17-67-upstream-stability-design.md`

## Global Constraints

- Never any AI attribution in commits or PRs; strip every `Co-authored-by` / `Co-Authored-By` trailer that AO commits carry.
- Code, identifiers, comments and commit messages in English. Each commit body names its AO source (`Ports AO #NNNN.`).
- No change to agent prompts or instructions. No locale JSON changes.
- `@tanstack/react-query` pinned to exactly `5.105.0` (no caret); 5.105.2+ regresses tests.
- New visible copy is exactly `Stopped before finishing` and `Technical details`, hardcoded English in `ChatTimelineItems.tsx`; any other new visible text must be raised to the orchestrator before shipping.
- After any `.sql` query change run `npm run sqlc` from the repo root; no migration in this stage.
- Go lint: `GOOS=linux /private/tmp/claude-501/-Users-jorgeetrejoo-Desktop-jotredev-delegient/e27af7bf-7bb6-4feb-9440-0a223f81c146/scratchpad/bin/golangci-lint run ./...` from `backend/`, 0 issues.
- Never use bare `git stash`. Never push; the orchestrator pushes and opens PRs.

## Branches and worktrees

| PR | Branch | Worktree | Tasks |
|---|---|---|---|
| PR 1, daemon | `fix/67-daemon-stability` | `.claude/worktrees/wf67c` | 1–4 |
| PR 2, interface | `fix/67-interface-stability` (from `main`) | `.claude/worktrees/wf67d` | 5–6 |

Worktrees need `npm ci` at the root, in `frontend` and in `packages/product-ui` before frontend commands.

## Review Focus

1. A host exiting after a newer host took over its session must not delete the newer host's `host.json` or lock file → Task 1, `TestHostExitKeepsNewerHostFiles`.
2. Quitting while a queued turn is held for an in-progress account move (`policy = 'drain'`) must leave that turn queued → Task 4, `TestCleanupOwnedControllerWorkForQuitLeavesDrainHeldQueue`.
3. A provider's own `-32603` whose data merely mentions "context canceled" (not the SDK's shape) must stay failed → Task 3, `TestFinishPromptKeepsProviderInternalErrorFailed`.
4. Pressing Stop, then switching chats before the interrupt settles, must leave Stop usable again → Task 5, `"clears stoppingTurn when an interrupt settles while hidden in KeepRecentAlive"`.
5. A plain-text provider error (no JSON) must render exactly as before, with no disclosure → Task 6, `"leaves a plain-text failure unchanged and without Technical details"`.

---

## PR 1 — daemon (`fix/67-daemon-stability`, worktree `wf67c`)

### Task 1: Detached chat hosts stop when their daemon is gone (AO #10881)

**Files:**
- Modify: `backend/internal/adapters/chatdriver/persistenthost/host.go` (consts near line 45; `acquireHostLock` release at line 252; `Run` descriptor cleanup at line 728 and watcher start near line 749; new method after `detach`)
- Test: `backend/internal/adapters/chatdriver/persistenthost/host_test.go`

**Interfaces:**
- Produces (package-internal): `const detachedLimit = 30 * time.Minute`; `var detachedCheckInterval = 5 * time.Second`; `func (h *host) watchDetached(ctx context.Context, dataDir, sessionID string, interval time.Duration)`.

Source: `git show 5e75564c5`. `host.go` hunks apply to Delegient as-is; the test file conflicts and must be adapted to Delegient's helpers.

- [ ] **Step 1: Write the failing tests** in `host_test.go`: port AO's `TestDetachedHostStopsWhenItLosesItsDescriptor` and `TestDetachedLimitCountsOnlyDetachedTime` (shorten `detachedCheckInterval` in the test and restore it with `t.Cleanup`), and add `TestHostExitKeepsNewerHostFiles`: start a host, overwrite its descriptor with another token and its lock file with another PID, stop the host, then assert both files still exist with the newer contents.
- [ ] **Step 2: Run to verify they fail**
  Run: `cd backend && go test ./internal/adapters/chatdriver/persistenthost/ -run 'TestDetached|TestHostExitKeepsNewerHostFiles' -count=1`
  Expected: FAIL (`watchDetached`/`detachedCheckInterval` undefined, or files removed).
- [ ] **Step 3: Implement** as in AO: the lock release removes the lock only when its content equals `os.Getpid()`; `Run`'s deferred cleanup removes `host.json` only when the current descriptor's `Token` equals this host's token; `watchDetached` runs for every host (not only ACP) and closes `h.shutdown` via `h.shutdownOnce` when no client is attached and the descriptor is missing, names another token, or `detachedLimit` has elapsed since the last attached tick.
- [ ] **Step 4: Run the package with race**
  Run: `cd backend && go test -race ./internal/adapters/chatdriver/persistenthost/ -count=1`
  Expected: PASS.
- [ ] **Step 5: Commit**
  `git commit -m "fix(chat): stop chat hosts that lost their daemon" -m "Ports AO #10881."` (only the two files).

### Task 2: Re-read PRs past unchanged guards once a sync cursor exists (AO #9618)

**Files:**
- Modify: `backend/internal/observe/scm/observer.go`
- Test: `backend/internal/observe/scm/observer_test.go`

**Interfaces:**
- Produces (package-internal): `func leftToTerminalReconciliation(s *subject, guards map[string]repoGuardState, listedPRs map[string]bool) bool`.

Source: `git show 79fe5b40e` (applies cleanly to Delegient).

- [ ] **Step 1: Write the failing tests**: port `TestPoll_MaxAgeReadsPRPastUnchangedGuardsOnceCursorExists`, `TestPoll_MaxAgeSkipsTerminalPRPastUnchangedGuards`, `TestPoll_MaxAgeLeavesUnlistedGitHubPRToReconciliation`, `TestLeftToTerminalReconciliation` from AO.
- [ ] **Step 2: Run to verify they fail**
  Run: `cd backend && go test ./internal/observe/scm/ -run 'TestPoll_MaxAge|TestLeftToTerminalReconciliation' -count=1`
  Expected: FAIL.
- [ ] **Step 3: Implement** as in AO: the `DefaultPRMaxAge` backstop runs for every open, non-terminal PR unless `leftToTerminalReconciliation` is true; the reconciliation pass uses the same helper; merged/closed PRs skip the max-age read.
- [ ] **Step 4: Run the package with race**
  Run: `cd backend && go test -race ./internal/observe/scm/ -count=1`
  Expected: PASS.
- [ ] **Step 5: Commit**
  `git commit -m "fix(scm): re-read PRs past unchanged guards once a sync cursor exists" -m "Ports AO #9618."`

### Task 3: Cancelled ACP prompts settle as interrupted (AO #9468 + driver part of AO #9502)

**Files:**
- Modify: `backend/internal/adapters/chatdriver/acp/driver.go` (after `sdkMadeRequestError`, line 1465)
- Modify: `backend/internal/adapters/chatdriver/acp/conversation.go:1273`
- Test: create `backend/internal/adapters/chatdriver/acp/request_cancelled_test.go`; modify `backend/internal/adapters/chatdriver/acp/prompt_failure_test.go`

**Interfaces:**
- Produces (package-internal): `func isACPRequestCancelled(err error) bool`.

Sources: `git show ed403eff5` (AO #9468, adds the helper Delegient lacks) and the `driver.go` / `prompt_failure_test.go` hunks of `git show f14497655`.

- [ ] **Step 1: Write the failing tests**: port `TestPromptRequestCancelledSettlesInterrupted` (from #9468) and `TestFinishPromptClassifiesCancelledRequestAsInterrupted` (from #9502); add `TestFinishPromptKeepsProviderInternalErrorFailed`: a `-32603` RequestError that is **not** SDK-made, with `Data: map[string]any{"error": "context canceled"}`, settles `TurnStateFailed`.
- [ ] **Step 2: Run to verify they fail**
  Run: `cd backend && go test ./internal/adapters/chatdriver/acp/ -run 'RequestCancelled|CancelledRequest|ProviderInternalError' -count=1`
  Expected: FAIL (`isACPRequestCancelled` undefined).
- [ ] **Step 3: Implement** `isACPRequestCancelled`: true for code `-32800`; true for a `sdkMadeRequestError` whose `Data.(map[string]any)["error"]` string contains `context canceled`; false otherwise. In `conversation.go:1273` add `|| isACPRequestCancelled(err)` to the interrupted branch.
- [ ] **Step 4: Run the package with race**
  Run: `cd backend && go test -race ./internal/adapters/chatdriver/acp/ -count=1`
  Expected: PASS.
- [ ] **Step 5: Commit**
  `git commit -m "fix(acp): settle cancelled prompts as interrupted, not failed" -m "Ports AO #9468 and the driver part of AO #9502."`

### Task 4: Settle running turns cleanly on desktop quit (backend part of AO #9502)

**Files:**
- Modify: `backend/internal/storage/sqlite/queries/conversations.sql`, then regenerate `backend/internal/storage/sqlite/gen/conversations.sql.go` with `npm run sqlc`
- Modify: `backend/internal/storage/sqlite/store/conversation_store.go` (next to `CleanupOwnedControllerWork`, line 2007)
- Modify: `backend/internal/service/chat/controller.go` (`Store` interface line 91; `Controller` struct; `cleanupOwnedControllerWork` line 3526)
- Modify: `backend/internal/service/chat/service.go` (`TerminateAll`, line 2175)
- Test: `backend/internal/storage/sqlite/store/conversation_history_store_test.go`, `backend/internal/service/chat/controller_test.go`, plus any fake `Store` in `service/chat` tests that must implement the new method

**Interfaces:**
- Produces: `func (s *Store) CleanupOwnedControllerWorkForQuit(ctx context.Context, session domain.SessionID, conversationID, generation string, now time.Time) (bool, error)` and the same method on the `chat.Store` interface; `func (c *Controller) markQuitStop()`.

Source: the store, query, controller and service hunks of `git show f14497655`.

- [ ] **Step 1: Write the failing tests**: port `TestCleanupOwnedControllerWorkForQuitIsGenerationFenced` and `TestServiceTerminateAllSettlesRunningTurnAsInterrupted`; add `TestCleanupOwnedControllerWorkForQuitLeavesDrainHeldQueue`: a queued turn held by `conversations.queue_held_turn_id` while a `session_interface_transitions` row has `policy = 'drain'`, non-empty `target_account_id` and a non-terminal phase stays `queued` after the quit cleanup, while a running turn of the same session becomes `interrupted`.
- [ ] **Step 2: Run to verify they fail**
  Run: `cd backend && go test ./internal/storage/sqlite/store/ ./internal/service/chat/ -run 'ForQuit|TerminateAllSettlesRunningTurn' -count=1`
  Expected: FAIL (method undefined).
- [ ] **Step 3: Implement** the query (AO's `UPDATE conversation_turns`: running → `interrupted`; queued with `promotion_started_at IS NULL` → `cancelled`, other queued → `interrupted`; `error_message = ''`; `completed_at` set; drain-held queue excluded) as its own named statement, run `npm run sqlc`; the store method with the same generation fencing and ownership checks as `CleanupOwnedControllerWork`; `Controller.quitStop` guarded by `c.mu`; `cleanupOwnedControllerWork` calls the quit variant when `quitStop` is set (review controllers keep their own path); `TerminateAll` calls `markQuitStop()` on every owner controller before tearing any down.
- [ ] **Step 4: Run with race and check codegen**
  Run: `cd backend && go test -race ./internal/storage/sqlite/store/ ./internal/service/chat/ -count=1 && cd .. && npm run sqlc && git status --short backend/internal/storage/sqlite/gen`
  Expected: PASS; no further changes from `npm run sqlc`.
- [ ] **Step 5: Commit**
  `git commit -m "fix(chat): settle running turns cleanly on desktop quit" -m "Ports the backend part of AO #9502."`

### PR 1 closing checks (orchestrator)

`cd backend && go build ./... && go vet ./...`; lint (Global Constraints); `npm run sqlc` and `npm run api` with no drift; `-race` on `persistenthost`, `observe/scm`, `adapters/chatdriver/acp`, `service/chat`, `storage/sqlite/store`.

---

## PR 2 — interface (`fix/67-interface-stability`, worktree `wf67d`)

### Task 5: Send and Stop never stay stuck across hidden chats (AO #9488)

**Files:**
- Modify: `frontend/package.json:105`, `frontend/package-lock.json` (via npm)
- Modify: `frontend/src/renderer/components/SessionForkControls.tsx:85`
- Modify: `frontend/src/renderer/hooks/useConversation.ts:2017`
- Test: `frontend/src/renderer/hooks/useConversation.test.tsx`, `frontend/src/renderer/components/SessionForkControls.test.tsx`, `frontend/src/renderer/components/AwakeControl.test.tsx`

**Interfaces:** none shared with other tasks.

Source: `git show 783126a85`.

- [ ] **Step 1: Write the failing tests**: port AO's `describe("kept-alive chat mutations across Activity hide/show")` cases (`"clears sendPending and busy when a send settles while hidden in KeepRecentAlive"`, `"... when a failed send settles while hidden ..."`) and AO's `SessionForkControls` test; add `"clears stoppingTurn when an interrupt settles while hidden in KeepRecentAlive"` (Stop pressed, chat hidden, interrupt resolves `false`, chat shown: Stop is enabled again).
- [ ] **Step 2: Run to verify they fail**
  Run: `cd frontend && npx vitest run --config vite.renderer.config.ts src/renderer/hooks/useConversation.test.tsx src/renderer/components/SessionForkControls.test.tsx`
  Expected: FAIL.
- [ ] **Step 3: Implement**: `cd frontend && npm install --save-exact @tanstack/react-query@5.105.0` (lockfile then has `@tanstack/query-core` 5.105.0; no other TanStack package moves); in `SessionForkControls.tsx` move the `inFlight.current = false` reset into the `useMutation` options' `onSettled` and call `fork.mutate()`; in `useConversation.ts` replace the per-call `onSuccess`/`onError` of `interrupt.mutate` with `interrupt.mutateAsync(...).then((stopped) => { if (key && !stopped) releaseStop(key); }, () => { if (key) releaseStop(key); })`. Apply AO's `AwakeControl.test.tsx` change (wait for checked and enabled together) if that test fails under 5.105.0.
- [ ] **Step 4: Run the renderer suite and typecheck**
  Run: `cd frontend && npx vitest run --config vite.renderer.config.ts && npm run typecheck && npm run typecheck:e2e`
  Expected: PASS (re-run alone any test known to flake only under load).
- [ ] **Step 5: Commit**
  `git commit -m "fix(chat): stop Send and Stop staying stuck after switching chats" -m "Ports AO #9488."`

### Task 6: Calm stopped turns and readable ACP errors in the chat (UI part of AO #9502)

**Files:**
- Modify: `frontend/src/renderer/components/chat/ChatTimelineItems.tsx` (after `sessionEndedLabel`, ~line 713; `TurnOutcome`)
- Test: `frontend/src/renderer/components/chat/ChatTimelineItems.test.tsx`

**Interfaces:**
- Produces: `export function formatTurnFailure(error: string | undefined): FormattedTurnFailure` and its `FormattedTurnFailure` type, as in AO.

Source: the `ChatTimelineItems*` hunks of `git show f14497655`.

- [ ] **Step 1: Write the failing tests**: port AO's four cases (`"presents a cancelled ACP request as a calm stop instead of a raw JSON error"`, `"presents a controller-ended turn as a calm stop instead of internal jargon"`, `"extracts a readable summary from ACP JSON-RPC errors and tucks raw details behind a disclosure"`, `"keeps non-SDK -32603 errors with extra data fields as failed even if data.error mentions context canceled"`), and add `"leaves a plain-text failure unchanged and without Technical details"`.
- [ ] **Step 2: Run to verify they fail**
  Run: `cd frontend && npx vitest run --config vite.renderer.config.ts src/renderer/components/chat/ChatTimelineItems.test.tsx`
  Expected: FAIL.
- [ ] **Step 3: Implement** as in AO, using Delegient's existing `TurnOutcome` markup, components and tokens (no AO class names); stopped label exactly `Stopped before finishing`; disclosure summary exactly `Technical details`, collapsed by default; `Internal error:` prefix dropped from summaries.
- [ ] **Step 4: Run the renderer suite and typecheck**
  Run: `cd frontend && npx vitest run --config vite.renderer.config.ts && npm run typecheck`
  Expected: PASS.
- [ ] **Step 5: Commit**
  `git commit -m "fix(chat): show quit-stopped turns and ACP errors calmly" -m "Ports the UI part of AO #9502."`

### PR 2 closing checks (orchestrator)

Renderer suite, `typecheck`, `typecheck:e2e`; renderer smoke chat specs (`CI=true npx playwright test --grep "@T0|@P0" e2e/chat-*.spec.ts`); visual check of the stopped and Technical details states in light and dark.
