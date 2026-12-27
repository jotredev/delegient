# Unified states (#89, part 1 of #88) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One derived state per worker and reviewer, computed once in the daemon and rendered identically by the sidebar, the board and the workflow map.

**Architecture:** `contract.DeriveKanbanPresentation` (already current-head based and already feeding `domain.Session.DisplayStatus`) becomes the single derivation: it picks the governing PR as today, derives the status by the approved precedence, then the column *from* the status, and also derives a new `ReviewerStatus`. The workflow reader stops deriving its own pill states and exposes the session's `DisplayStatus` and `ReviewerStatus` (it already loads `domain.Session` through `GetSession`). The renderer gets one presentation table keyed by status that every surface uses.

**Tech Stack:** Go daemon (`backend/`), OpenAPI codegen (`npm run api`), React/TypeScript renderer (`frontend/`), shared `packages/product-ui`, Expo app `packages/mobile`, React Flow (`@xyflow/react`).

**Spec:** `docs/superpowers/specs/2026-12-21-88-unified-workflow-states-design.md` (read the state table, precedence and columns there; this plan pins the wire values).

## Global Constraints

- Code, identifiers, commits in English; no AI attribution in commits.
- Status is derived, never stored as display truth (`DESIGN.md` §5). No surface may compute its own status.
- Every visible string goes through i18n in the 10 locales: `de, en, es, fr, ja, ko, pt-BR, ru, tr, zh-CN` (`frontend/src/renderer/i18n/*.json`; `packages/mobile` has its own catalog).
- Colours: only `DESIGN.md` §5 tokens (`--color-status-working`, `-needs-you` (coral), `-validating` (rose), `-in-review` (amber), `-ready`, `-merged`, `-exited`, muted). No new tokens.
- Amber/red only for states where the person acts (see `needsYou` below).
- After changing Go types that appear in the API, run `npm run api` from the repo root and commit `backend/internal/httpd/apispec/openapi.yaml` and `frontend/src/api/schema.ts`.
- Do not change auto review, retry or CI behaviour. Do not touch `service/workflow/tracker.go` time segments (`WorkflowNodeState` stays as the timing state).
- Test commands: Go `cd backend && go test ./pkg/contract/... ./internal/service/...`; renderer `cd frontend && npx vitest run --config vite.renderer.config.ts <files>`; `cd frontend && npm run typecheck`; product-ui `cd packages/product-ui && npx vitest run`; mobile `cd packages/mobile && npm run typecheck && npm test`.

## Wire vocabulary (pinned)

`DisplayStatus` keeps its existing values except: **remove** `"Review scheduled"`; **add** `"Checking"` and `"Your review"`.

| DisplayStatus | Column | es label | Tone | needsYou |
|---|---|---|---|---|
| Working | building | Trabajando | working, spinner | no |
| Blocked | building | Te necesita | in-review, `?` | yes |
| Needs input | building | Te necesita | in-review, `?` | yes |
| Fixing CI failures | building | Corrigiendo | working, spinner | no |
| Addressing comments | building | Corrigiendo | working, spinner | no |
| Draft | building | Borrador | idle | no |
| Idle | building | Inactivo | idle | no |
| Interrupted | building | Interrumpido | idle | no |
| No signal | building | Sin señal | idle | no |
| Exited | building | Falló | failure | no |
| Checking | validating | Comprobando | validating | no |
| Awaiting review | validating | Esperando revisión | idle | no |
| Reviewing | validating | En revisión | validating, spinner | no |
| Changes requested | validating | Cambios pedidos | failure (coral) | no |
| CI failing | validating | CI fallando | failure (coral) | no |
| Merge conflicts | validating | Conflictos | failure (coral) | no |
| Review cancelled | validating | Revisión cancelada | idle | no |
| Retrying review | validating | El revisor no terminó · reintentando | idle | no |
| Waiting on base PR | validating | Esperando el PR base | idle | no |
| Your review | needs_review | Te toca revisar | in-review, `!` | yes |
| Review failed | needs_review | El revisor no terminó · necesita atención | in-review, `!` | yes |
| Commented | needs_review | Comentado | in-review, `!` | yes |
| Mergeable | ready | Listo para integrar | ready | no |
| Approved | ready | Listo para integrar | ready | no |
| Merged | ready | Integrado | merged | no |
| Closed without merge | ready | Cerrado sin integrar | idle | no |
| Terminated | archive | Terminado | idle | no |

Column labels (es): building «En desarrollo», validating «Validando», needs_review **«Tu turno»**, ready «Listo».

`ReviewerStatus` (new, `contract.ReviewerStatus`, JSON string):

