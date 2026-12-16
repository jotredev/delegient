# #67 Stage One: Performance Ports from AO — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Port twelve measured AO performance changes to Delegient, by idea, with no visual or behavioral change, delivered as two PRs.

**Architecture:** Each task reads one upstream commit (`git show <sha>`, ref `refs/remotes/upstream/main` in the main checkout, visible from every worktree) as the reference, confirms the slow pattern exists in Delegient's code, and re-implements it against Delegient's files. PR 1 (Tasks 1–5) is daemon and board; PR 2 (Tasks 6–12) is the renderer and Electron main process.

**Tech Stack:** Go (daemon, SQLite via goose migrations + sqlc), Electron + React 19 + TanStack Query + Tailwind (frontend), Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-16-67-upstream-performance-design.md`

## Global Constraints

- No visual or behavioral change. Spinners, working shimmer, fades, hover cards, board and chat must look and act as today.
- Before porting, confirm the problem exists by reading Delegient's code. Parts skipped (absent target or absent problem) are listed in the task report with the reason.
- Skip code whose only target is a surface Delegient lacks: Quick Details (`SessionQuickDetails*`), `SidebarV2.tsx`, `CloudSuggestionsHost`, `SessionMarkerGlyph`, mobile, telemetry. Local-path optimizations that mention Cloud stay in scope.
- No prompt or agent-instruction changes.
- No `ao` names or upstream branding in new code, comments, tests or migration names. Upstream test names may be kept when they contain no branding.
- Migrations only via `npm run migration:create -- <name>` (repo root); append each version to `shippedMigrations` in `backend/internal/storage/sqlite/migrate_burned_versions_test.go`; never copy upstream file names or timestamps.
- Code, comments and commits in English. Commits carry no AI attribution lines.
- Go race tests on `storage/sqlite/...` and `service/session/...` need `-timeout 30m`.
- Lint: `GOOS=linux /private/tmp/claude-501/-Users-jorgeetrejoo-Desktop-jotredev-delegient/e27af7bf-7bb6-4feb-9440-0a223f81c146/scratchpad/bin/golangci-lint run ./...` from `backend/`.
- Worktrees: PR 1 in `.claude/worktrees/wf67a` (branch `perf/67-daemon-board`), PR 2 in `.claude/worktrees/wf67b` (branch `perf/67-interface`). Run `npm ci` at the root, in `frontend` and in `packages/product-ui` before frontend tests.

## Review Focus

1. A PR review, comment or label change on an idle session must still reach its board card and inspector once the blanket refetch is gone (Task 3 + Task 4 tests).
2. Deleting a session that has PR details, reviews and comments must not fail on `change_log`'s foreign key (Task 3 test `TestDeletingASessionWithPRDetailsEmitsNothingForIt`).
3. A long chat after a local send must keep every earlier message and recover when the tail cannot merge (branch switch, undo) (Task 7 tests).
4. A conflicting PR whose base moved by a fetch must recompute conflicts, not serve the cached answer (Task 2 test for a moved base ref).
5. Keyboard focus rings must still show after replacing `:has(:focus-visible)` (Task 11 test for `data-focus-visible-within`).

---

## PR 1 — daemon and board (`.claude/worktrees/wf67a`)

### Task 1: Two-reader SQLite pool (AO #10827, `24e526e24`)

**Files:**
- Modify: `backend/internal/storage/sqlite/db.go` (`maxReaders`, line ~54)
- Modify: `backend/internal/storage/sqlite/store/search_store.go` (chat message search pool)
- Test: `backend/internal/storage/sqlite/db_test.go` (or the existing test file for `db.go`)

**Interfaces:**
- Produces: `maxReaders = 2`; chat message search uses the same pool session search uses.

- [ ] **Step 1:** Write `TestReaderPoolHoldsTwoConnections`: open a store, assert the reader handle's `Stats().MaxOpenConnections == 2`.
- [ ] **Step 2:** Run `cd backend && go test ./internal/storage/sqlite/ -run TestReaderPoolHoldsTwoConnections` → FAIL (8).
- [ ] **Step 3:** Set `maxReaders = 2`; move chat message search onto session search's pool as in the upstream diff, adapted to Delegient's `search_store.go`.
- [ ] **Step 4:** Run `go test -race -timeout 30m ./internal/storage/sqlite/...` → PASS.
- [ ] **Step 5:** Commit `perf(storage): keep two SQLite reader connections instead of eight`.

### Task 2: Conflicting PR reads without git processes (AO #9406, `e07a6603c`)

**Files:**
- Modify: `backend/internal/service/session/pr_conflicts.go`
- Create: `backend/internal/service/session/pr_conflicts_inode_unix.go`, `pr_conflicts_inode_windows.go`, `pr_conflicts_inode_other.go`
- Test: `backend/internal/service/session/pr_conflicts_test.go`

**Interfaces:**
- Consumes: existing `conflictCache` in `pr_conflicts.go`.
- Produces: `conflictCache` gains the head-exists and base-SHA maps keyed by a ref stamp (`refStamp`), with the upstream semantics: an existing head commit is remembered for good; a missing head and the base SHA only while the ref stamp is unchanged.

- [ ] **Step 1:** Port the upstream tests from `pr_conflicts_test.go` in `e07a6603c`: a repeat read of an unchanged conflicting PR starts no git process; a base ref moved by a fetch (same size and same second, new inode) recomputes; a head that arrives by fetch is found.
- [ ] **Step 2:** Run `cd backend && go test ./internal/service/session/ -run 'Conflict'` → FAIL.
- [ ] **Step 3:** Implement the ref stamp and caches as in the upstream diff, with per-OS inode files and build tags.
- [ ] **Step 4:** Run `go test -race -timeout 30m ./internal/service/session/...` and `GOOS=windows go vet ./internal/service/session/` → PASS.
- [ ] **Step 5:** Commit `perf(pr): stop spawning git on every conflicting-PR read`.

### Task 3: Session-named PR change events (AO #9539 inside `08f96aaaf`)

**Files:**
- Create: one migration via `npm run migration:create -- pr_summary_cdc`
- Modify: `backend/internal/storage/sqlite/migrate_burned_versions_test.go`, `timestamp_fence_test.go`, `timestamp_preservation_test.go`
- Test: `backend/internal/storage/sqlite/store/pr_view_cdc_test.go` (new)

**Interfaces:**
- Produces: every stored change the PR summary shows inserts a `pr_updated` row in `change_log` naming the PR's session: extended `pr_cdc_update`; insert/update triggers on `pr_details`; insert/update/delete triggers on `pr_reviews` and `pr_comment` (comment trigger compares `file`, `line`, `resolved`); `pr_checks_cdc_update` also fires on `url` change (`pr_checks.url` exists in Delegient). Triggers select the session through `pr JOIN sessions` and emit nothing when either is gone.

- [ ] **Step 1:** Port the seven upstream tests from `pr_view_cdc_test.go`: `TestPRSummaryChangesEmitSessionNamedEvents`, `TestSavedPRDetailsEmitSessionNamedEvent`, `TestDeletingASessionWithPRDetailsEmitsNothingForIt`, `TestAppendedConversationCommentEmitsSessionNamedEvent`, `TestReportedPREventCarriesTheReportedURL`, `TestResolvingAThreadWithoutAThreadRowEmitsSessionNamedEvent`, `TestCheckRerunWithANewLinkEmitsCheckEvent`. Drop any case whose column is absent from Delegient's schema and say so in the report.
- [ ] **Step 2:** Run `cd backend && go test ./internal/storage/sqlite/store/ -run 'EmitSessionNamed|EmitsNothing|ReportedPREvent|CheckRerun'` → FAIL.
- [ ] **Step 3:** Write the single migration folding upstream's three (`pr_detail_cdc`, `pr_comment_location_cdc`, `pr_check_url_cdc`); add its version to `shippedMigrations`; update the trigger fingerprint in `timestamp_fence_test.go` and the preservation test.
- [ ] **Step 4:** Run `go test -race -timeout 30m ./internal/storage/sqlite/...`; `npm run sqlc` and `git status` show no drift.
- [ ] **Step 5:** Commit `fix(cdc): emit pr_updated for every stored PR change the summary shows`.

### Task 4: Board refreshes only the named sessions (AO #9407, `08f96aaaf`, frontend part)

**Files:**
- Modify: `frontend/src/renderer/lib/event-transport.ts`, `frontend/src/renderer/hooks/useRemoveProject.ts`
- Test: `frontend/src/renderer/lib/event-transport.test.ts`, `frontend/src/renderer/hooks/useRemoveProject.test.tsx`

**Interfaces:**
- Consumes: Task 3's session-named `pr_updated` events.
- Produces: a CDC event naming a session invalidates `["session-scm-summary", host, sessionId]` (Delegient's key shape) for that session only; id-only events refresh the named summary on the next workspace refresh; neither invalidates every card's summary nor `["kept-artifacts"]`.

- [ ] **Step 1:** Port the upstream `event-transport.test.ts` and `useRemoveProject.test.tsx` cases from `08f96aaaf`, adapted to Delegient's query keys.
- [ ] **Step 2:** Run `cd frontend && npx vitest run --config vite.renderer.config.ts src/renderer/lib/event-transport.test.ts src/renderer/hooks/useRemoveProject.test.tsx` → FAIL.
- [ ] **Step 3:** Implement as in the upstream diff.
- [ ] **Step 4:** Same command → PASS; `npm run typecheck` (frontend) clean.
- [ ] **Step 5:** Commit `perf(board): refresh only the sessions an event names`.

### Task 5: Batched invalidations (AO #10575, `65d20040b`)

**Files:**
- Modify: `frontend/src/renderer/lib/event-transport.ts`
- Test: `frontend/src/renderer/lib/event-transport.test.ts`

**Interfaces:**
- Produces: `flushPending()` and the remote refresh run inside `notifyManager.batch(...)`; terminal-title events set `shellTerminalsInvalidationPending` and go through `scheduleFlush()`; remote bursts coalesce on the `INVALIDATE_WINDOW_MS` leading/trailing window; remote timers are cleared on disconnect and teardown; `lastEventFlushAt` is separate from `lastRefreshAt`.

- [ ] **Step 1:** Add tests: a burst of terminal-title events within one window causes one invalidation; a disconnected remote host leaves no pending timer.
- [ ] **Step 2:** Run the event-transport test file → FAIL.
- [ ] **Step 3:** Implement as in the upstream diff, on top of Task 4.
- [ ] **Step 4:** Event-transport tests, `npm run typecheck`, then the full renderer vitest suite → PASS.
- [ ] **Step 5:** Commit `perf(renderer): batch event-stream query invalidations`.

## PR 2 — interface (`.claude/worktrees/wf67b`)

Tasks run in series (shared `styles.css`, `ChatWorkspace.tsx`, `useSessionPreviewHover.ts`).

### Task 6: Chat streaming without re-renders (AO #9522, `e42eac440`)

**Files:** `frontend/src/renderer/components/chat/ChatWorkspace.tsx`, `chat/SessionChatSurface.tsx`, `chat/ChatTimelineItems.tsx`, `chat/ActivityRun.tsx`, `hooks/useConversation.ts`, `hooks/useWorkspaceQuery.ts`; test `hooks/mergeConversationPages.test.ts`.

**Interfaces:**
- Produces: `mergeRemoteConversationTail` returns the same item and turn object for unchanged rows; `TimelineItem`, `ActivityRun`, `ActivityRow`, `AssistantMessage` are `React.memo`; composer props/callbacks are stable (Delegient's existing `useStableCallback` if present, else a local equivalent).

- [ ] **Step 1:** Port the upstream reference-preservation test in `mergeConversationPages.test.ts`.
- [ ] **Step 2:** Run it → FAIL.
- [ ] **Step 3:** Implement the four groups from the upstream diff that apply.
- [ ] **Step 4:** Run `npx vitest run --config vite.renderer.config.ts src/renderer/hooks src/renderer/components/chat` → PASS.
- [ ] **Step 5:** Commit `perf(chat): stop composer and timeline re-renders during streaming`.

### Task 7: `:has()` targets and tail-only refresh after send (AO #9638, `f0e8ae31f`)

**Files:** `frontend/src/renderer/styles.css`, `hooks/useConversation.ts` (`invalidateSession` after a local send), components whose class changes with the selector rewrite, `packages/product-ui/src/SessionInspectorView.tsx` if the same rule applies; tests `src/renderer/has-selector-targets.test.ts` (new), `hooks/useConversation.test.tsx`, `hooks/useConversation.local-tail.test.ts`.

**Interfaces:**
- Produces: no `styles.css` rule has a `:has()` ancestor followed by a bare tag or `[data-slot]`; after a local send, only the tail is read, with retry after a race and full reload when the tail cannot merge.

- [ ] **Step 1:** Port `has-selector-targets.test.ts` and the send/tail tests (tail read after send; retry after a race; gives up after repeated races).
- [ ] **Step 2:** Run them → FAIL.
- [ ] **Step 3:** Rewrite each offending rule to target its own class or a rare attribute; implement the tail-only refresh. Skip the Quick Details hunks.
- [ ] **Step 4:** Run the new tests and `src/renderer/hooks`, `src/renderer/components/chat` → PASS.
- [ ] **Step 5:** Commit `perf(chat): stop a send from restyling and re-paging the whole chat`.

### Task 8: Sidebar hover and document flags (AO #9492, `87a9bd2ad`)

**Files:** `styles.css`, `components/Sidebar.tsx`, `hooks/useSessionPreviewHover.ts`, `components/SessionArchiveDialog.tsx`, the side-chats component (`IndependentSideChats`, path as found; skip if absent), `src/main/browser-view-host.ts`, the components that own the replaced `html:has()`/`body:has()` rules; tests `style-invalidation.test.ts`, `Sidebar.test.tsx`, `useSessionPreviewHover.test.tsx`.

**Interfaces:**
- Produces: `useDocumentFlag(name: string, on: boolean): void` setting `data-<name>` on `<html>`; hover intent 140 ms cold / 50 ms warm; `SessionRowMutationsContext` provided once by `Sidebar`; hidden idle non-audible non-localhost browser tabs frozen after 60 s.

- [ ] **Step 1:** Port the `style-invalidation.test.ts` guard (no root `html:has`/`body:has`, no `:has()` inside `:is()`) and the updated Sidebar and hover tests.
- [ ] **Step 2:** Run them → FAIL.
- [ ] **Step 3:** Implement the four groups from the upstream diff that apply.
- [ ] **Step 4:** Run `src/renderer/components/Sidebar.test.tsx src/renderer/hooks src/renderer/style-invalidation.test.ts` and `src/main` tests → PASS.
- [ ] **Step 5:** Commit `perf(sidebar): cut hover and switch style work`.

### Task 9: Preview highlight without `:has(:hover)` (AO #10815, `61a113b9d`)

**Files:** `styles.css`, `hooks/useSessionPreviewHover.ts`, `hooks/useTitleMarquee.ts`, `components/SessionsBoardAdapters.tsx`; test `style-invalidation.test.ts`.

**Interfaces:**
- Produces: `data-preview-lit` on the open row (`.group\/nav-row[data-preview-lit]`); marquee distance updates debounced 150 ms; `SessionPreviewCardAdapter` passes `live={false}`. Only the `Sidebar.tsx` side.

- [ ] **Step 1:** Extend `style-invalidation.test.ts` to forbid `:has(...:hover)` in `styles.css`.
- [ ] **Step 2:** Run it → FAIL if Delegient has such a rule (if it passes, the CSS part is absent: report and port the marquee and `live={false}` parts only).
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the style test, hover and Sidebar tests → PASS.
- [ ] **Step 5:** Commit `perf(sidebar): stop row hover restyling the whole sidebar`.

### Task 10: Window resize work (AO #10512, `09e9e29a6`)

**Files:** `frontend/src/main.ts`, `src/main/window-composition.ts`, `hooks/useWindowZoomFactor.ts`, `components/TitlebarNav.tsx`, `components/Sidebar.tsx`, `hooks/useResizable.ts`, `hooks/useCenterPanelBox.ts`, `components/HarnessUpdateNotice.tsx`, `hooks/useEdgeFade.ts`, `chat/ChatWorkspace.tsx`, `styles.css`.

**Interfaces:**
- Produces: native chrome sync debounced 120 ms on `resize`, flushed on `resized`, cleared on `closed`; `window:zoom` sent only when the factor changes (`lastSentZoomFactor`); `createWindowComposition` skips unchanged bounds and visibility.

- [ ] **Step 1:** Add a `window-composition.test.ts` case: the same bounds twice call `setBounds` once; and a zoom test: same factor twice sends one `window:zoom`.
- [ ] **Step 2:** Run them → FAIL.
- [ ] **Step 3:** Implement as in the upstream diff, keeping macOS transparency unchanged.
- [ ] **Step 4:** Run the touched suites (`window-composition`, `useWindowZoomFactor`, `TitlebarNav`, `Sidebar`, `useResizable`, `HarnessUpdateNotice`, `useEdgeFade`, `ChatWorkspace`) → PASS.
- [ ] **Step 5:** Commit `perf(desktop): eliminate per-pixel resize IPC and forced layouts`.

### Task 11: Renderer CPU while agents work (AO #10028, `73a874936`)

**Files:** query hooks that spread their results, the shell layout, `useRemoteHosts`, `SessionView.tsx`, `lib/focus-visible-within.ts` (new), spinner and `chat/LatticeLoader.tsx`, a `WorkingSweep` component for the working label, `styles.css`; tests `lib/focus-visible-within.test.ts`, `chat/LatticeLoader.test.tsx`, `chat/WorkingSweep.test.tsx`, updated hook tests.

**Interfaces:**
- Produces: `installFocusVisibleWithin(root: Document): () => void` keeping `data-focus-visible-within` on ancestors of the focus-visible element; spinners animate a wrapping span; lattice dots carry their offset in their own keyframes; working shimmer is a masked copy moved by `transform`.

- [ ] **Step 1:** Port `focus-visible-within.test.ts` (attribute set on ancestors on keyboard focus, cleared on blur and on pointer focus), the `LatticeLoader` and `WorkingSweep` tests.
- [ ] **Step 2:** Run them → FAIL.
- [ ] **Step 3:** Implement the applicable groups; replace every `X:has(:focus-visible)` rule with `X[data-focus-visible-within]`. Skip Quick Details, `CloudSuggestionsHost`, `SessionMarkerGlyph`, and any `SessionInspectorRail` rework that only serves Quick Details.
- [ ] **Step 4:** Run the full renderer vitest suite and `npm run typecheck`, `npm run typecheck:e2e` → PASS.
- [ ] **Step 5:** Commit `perf(desktop): cut renderer CPU while agents work`.

### Task 12: Pause work while hidden or inactive (AO #10569, `18f9a815d`)

**Files:** `lib/window-activity.ts` (new), `renderer/main.tsx`, `styles.css`, `components/BackgroundTasks.tsx`, `components/HarnessUpdateNotice.tsx`, `frontend/src/main.ts`, `test/setup.ts`.

**Interfaces:**
- Produces: `installWindowActivity(doc: Document, win: Window): () => void` mirroring `data-window-hidden="true"` and `data-window-inactive="true"` on `<html>`; all animations paused when hidden, decorative infinite ones when inactive; 1 s elapsed renders skipped while hidden and refreshed on `visibilitychange`; the main-process telemetry retry timer runs only while a retry is pending.

- [ ] **Step 1:** Add `window-activity.test.ts`: hiding sets `data-window-hidden`, blur sets `data-window-inactive`, both clear on show/focus.
- [ ] **Step 2:** Run it → FAIL.
- [ ] **Step 3:** Implement; skip `CloudSessionStartupLoader`.
- [ ] **Step 4:** Run `BackgroundTasks`, `HarnessUpdateNotice`, desktop telemetry controller tests and the new test → PASS.
- [ ] **Step 5:** Commit `perf(desktop): pause decorative work when hidden or unfocused`.

## Finish (per PR)

- [ ] Full checks: PR 1 — `go build ./...`, `go vet ./...`, lint, race tests for `storage/sqlite/...`, `service/session/...`, `daemon/...`, `httpd/...`; `npm run sqlc` and `npm run api` with no drift; renderer vitest. PR 2 — typecheck, typecheck:e2e, full vitest, renderer smoke (`npm run test:e2e:renderer` in `frontend`).
- [ ] PR 2 only: A/B against `main` with `DELEGIENT_PERF_BENCH=1 DELEGIENT_PERF_PRODUCTION=1 npx playwright test e2e/chat-performance.spec.ts e2e/session-switch-performance.spec.ts`; report the numbers, say what was not measured.
- [ ] Manual check in the real desktop app, light and dark: sidebar hover, spinners, working shimmer, lattice loader, chat send in a long chat, window resize.
- [ ] Push the branch and open the PR (`Refs #67`, no AI attribution); leave CI and integration to the person.
