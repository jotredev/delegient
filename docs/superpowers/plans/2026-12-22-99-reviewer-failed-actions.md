# Reviewer failed: what happened and what to do (#99) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When a sub-issue's reviewer fails (status `failed`), the workflow map's reviewer panel says what happened and offers Retry / Change reviewer / Open conversation; cards never overflow and count the failed attempts.

**Architecture:** The workflow reader adds the failing streak (attempts since the last verdict, last reason and time) to `ReviewerView`. The renderer derives one presentation from it for the panel and the card, calls the existing review endpoints for the actions, and opens the worker session on its reviewer tab through a small request store consumed by `SessionView`.

**Tech Stack:** Go (backend/internal/service/workflow), OpenAPI codegen (`npm run api`), React + TanStack Query + i18next (frontend/src/renderer).

**Spec:** GitHub issue #99 (approved design, including the decisions below).

## Global Constraints

- Approved decisions: "Change reviewer" switches the reviewer **of that worker** persistently (`POST /api/v1/sessions/{sessionId}/reviews/switch`) and then relaunches (`POST .../reviews/trigger` with `rerun: true`). "Open conversation" navigates to the worker session with its reviewer tab selected (chat or terminal).
- Actions show only when `reviewer.status === "failed"`.
- UI copy: English in `en.json`, the Spanish below verbatim in `es.json`, translated into the other 8 locales in `frontend/src/renderer/i18n/`. No other copy changes.
- Read `DESIGN.md` before UI work; buttons from `components/ui/*` (shadcn), DESIGN.md button sizes.
- Never change any agent prompt. No new dependencies.
- Commits in English, no AI attribution lines of any kind.
- Commands: Go `cd backend && go test ./internal/service/workflow/...`; codegen `npm run api` (repo root); renderer `cd frontend && npx vitest run --config vite.renderer.config.ts <files>`; `npm run typecheck`.

## Copy (en / es)

| key | en | es |
|---|---|---|
| `workflow.reviewer.failure.title` | What happened | Qué pasó |
| `workflow.reviewer.failure.summary_one` | {{count}} attempt without a verdict. Last reason: {{reason}}. | {{count}} intento sin veredicto. Último motivo: {{reason}}. |
| `workflow.reviewer.failure.summary_other` | {{count}} attempts without a verdict. Last reason: {{reason}}. | {{count}} intentos sin veredicto. Último motivo: {{reason}}. |
| `workflow.reviewer.failure.reason.preflight_failed` | the pre-launch check failed | falló la comprobación previa |
| `…reason.launch_failed` | the reviewer could not be launched | no se pudo lanzar el revisor |
| `…reason.never_started` | it did not start in time | no llegó a arrancar a tiempo |
| `…reason.exited_during_launch` | it closed while starting | se cerró mientras arrancaba |
| `…reason.turn_ended_without_submit` | it finished without recording its verdict | terminó sin registrar su veredicto |
| `…reason.process_exited` | its process closed before finishing | su proceso se cerró antes de terminar |
| `…reason.timed_out` | it ran out of time | se quedó sin tiempo |
| `…reason.daemon_restarted` | Delegient restarted during the review | Delegient se reinició durante la revisión |
| `…reason.cancel_unconfirmed` | it was stopped and did not confirm it | se detuvo y no lo confirmó |
| `…reason.unknown` | no reason was recorded | no quedó registrado el motivo |
| `workflow.reviewer.actions.title` | What you can do | Qué puedes hacer |
| `workflow.reviewer.actions.retry` | Retry review | Reintentar revisión |
| `workflow.reviewer.actions.switch` | Change reviewer | Cambiar revisor |
| `workflow.reviewer.actions.open` | Open conversation | Abrir conversación |
| `workflow.reviewer.actions.failed` | Could not do it: {{error}} | No se pudo: {{error}} |
| `workflow.reviewer.failedRounds_one` | {{count}} failed attempt (the last one {{time}}) | {{count}} intento fallido (el último, {{time}}) |
| `workflow.reviewer.failedRounds_other` | {{count}} failed attempts (the last one {{time}}) | {{count}} intentos fallidos (el último, {{time}}) |
| `workflow.reviewer.rulesNoVerdict` | It did not record a verdict, so no rule was checked. | No llegó a registrar un veredicto: no hay reglas comprobadas. |
| `workflow.reviewer.attemptsNoVerdict_one` | {{count}} attempt without a verdict | {{count}} intento sin veredicto |
| `workflow.reviewer.attemptsNoVerdict_other` | {{count}} attempts without a verdict | {{count}} intentos sin veredicto |

