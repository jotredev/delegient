# #90 Who needs you — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** «Te necesita» only when the person has to act; worker reports are pending until answered; the orchestrator shows «Esperando tu respuesta» while it waits on the person.

**Architecture:** The daemon derives a worker's pending report on read (latest report + session facts) and exposes it on `domain.Session`; the single kanban derivation (`contract.DeriveKanbanPresentation`) gains a «Needs orchestrator» status; the workflow reader and the chat read those facts instead of guessing. The orchestrator's prompt tells it to ask through its question tool, which already drives `waiting_input`.

**Tech Stack:** Go (backend), React + TS (frontend renderer), packages/product-ui, packages/mobile, i18n JSON (10 locales).

**Spec:** `docs/superpowers/specs/2026-12-21-88-unified-workflow-states-design.md` (sections «Worker», «Orchestrator», «Worker reports in the chat», «Decisions taken with the person», «Calls made after the builder check»). Issue #90.

## Global Constraints

- State is derived when read, never stored as display truth; no DB migration (sqlc query additions are fine).
- Reports always go to the orchestrator. «Te necesita» (DisplayNeedsInput / DisplayBlocked) only comes from the session itself waiting on the person, never from a report.
- Wire value for the new status: `DisplayNeedsOrchestrator = "Needs orchestrator"`, column `building`, grey/idle tone, glyph dot, `needsYou=false`. Precedence (spec): Integrado → Te necesita → Corrigiendo → Trabajando → **Necesita al orquestador** → Cambios pedidos → … (it applies only when the agent is not active and not waiting on the person).
- All visible strings via i18n in the 10 locales (`frontend/src/renderer/i18n/{en,es,de,fr,ja,ko,pt-BR,ru,tr,zh-CN}.json`), real translations (never English copies in non-English files). Spanish copy is fixed below.
- Code, identifiers, commits in English. No AI attribution in commits.
- Regenerate API types with `npm run api` (repo root) after Go JSON shape changes; commit `openapi.yaml` and `frontend/src/api/schema.ts`.

Spanish copy (es.json):
- `displayStatus.needsOrchestrator`: «Necesita al orquestador»
- `workflow.worker.pendingReport`: «Necesita al orquestador: {{note}}»
- `workflow.plan.waitingForYou`: «Esperando tu respuesta»
- `shell.orchestratorWaiting`: «Esperando tu respuesta»
- `chat.plan.waitingForYou`: «Esperando tu respuesta»
- `chat.reports.state.needsInput`: «necesita al orquestador» · `chat.reports.state.stuck`: «atascado» · `chat.reports.state.done`: «terminado» · `chat.reports.state.checkpoint`: «avance»
- `chat.reports.pending_one/_other/_many`: «{{count}} pendiente» / «{{count}} pendientes» / «{{count}} pendientes» (replaces `chat.reports.needsYou_*`, which are removed)
- `chat.background.neededYou` becomes «pidió ayuda» (en «asked for help»)

## Review Focus

1. A report answered by `delegient send` from the orchestrator (or the person) after it → no longer pending anywhere (sidebar, board, workflow line, chat counter).
2. A newer `done`/`checkpoint` report after a `needs_input` → not pending.
3. A worker that is active (working) with an old pending report shows «Trabajando», not «Necesita al orquestador».
4. A worker waiting on a permission prompt shows «Te necesita» even with a pending report.
5. Orchestrator with an open question-tool request → IssueNode pill, project orchestrator button and the plan's in-progress step say «Esperando tu respuesta»; when answered they go back.

---

### Task 1: Pending report fact + «Needs orchestrator» status (backend)

**Files:**
- Modify: `backend/internal/domain/report.go` (add `PendingReport`, `IsReportPending`)
- Modify: sqlc query file for reports under `backend/internal/storage/sqlite/` (add `LatestReportBySession`), regenerate with `npm run sqlc`; `backend/internal/storage/sqlite/store/report_store.go`
- Modify: `backend/internal/domain/session.go` (field `PendingReport *PendingReport \`json:"pendingReport,omitempty"\``)
- Modify: `backend/internal/service/session/kanban.go` + `service.go` (load latest report, compute pending, fill the session field and `KanbanSessionFacts.PendingReport`)
- Modify: `backend/pkg/contract/kanban.go` (`DisplayNeedsOrchestrator`, fact `PendingReport bool`, precedence, column mapping, enum tags on `domain.Session` display status)
- Test: `backend/internal/domain/report_test.go`, `backend/pkg/contract/kanban_test.go`, session service test next to the existing kanban/reviewer-status tests