| Value | es label | Tone |
|---|---|---|
| `no_pr` | Sin PR todavía | idle |
| `scheduled` | Programada | idle |
| `reviewing` | Revisando | validating, spinner |
| `approved` | Aprobó | ready |
| `changes_requested` | Pidió cambios | failure (coral) |
| `cancelled` | Cancelada | idle |
| `retrying` | No terminó · reintentando | idle |
| `failed` | No terminó · necesita atención | in-review, `!` |

Worker precedence (first match wins, over the governing PR's current-head facts): Terminated → Merged/Closed (no live PR) → Blocked/Needs input → active with CI failing (Fixing CI failures) or changes requested (Addressing comments) → active (Working) → no PR: Idle/Interrupted/No signal/Exited → Draft → Changes requested → CI failing → Merge conflicts → Review failed (retry exhausted) → Commented (external comments, no AO verdict) → Your review (CI finished, auto review off, no verdict) → Reviewing → Review cancelled → Retrying review → Waiting on base PR → Checking (CI pending) → Mergeable/Approved → Awaiting review.

Reviewer precedence: no PR (or only merged/closed) → `no_pr`; run running → `reviewing`; latest current-head verdict approved → `approved`; changes requested → `changes_requested`; cancelled → `cancelled`; failed and not `RetryExhausted` → `retrying`; failed and `RetryExhausted` → `failed`; otherwise (open or draft PR, nothing on the current head) → `scheduled`.

Invariant: `DisplayStatus == "Reviewing"` ⇒ `ReviewerStatus == "reviewing"`; `ReviewerStatus == "no_pr"` ⇔ the session has no live PR.

## Review Focus

1. A session with two live PRs: status and reviewer status must both come from the same governing PR (the one `placeSessionPR`/`outranksKanban` pick today).
2. Worker active while its reviewer runs: worker «Trabajando», reviewer «Revisando» (allowed); never worker «En revisión» with reviewer not `reviewing`.
3. Auto review off and CI still pending: «Comprobando», not «Te toca revisar».
4. Cancelled by hand vs failed with retries vs failed with retries exhausted: three distinct statuses (`Review cancelled`/`cancelled`, `Retrying review`/`retrying`, `Review failed`/`failed`).
5. Changes requested arriving while the workflow map is already shown: the coral return line and its label are drawn.

---

### Task 1: Single derivation in the contract

**Files:**
- Modify: `backend/pkg/contract/kanban.go` (DisplayStatus consts, `DeriveKanbanPresentation`, per-column helpers)
- Modify: `backend/internal/service/session/kanban.go` (fill `KanbanReviewRunFacts.Approved`)
- Modify: `backend/internal/domain/session.go:751-760` (enum tags; add `ReviewerStatus`)
- Modify: `backend/internal/service/session/service.go:~2136` (copy `presentation.ReviewerStatus` into the session)
- Test: `backend/pkg/contract/kanban_test.go`, `backend/internal/service/session/kanban_test.go`

**Interfaces:**
- Produces: `contract.DisplayStatus` values per the pinned table (`DisplayChecking = "Checking"`, `DisplayYourReview = "Your review"`, `DisplayReviewScheduled` removed); `type ReviewerStatus string` with consts `ReviewerNoPR, ReviewerScheduled, ReviewerReviewing, ReviewerApproved, ReviewerChangesRequested, ReviewerCancelled, ReviewerRetrying, ReviewerFailed`; `KanbanPresentation{Column, DisplayStatus, ReviewerStatus}`; `func KanbanColumnFor(DisplayStatus) KanbanColumn`; `KanbanReviewRunFacts.Approved bool`; `domain.Session.ReviewerStatus` JSON `reviewerStatus` with `enum:"no_pr,scheduled,reviewing,approved,changes_requested,cancelled,retrying,failed"`.

- [ ] **Step 1: Write failing table-driven tests** in `kanban_test.go`: `TestUnifiedPrecedence` with one case per precedence line above (facts → expected `DisplayStatus`, `Column`, `ReviewerStatus`), including the five Review Focus cases; `TestColumnComesFromStatus` asserting `KanbanColumnFor` for every pinned row; `TestReviewingInvariant` iterating all cases and asserting the invariant.
- [ ] **Step 2: Run** `cd backend && go test ./pkg/contract/...` — expect FAIL (new consts/fields undefined).
- [ ] **Step 3: Implement.** Keep the PR-selection loop; after choosing the governing PR derive the status by the precedence list, then `Column = KanbanColumnFor(status)`; derive `ReviewerStatus` from the same PR's `ReviewRun` facts. Replace the per-column helpers by one ordered function. Set `Approved` in `toContractKanbanPRFacts` from a current-head run with `VerdictApproved`.
- [ ] **Step 4: Fix existing tests** in `backend/pkg/contract` and `backend/internal/service/session` whose expectations encode the old column-first behaviour, changing only expectations the pinned table changes.
- [ ] **Step 5: Run** `cd backend && go test ./pkg/contract/... ./internal/service/... ./internal/domain/...` — expect PASS. Then `npm run api` at the repo root; expect `openapi.yaml` and `frontend/src/api/schema.ts` to change (new enum values, `reviewerStatus`).
- [ ] **Step 6: Commit** `feat(status): one derivation for worker and reviewer status (#89)`.

### Task 2: Workflow reader exposes the session's status

**Files:**
- Modify: `backend/internal/service/workflow/reader.go` (`NodeView`, `buildReviewer`), `facts.go` if the session is not already on the snapshot
- Modify: `backend/internal/domain/review_round.go` (rounds = runs with a verdict)
- Test: `backend/internal/service/workflow/reader_test.go`, `backend/internal/domain/review_round_test.go`

**Interfaces:**
- Consumes: `domain.Session.DisplayStatus`, `domain.Session.ReviewerStatus` (Task 1).
- Produces: `NodeView.DisplayStatus string` JSON `displayStatus` (empty when the node has no session); `ReviewerView.Status string` JSON `status` (`no_pr` when no session); `OrderReviewRounds` returns only runs whose `Verdict != VerdictNone`, oldest first.

- [ ] **Step 1: Failing tests:** `TestNodeViewUsesSessionStatus` (session with `DisplayStatus "Checking"` → node view `displayStatus == "Checking"`); `TestReviewerViewUsesSessionReviewerStatus` (open PR, no runs → `status == "scheduled"`, never `no_pr`); `TestRoundsSkipRunsWithoutVerdict` (runs: failed, approved, cancelled, changes_requested → 2 rounds, numbered 1 and 2).
- [ ] **Step 2: Run** `cd backend && go test ./internal/service/workflow/... ./internal/domain/...` — expect FAIL.
- [ ] **Step 3: Implement.** Keep `NodeView.State` and `ReviewerView.State` and the tracker unchanged (timing only). Check every other caller of `OrderReviewRounds` still makes sense with verdict-only rounds.
- [ ] **Step 4: Run** the same command — expect PASS; `npm run api`; commit `feat(workflow): cards read the session's derived status (#89)`.

### Task 3: One presentation table in the renderer (sidebar, board, hover card)

**Files:**
- Modify: `packages/product-ui/src/session-presentation.ts` (label keys, new table), `packages/product-ui/src/session-models.ts`, `packages/product-ui/src/SessionsBoardView.tsx` (`IN_PROGRESS_DISPLAY_STATUSES`, `boardSessionNeedsAttention`, `getBoardSessionStatusView`, column labels)
- Modify: `frontend/src/renderer/lib/session-presentation.ts` (`getSessionRowMarker`, `isSessionRowWorking`, `sessionNeedsInput`), `frontend/src/renderer/components/SessionLinkPreviewCard.tsx` (`compactPRStatus` tone)
- Modify: `frontend/src/renderer/i18n/*.json` (10 locales)
- Test: `packages/product-ui/src/session-presentation.test.ts`, `frontend/src/renderer/lib/session-presentation.test.ts`, `frontend/src/renderer/components/Sidebar.test.tsx`

**Interfaces:**
- Consumes: `DisplayStatus`, `ReviewerStatus` types from `frontend/src/api/schema.ts` (Task 1).
- Produces (in `packages/product-ui/src/session-presentation.ts`): `type StatusTone = "working" | "needs-you" | "validating" | "in-review" | "ready" | "merged" | "failure" | "idle"`; `type StatusGlyph = "spinner" | "question" | "alert" | "pr" | "merge" | "dot"`; `type StatusPresentation = { labelKey: string; tone: StatusTone; glyph: StatusGlyph; spinning: boolean; needsYou: boolean }`; `export const displayStatusPresentation: Record<DisplayStatus, StatusPresentation>` (values from the pinned table); `export const reviewerStatusPresentation: Record<ReviewerStatus, StatusPresentation>`; `export function needsYou(status: DisplayStatus): boolean`.

- [ ] **Step 1: Failing tests:** every `DisplayStatus` and `ReviewerStatus` has an entry and an `es` label equal to the pinned table; `needsYou` true exactly for Blocked, Needs input, Your review, Review failed, Commented; the board column header for `needs_review` reads «Tu turno»; sidebar marker for `Review failed` equals the board pill tone (same table).
- [ ] **Step 2: Run** the product-ui and renderer test files — expect FAIL.
- [ ] **Step 3: Implement.** Sidebar row marker, board pill, hover card pill and `compactPRStatus` tone all read `displayStatusPresentation`; delete `boardSessionNeedsAttention`, and make `sessionNeedsInput`/`sessionNeedsYou` delegate to `needsYou` (keep their names if other callers need them). Add/adjust i18n keys in all 10 locales (`displayStatus.checking`, `displayStatus.yourReview`, `reviewerStatus.*`, the column key for «Tu turno»); remove `displayStatus.reviewScheduled`.
- [ ] **Step 4: Run** the tests, `cd frontend && npm run typecheck`, and the i18n coverage test `frontend/src/renderer/i18n/renderer-coverage.test.ts` — expect PASS. Commit `feat(ui): one status presentation for sidebar, board and hover card (#89)`.

### Task 4: Workflow map pills and the return line

**Files:**
- Modify: `frontend/src/renderer/lib/workflow-presentation.ts`, `frontend/src/renderer/components/workflow/WorkerNode.tsx`, `ReviewerNode.tsx`, `WorkflowNodeShell.tsx`, `frontend/src/renderer/lib/workflow-graph.ts:84`
- Test: `frontend/src/renderer/lib/workflow-presentation.test.ts`, `frontend/src/renderer/components/workflow/*.test.tsx`, `frontend/src/renderer/lib/workflow-graph.test.ts`

**Interfaces:**
- Consumes: `NodeView.displayStatus`, `ReviewerView.status` (Task 2); `displayStatusPresentation`, `reviewerStatusPresentation` (Task 3).
- Produces: worker pill = `displayStatusPresentation[node.displayStatus]` when `displayStatus` is set, else today's `workerStateView(node.state)` (nodes without a session: queued, waiting deps, integrated, terminated); reviewer pill = `reviewerStatusPresentation[reviewer.status]`; `returned = reviewer.status === "changes_requested" && (worker displayStatus is "Addressing comments" or "Fixing CI failures" or "Working")`.

- [ ] **Step 1: Failing tests:** a worker node with `displayStatus "Checking"` renders «Comprobando»; a reviewer with `status "scheduled"` renders «Programada» and never «Espera el PR»; `ReturnLineAppearsWhenChangesArriveLater`: render the map with a node not returned, rerender with `reviewer.status = "changes_requested"` and worker `displayStatus = "Addressing comments"`, assert the `[data-workflow-return-label]` element exists.
- [ ] **Step 2: Run** those files — expect FAIL.
- [ ] **Step 3: Implement.** In `WorkflowNodeShell`, call `useUpdateNodeInternals()(id)` in an effect keyed on the handle set (the `ret-in`/`ret-out` presence) so React Flow re-measures when the return handles appear or disappear. Round dots read the (now verdict-only) rounds.
- [ ] **Step 4: Run** the tests and `cd frontend && npm run typecheck` — expect PASS. Commit `fix(workflow): cards show the unified status and draw the return line (#89)`.

### Task 5: Mobile follows the new vocabulary

**Files:**
- Modify: `packages/mobile/lib/workerRowMarker.ts`, `workerRowPullRequest.ts`, `worker-list-row.tsx`, `agentsView.ts`, `cloud/mapping.ts`, `app/review/[sessionId].tsx`, `packages/mobile/lib/api.ts` and the mobile i18n catalog
- Test: the matching `packages/mobile/lib/*.test.ts`

**Interfaces:**
- Consumes: `DisplayStatus` values (Task 1); reuse `displayStatusPresentation`/`needsYou` from `packages/product-ui` if mobile already imports product-ui, otherwise mirror the pinned table.

- [ ] **Step 1: Failing test:** the mobile row marker for `"Your review"` and `"Review failed"` is the amber review marker; `"Checking"` has a label; no reference to `"Review scheduled"` remains (`grep` in the test or a type-level exhaustiveness check).
- [ ] **Step 2: Run** `cd packages/mobile && npm test -- <files>` — expect FAIL.
- [ ] **Step 3: Implement** the mapping changes and labels.
- [ ] **Step 4: Run** `cd packages/mobile && npm run typecheck && npm test` — expect PASS. Commit `feat(mobile): follow the unified status vocabulary (#89)`.

## Order

Task 1 first. Then Tasks 2, 3 and 5 in parallel (disjoint files). Task 4 after 2 and 3.