`{{time}}` uses the relative-time helper the workflow panel already uses (e.g. "6 h ago" / "hace 6 h").

## Review Focus

1. A failed streak after an earlier verdict: only runs **after** the newest verdicted run count; older failures before a verdict do not.
2. A verdict after failures resets the streak to 0 (no failure block, no actions).
3. An unknown or empty `failureReason` shows the `unknown` text, never a raw enum or an i18n key.
4. Double click on Retry/Change: the button is disabled while its request is pending; an API error shows `actions.failed` in the panel.
5. Open conversation when the reviewer tab does not exist (session inactive, reviewer stopped): the session still opens; nothing throws.

---

### Task 1: Failing streak in the workflow reviewer view (backend + API)

**Files:**
- Modify: `backend/internal/service/workflow/view.go` (`ReviewerView`)
- Modify: `backend/internal/service/workflow/reader.go` (`buildReviewer`)
- Test: `backend/internal/service/workflow/reader_test.go`
- Regenerate: `backend/internal/httpd/apispec/openapi.yaml`, `frontend/src/api/schema.ts` via `npm run api`

**Interfaces:**
- Produces: `ReviewerView.FailedAttempts int json:"failedAttempts"` and `ReviewerView.LastFailure *ReviewerFailureView json:"lastFailure,omitempty"` with `type ReviewerFailureView struct { Reason string json:"reason"; At time.Time json:"at" }`. `Reason` is the run's `FailureReason` (may be empty); `At` is the run's `EndedAt` or, when nil, its `CreatedAt`.

- [ ] **Step 1: Failing test** `TestBuildReviewerReportsTheFailingStreak` (table): runs (Snapshot.Runs is newest first)
  - no runs → `FailedAttempts 0`, `LastFailure nil`;
  - 3 failed, newest `turn_ended_without_submit` → 3, reason `turn_ended_without_submit`, `At` = newest failed run's EndedAt;
  - failed, verdict `approved`, failed, failed (oldest→newest) → 2 (only after the verdict);
  - failed, failed, then verdict `changes_requested` newest → 0, nil;
  - a `running`/`cancelled` run is not counted as failed.
- [ ] **Step 2:** run `cd backend && go test ./internal/service/workflow/ -run TestBuildReviewerReportsTheFailingStreak` → FAIL.
- [ ] **Step 3:** implement in `buildReviewer`: walk `snap.Runs` newest→oldest, stop at the first run with a verdict, count `domain.ReviewRunFailed` runs, remember the newest one.
- [ ] **Step 4:** test passes; `go test ./internal/service/workflow/...` green.
- [ ] **Step 5:** `npm run api`; confirm `failedAttempts` and `lastFailure` appear in `frontend/src/api/schema.ts`; `cd frontend && npm run typecheck` clean.
- [ ] **Step 6:** commit `feat(workflow): report the reviewer's failing streak (#99)`.

### Task 2: Reviewer panel and card copy (presentation, i18n)

**Files:**
- Modify: `frontend/src/renderer/lib/workflow-panel-model.ts`
- Modify: `frontend/src/renderer/components/workflow/panel/ReviewerPanel.tsx`
- Modify: `frontend/src/renderer/components/workflow/ReviewerNode.tsx`
- Modify: `frontend/src/renderer/i18n/*.json` (10 locales)
- Test: `ReviewerPanel.test.tsx`, `workflow-panel-model` test, `ReviewerNode`/WorkflowNodes test
- Fixture: add a failed reviewer (status `failed`, `failedAttempts: 9`, `lastFailure` `turn_ended_without_submit`) to the dev workflow demo fixture used by `localStorage["delegient.dev.workflowDemo"]="midflight"`.

**Interfaces:**
- Consumes: Task 1 fields.
- Produces: `reviewerFailureView(reviewer: ReviewerView): { attempts: number; reasonKey: string; at: string } | null` in `workflow-panel-model.ts` — null unless `failedAttempts > 0`; `reasonKey` is `workflow.reviewer.failure.reason.<reason>` for the 9 known reasons, else `…reason.unknown`.