**Interfaces:**
- Produces:
  - `type PendingReport struct { State ReportState \`json:"state"\`; Note string \`json:"note"\`; CreatedAt time.Time \`json:"createdAt"\` }`
  - `func IsReportPending(r ReportRecord, latestInteractionAt *time.Time, terminated bool) bool` — true iff `r.State` is `ReportNeedsInput` or `ReportStuck`, the session is not terminated, and `latestInteractionAt` is nil or not after `r.CreatedAt`. Called only with the session's **latest** report (a newer report replaces older ones).
  - `domain.Session.PendingReport` set only when pending (Note = first line of the report note, trimmed to 140 runes).
  - `contract.DisplayNeedsOrchestrator = "Needs orchestrator"`, `KanbanSessionFacts.PendingReport bool`.
- "Answered" uses `Metadata.LatestInteractionAt` (includes orchestrator `delegient send` and human prompts).

- [ ] Step 1: tests for `IsReportPending`: needs_input with no interaction → true; stuck → true; done/checkpoint → false; interaction after report → false; interaction before → true; terminated → false.
- [ ] Step 2: contract tests: idle worker, no PR, `PendingReport` → `Needs orchestrator`/building; same with PR open and CI passing → `Needs orchestrator` (beats Changes requested / CI failing / review states); active worker with pending → `Working`; `waiting_input` with pending → `Needs input`; merged → `Merged`.
- [ ] Step 3: service test: a session whose latest report is needs_input and no later interaction gets `PendingReport` and displayStatus `Needs orchestrator`; after a later interaction it gets neither.
- [ ] Step 4: implement; run `cd backend && go test ./internal/domain/... ./pkg/contract/... ./internal/service/session/... ./internal/storage/...` → PASS.
- [ ] Step 5: commit `feat: derive pending worker reports and the Needs orchestrator status (#90)`.

### Task 2: Workflow reader + orchestrator prompt + API types

**Files:**
- Modify: `backend/internal/service/workflow/view.go`, `reader.go` (+ `facts.go` if the snapshot needs it)
- Modify: `backend/internal/session_manager/prompt.go` (`orchestratorSystemPrompt`, «Operating Rules»)
- Regenerate: `backend/internal/httpd/apispec/openapi.yaml`, `frontend/src/api/schema.ts` (`npm run api`)
- Test: `backend/internal/service/workflow/reader_test.go`, `backend/internal/session_manager/prompt_test.go` (or the existing prompt test)

**Interfaces:**
- Consumes: `domain.Session.PendingReport` (Task 1).
- Produces:
  - `NodeView.PendingReport *domain.PendingReport \`json:"pendingReport,omitempty"\`` copied from the worker's session (like `DisplayStatus`).
  - `PlanView.OrchestratorWaiting bool \`json:"orchestratorWaiting"\`` — true when the orchestrator session's activity is `waiting_input` (a question or permission is open).
  - Prompt bullet (exact text, under Operating Rules): `- When you need a decision or an answer from the human, ask it with your agent's question tool (for example AskUserQuestion) and wait for the answer. Never end a turn with a plain-text question: Delegient shows the person "waiting for your answer" only while that tool is open.`

- [ ] Step 1: reader tests: worker node carries `pendingReport` when its session has one, none otherwise; plan `orchestratorWaiting` true when the orchestrator session activity is waiting_input, false when idle/active.
- [ ] Step 2: prompt test asserts the bullet is present in the orchestrator prompt and absent from the worker prompt.
- [ ] Step 3: implement; `npm run api`; `cd backend && go test ./internal/service/workflow/... ./internal/session_manager/... -run 'Prompt|Reader|Workflow'` → PASS; `cd frontend && npm run typecheck` → clean.
- [ ] Step 4: commit `feat: expose pending reports and the orchestrator's open question to the workflow (#90)`.

### Task 3: Presentation of «Needs orchestrator» (product-ui, renderer, mobile)

**Files:**
- Modify: `packages/product-ui/src/session-presentation.ts` (+ test): row for `Needs orchestrator` → `{labelKey:"displayStatus.needsOrchestrator", tone: idle/grey, glyph: dot, spinning:false, needsYou:false}`.
- Modify: renderer copy of the presentation if it has its own table (`frontend/src/renderer/lib/session-presentation.ts`), and any exhaustive switch the typecheck flags.
- Modify: mobile: `packages/mobile` board zone (`agentsView.ts` `boardZoneOf`) and project chips (`orchestratorView.ts`) — "needs you" comes from `getDisplayStatusPresentation(displayStatus).needsYou` (so Your review, Review failed, Commented count, Needs orchestrator does not).
- Modify: i18n 10 locales `displayStatus.needsOrchestrator`.
- Test: product-ui test, mobile tests for the zone.

- [ ] Step 1: failing tests (product-ui row; mobile: `Your review` → needs_you zone, `Needs orchestrator` → not).
- [ ] Step 2: implement; run `cd packages/product-ui && npx vitest run`, `cd packages/mobile && npm run typecheck && npm test`, `cd frontend && npm run typecheck && npx vitest run --config vite.renderer.config.ts src/renderer/i18n` → PASS.
- [ ] Step 3: commit `feat: show Needs orchestrator and count only real needs-you on mobile (#90)`.

### Task 4: Workflow map — pending report line, orchestrator waiting pill, tally

**Files:**
- Modify: `frontend/src/renderer/components/workflow/WorkerNode.tsx` (one line under the body, grey `text-(--sb-muted)`-style like the existing `returned` line, truncated, `title` with full note): `t("workflow.worker.pendingReport", {note})` when `node.pendingReport`.
- Modify: `frontend/src/renderer/components/workflow/IssueNode.tsx` + `lib/workflow-presentation.ts` (`planStatusView` or a new `issuePillView(plan)`): when `plan.orchestratorWaiting` → tone `needs-you`, glyph `wait`, label `workflow.plan.waitingForYou`.
- Modify: the issue tally (`issueTally`, find with grep) so it counts from `displayStatus` (via `workerPillView`), not the timing `state`.
- Modify: worker detail panel summary if it shows the latest report state (keep consistent; optional if nothing shows it).
- i18n: `workflow.worker.pendingReport`, `workflow.plan.waitingForYou` (10 locales).
- Test: `components/workflow/WorkflowNodes.test.tsx`, `lib/workflow-presentation.test.ts`.

- [ ] Step 1: failing tests: worker with `pendingReport` renders the line with the note; without it nothing; issue node with `orchestratorWaiting` shows «Waiting for your answer» (en) with the needs-you tone; tally uses displayStatus.
- [ ] Step 2: implement; `cd frontend && npx vitest run --config vite.renderer.config.ts src/renderer/components/workflow src/renderer/lib && npm run typecheck` → PASS.
- [ ] Step 3: commit `feat: show pending reports and the orchestrator's question on the workflow map (#90)`.

### Task 5: Chat — structured pending, i18n report labels, orchestrator waiting

**Files:**
- Modify: `frontend/src/renderer/components/chat/WorkerUpdates.tsx`:
  - `STATES` labels → i18n keys `chat.reports.state.{needsInput,stuck,done,checkpoint}` (add checkpoint).
  - `needsYouNow` → `pendingNow(update, sessions)`: attention state AND newest for that worker AND that worker's session currently has `pendingReport` (from the sessions store). Resolved reports keep their history row without the attention styling.
  - `ReportsLine` counter uses `chat.reports.pending_*` and counts only pending.
  - `waitingState` English labels for spawned rows → existing `displayStatus.*` i18n keys.
- Modify: `frontend/src/renderer/stores/orchestrator-reply-store.ts` consumer of `indexWorkerUpdates` if the signature changes.
- Modify: `frontend/src/renderer/components/OrchestratorReplyIcon.tsx` + its state source: new reply state `"waiting"` when the orchestrator session activity is `waiting_input`; precedence waiting > unread > working; amber badge; label `shell.orchestratorWaiting`.
- Modify: `frontend/src/renderer/components/chat/TurnPlan.tsx` + caller in `ChatWorkspace.tsx`: prop `waitingOnYou` (true while the conversation has an open input/question request); the in-progress step text shows `t("chat.plan.waitingForYou")` instead of its own text.
- i18n: all keys above in 10 locales; remove `chat.reports.needsYou_*`; update `chat.background.neededYou`.
- Test: `components/chat/ChatWorkspaceWorkerUpdates.test.tsx` (update «1 needs you» assertions to the pending rule), `TurnPlan` test, `OrchestratorReplyIcon` test.

- [ ] Step 1: failing tests: a needs_input report whose worker session has no `pendingReport` is not counted and not styled as attention; one with `pendingReport` counts «1 pending»; labels come from i18n; TurnPlan with `waitingOnYou` shows «Waiting for your answer» on the active step; reply state `waiting` renders and labels.
- [ ] Step 2: implement; `cd frontend && npx vitest run --config vite.renderer.config.ts src/renderer/components/chat src/renderer/components/OrchestratorReplyIcon* src/renderer/stores src/renderer/i18n && npm run typecheck` → PASS.
- [ ] Step 3: commit `feat: chat reports resolve when answered and the orchestrator shows when it waits on you (#90)`.

### Task 6: Full verification

- [ ] `cd backend && go test ./...` (known local-only adapter/tmux/session_manager failures also fail on main), `npm run lint`-equivalent `golangci-lint` if available.
- [ ] `cd frontend && npm run typecheck && npm run typecheck:e2e && npx vitest run --config vite.renderer.config.ts`.
- [ ] `cd packages/product-ui && npx vitest run`; `cd packages/mobile && npm run typecheck && npm test`.
- [ ] `grep` the e2e smoke specs for «needs you» text and update if they assert it.