- [ ] **Step 1: Failing tests:**
  - `reviewerFailureView` returns null for 0 attempts, the right key for each known reason, `unknown` for `""` and for an unrecognized string.
  - Panel, status `failed`, 9 attempts: shows «What happened» with "9 attempts without a verdict. Last reason: it finished without recording its verdict."; Rounds shows "9 failed attempts (the last one …)" instead of `noRounds`; rules section shows `rulesNoVerdict` instead of `rulesUnavailable`; the "What happens next" section is not rendered.
  - Panel with a verdict round and 0 attempts: unchanged from today.
  - Card, `failedAttempts: 9` and no verdict rounds: subtitle "9 attempts without a verdict" instead of "Starts when the PR opens".
- [ ] **Step 2:** run them → FAIL.
- [ ] **Step 3:** implement; add copy to all 10 locales (table above; plural forms per locale's i18next rules).
- [ ] **Step 4:** tests pass; `npm run typecheck` clean; i18n parity test (if any) passes.
- [ ] **Step 5:** commit `feat(workflow): say what happened when the reviewer fails (#99)`.

### Task 3: Actions — Retry, Change reviewer, Open conversation

**Files:**
- Create: `frontend/src/renderer/components/workflow/panel/ReviewerFailureActions.tsx` (+ test)
- Create: `frontend/src/renderer/stores/reviewer-tab-request.ts` (+ test) — request store, modeled on the existing open-thread/mention-focus request pattern (`components/CloudMentionRuntime.tsx` `useOpenThreadInSession`).
- Modify: `ReviewerPanel.tsx` (render the actions under "What happened" when status `failed`)
- Modify: `frontend/src/renderer/components/SessionView.tsx` (consume the request: select the reviewer chat tab `reviewer-chat:<reviewId>` or the reviewer terminal target once available; clear the request)
- Modify: i18n already added in Task 2.

**Interfaces:**
- Produces: `requestReviewerTab(sessionId: string): void`, `takeReviewerTabRequest(sessionId: string): boolean` (or a hook equivalent) in `reviewer-tab-request.ts`.
- `ReviewerFailureActions({ workerSessionId, hostId, projectId, currentHarness })`:
  - Retry → `POST /api/v1/sessions/{sessionId}/reviews/trigger` body `{ rerun: true }`.
  - Change reviewer → a menu of the reviewer agents the inspector offers (same catalog `ReviewerPicker` uses), excluding the current one; choosing one calls `.../reviews/switch` `{ harness }` then `.../reviews/trigger` `{ rerun: true }`.
  - Open conversation → `requestReviewerTab(workerSessionId)` then `useNavigateToSession()(projectId, workerSessionId, hostId)`.
  - After a successful retry/switch, invalidate the workflow plan query so the panel refreshes.
  - Use the session's host client (`clientForSessionHost(hostId)`) as `SessionInspector` does.

- [ ] **Step 1: Failing tests:** retry posts `{ rerun: true }` to the worker's trigger endpoint; switch posts switch with the chosen harness then trigger; buttons disabled while pending; API error renders `actions.failed`; open calls `requestReviewerTab` and navigates; the menu excludes the current harness. Store: a request is taken once; a request for another session is not taken. SessionView: with a pending request and a reviewer chat available, the reviewer chat tab becomes active.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** implement.
- [ ] **Step 4:** tests pass; `npm run typecheck` clean.
- [ ] **Step 5:** commit `feat(workflow): retry, change reviewer, or open its conversation from the panel (#99)`.

### Task 4: Cards never overflow

**Files:**
- Modify: `frontend/src/renderer/components/workflow/WorkflowStatusPill.tsx`, `WorkflowNodeShell.tsx` (top row), `workflow-map.css` if needed
- Test: `WorkflowNodes` / pill tests

- [ ] **Step 1: Failing test:** the pill's label element truncates (class `truncate`/`min-w-0`, parent `max-w-full`) and carries the full label as its accessible tooltip/`title`; the top row keeps the time element from overlapping (time is `shrink-0`, pill container `min-w-0`).
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** implement; long Spanish labels («El revisor no terminó · necesita atención») stay inside the 1-card width.
- [ ] **Step 4:** tests pass; visual check in the dev web demo with the Task 2 fixture: worker #84-like card and its reviewer card show no overflow at default zoom.
- [ ] **Step 5:** commit `fix(workflow): status pills stay inside their card (#99)`.
