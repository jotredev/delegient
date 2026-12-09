# Workflow Map («Flujo de trabajo» tab) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. **The person watches this work visually: stop at every `CHECKPOINT` and show the real desktop app (or `delegient preview`) before starting the next milestone.**

**Goal:** The orchestrator session gets a «Flujo de trabajo» (Workflow) tab that draws the issue's plan as a node map (issue -> workers -> reviewers -> final PR -> sync with main -> end point), live from the #32 data API, with the board-card look, dotted-handle connections, dependency waiting inside the card, hover highlighting, reviewer return line, pulses, orchestrator menu, zoom controls, keyboard, light/dark and a vertical mobile layout.

**Architecture:** Renderer only. A TanStack Query hook reads `GET /sessions/{id}/workflow-plan` (invalidated by the #32 event-transport hook already merged). A pure model (`buildWorkflowGraph`) turns the plan into map nodes and edges, a pure layout engine (`layoutWorkflow`) places them from measured card sizes, and `@xyflow/react` only renders, pans and zooms (no dragging, no connecting, no selection of its own). Cards are React components built from the board card's tokens and primitives. Pulses are WAAPI keyframe animations of `transform` (compositor only). A tab chip and pane are wired into the session's workspace tabs the way PR tabs are. Clicking a node selects it and renders `WorkflowDetailPanel`, a placeholder that #34 replaces.

**Tech Stack:** React 19, TypeScript, `@xyflow/react` 13.0.3 (MIT), TanStack Query, i18next (10 locales), Tailwind v4 + tokens, Radix tooltip/dropdown primitives of the repo, Vitest + Testing Library.

**Spec:** GitHub issue #33 (child of #19, section «Vista "Flujo de trabajo"» -> «El mapa»), approved mockup `workflow-maqueta.html` (map part only), `DESIGN.md`. Data contract: `docs/superpowers/plans/2026-12-09-32-workflow-plan-data.md` «Public contract for #33 / #34» and the generated `frontend/src/api/schema.ts` (`WorkflowPlan`, `WorkflowNodeResponse`, ...). #34 (detail panels) is out of scope except the selection hook described in Task 14.

## Global Constraints

- Code, comments, branch name and commit messages in English. Branch `feat/33-workflow-map` created from `origin/feat/19-orchestrator-workflow` (NOT main). Work in an isolated worktree (AGENTS.md desktop lab rules), never the invoking tree.
- Conventional commits (`feat:`, `test:`, `chore:`, `docs:`). NEVER add AI attribution anywhere: commits, PR body, comments, code, issues. This overrides any default trailer.
- PR targets `feat/19-orchestrator-workflow`; the body carries `Refs #33` and `Part of #19`; follow `.agents/skills/pr-description/SKILL.md` (category counts, before/after screenshots from the checkpoints).
- **Do not touch backend code** (`backend/`, `openapi.yaml`, `frontend/src/api/schema.ts`). Data is #32's. If the map needs something the API lacks, record it in the PR body as a follow-up for #32/#34, do not add it here. The client works around the gaps listed in «API gaps» below.
- All user-facing text through i18n (`t("workflow.*")`), Spanish (`es.json`) and English (`en.json`) written by hand; the other eight locales get real translations too because `i18n/instance.test.ts` requires every English key in every locale with a non-empty value. `renderer-coverage.test.ts` bans English literals in JSX attributes: use `t()` for `aria-label`, `title`, `alt`, `placeholder`.
- `DESIGN.md` is the standard: tokens only (no new hex), sentence case, no ALL CAPS, Lucide icons through the shared icon/button primitives, icon-only controls have tooltips (shared `Tooltip`) AND accessible names, keyboard focus is the single inset 2px `--ring` outline (do not remove), no scrollbars (the map pans with wheel/trackpad/drag), looping animation only on `transform`/`opacity`, `prefers-reduced-motion` removes pulses and transitions.
- Issue-specific: no hover color effects on nodes (hover only dims unrelated nodes through `opacity`), no summary strip, **no entrance animations** (cards, lines and the panel appear in their final state), dotted handle connections with no arrowheads, no chat in the map.
- Product-ui boundary: `packages/product-ui` must not import `@xyflow/react`, hooks, i18n or the API schema (`import-boundary.test.ts`). All new code lives in `frontend/src/renderer`.
- State is derived on the daemon; the UI never stores or invents a status. Running clocks are drawn from `serverNow` and `stateSince`.
- No fake data in the product: the demo fixture is DEV-only (compile-time gate `IS_DEV`), dead-code-eliminated from production builds, and checked in Task 21.
- Verification before every PR handover: run the CI commands locally (frontend typecheck, full `vitest`, `npm run build`, `npx @redwoodjs/agent-ci run --all` if Docker is available; otherwise state the exact gap and verify the remote checks).

## Decisions made in this plan

| Decision | Choice | Why |
|---|---|---|
| `@xyflow/react` version | **13.0.3** (published 2026-11-23, MIT), range `^13.0.3`. Decided by the person on 2026-12-09. Use the v13 API: set `colorMode` explicitly from the app theme (do not rely on the system default), `fitView` padding is in pixels, use the v13 store hooks. Verify each API against the installed package types, not v12 docs. |
| Layout engine | Own pure function `layoutWorkflow`, no dagre/elk | The graph is a fixed 6-column pipeline; the mockup layout is deterministic. React Flow draws, it does not place. |
| Node sizes | Measured by React Flow (`node.measured`), layout runs after `useNodesInitialized`, hidden (`visibility`) until the first layout so nothing jumps | Card heights depend on text and dependency blocks. |
| Interaction model | `nodesDraggable=false`, `nodesConnectable=false`, `elementsSelectable=false`, `nodesFocusable=false`; own selection and focus (overlay button like the board card) | Cards hold nested controls (menu, chips): nested buttons are invalid, so the card is a `div` with a stretched invisible `button`, exactly as `SessionCardView` does. |
| Pan / zoom | `panOnDrag`, `panOnScroll`, `zoomOnPinch`, Ctrl/Cmd+wheel zoom, `zoomOnScroll=false`, `zoomOnDoubleClick=false`, `minZoom 0.4`, `maxZoom 1.5` | DESIGN: no scrollbars, wheel/trackpad scroll. |
| Readable minimum | `fitView` never goes below `FIT_MIN_ZOOM` (0.8 horizontal, 0.6 vertical); if it does not fit, the map pans | Issue: «no se encoge por debajo de un tamaño legible». |
| Orientation | Container width (ResizeObserver on the map pane) `< 700px` => vertical | The pane is narrower than the window (inspector, sidebar). |
| Pulses | WAAPI `Element.animate` over ~32 translate keyframes sampled along the path with `getPointAtLength`, `linear`, infinite, negative `delay` to stagger | Runs on the compositor: zero JS and no Recalculate Style per frame, which is the DESIGN check. GSAP is not used in this feature (no entrance animations). |
| Sync node | Always drawn: a ghost card when the daemon has no `sync` node, the real node when it has one | #33's open question «siempre o solo cuando haga falta»: ship «always» (as the approved mockup) behind one constant `ALWAYS_SHOW_SYNC_NODE` so flipping it is a one-line change. |
| Card outline | Same as the board card (`rounded-lg border border-border bg-surface`) | Issue says «diseño de las cards del tablero»; DESIGN's shared-list rule allows outlined cards for objects with a distinct operational payload. See open question 1. |
| Demo data | DEV-only fixture module + a documented `curl PUT` for the real path (see «Demo data») | Real states (working, fixing, integrated) need real sessions and PRs; the fixture gives every state in seconds. |

## API gaps found in #32 (client workarounds, no backend change)

1. **Reviewer lane for `e2e` nodes.** `reader.go` builds `reviewer` only for `kind == worker`; `e2e` nodes get `reviewer: null`, but the mockup (#44) shows a reviewer for the end-to-end worker. Workaround: an `e2e` node is drawn as a worker with a synthesized `waiting_pr` reviewer card. Ask #32 to build the lane for `e2e` too (the daemon already has `review` rows per worker session).
2. **Reviewer agent before the first review.** `reviewer.agent` is `""` until a `review` row exists, so the card cannot say «Revisor · Codex» before the PR opens. Workaround: footer shows just «Reviewer». Ask #32 for the planned reviewer harness.
3. **Sync node explanation.** No `lastSyncedAt` / `mainAdvanced` fact, so the ghost card cannot say «main has not changed since 12:02». #34's sync panel needs it. Workaround: the ghost card shows only «Not needed now» (plan status not `syncing`) or «Syncing» (`status === "syncing"`).
4. **«Ver lo que le pediste».** The plan has no original user request text. #33 only wires the menu item to the selection hook (`{ nodeId: "issue", section: "request" }`); #34 needs a data source (orchestrator's first user message).
5. **`finalPr` is `null` until the PR exists.** The final-PR card must render a «Not opened yet» state (handled).
6. **`verdict` enum has no `comment`** in the generated schema (contract text lists `comment`); the client treats any verdict other than `approved` / `changes_requested` as «no verdict».

## Review Focus

1. Live update while the map is open: the viewport (pan/zoom) and the selection must survive a plan refetch; nodes must not jump, flicker or re-run layout unless measured sizes or the node set changed (guarded by a size/structure signature, no layout loop).
2. Layout purity and determinism: same plan + sizes => same positions in both orientations; removing/adding a worker only moves what must move.
3. Interaction correctness: no nested interactive elements; the menu button, dependency chips and the card's overlay button all work by keyboard and pointer; `Escape` closes the detail panel and restores focus to the selected card.
4. Motion: pulses are compositor-only, absent under reduced motion, absent for non-working nodes, and cleaned up (`animation.cancel()`) on unmount/path change; nothing animates on entry.
5. Production purity: the demo fixture and `@xyflow/react` test mocks never reach the production bundle; `product-ui` boundary test still passes.
6. i18n: every string through `t()`, every key in all 10 locales, plural-safe wording.

## File Structure

Create (all under `frontend/src/renderer/`):
- `lib/workflow-graph.ts` (+ `.test.ts`): types, `buildWorkflowGraph`, `relatedNodeIds`.
- `lib/workflow-layout.ts` (+ `.test.ts`): `layoutWorkflow`, constants.
- `lib/workflow-edge-paths.ts` (+ `.test.ts`): `curvePath`, `spinePath`, `railPath`, `returnPath`, `pulseKeyframes`.
- `lib/workflow-presentation.ts` (+ `.test.ts`): state -> tone/label key/spinner.
- `lib/workflow-keynav.ts` (+ `.test.ts`): `nextNodeInDirection`.
- `hooks/useWorkflowPlanQuery.ts` (+ `.test.tsx`): `useSessionWorkflowPlanQuery`.
- `dev/workflow-demo-fixture.ts` (+ `.test.ts`): DEV-only scenarios typed against the generated schema.
- `components/workflow/WorkflowTab.tsx` (+ test): tab body (query states, map, selection, panel slot).
- `components/workflow/WorkflowTabChip.tsx` (+ test): the tab in the strip.
- `components/workflow/WorkflowMap.tsx` (+ test): `ReactFlowProvider`, orientation, layout application, fit, hover context.
- `components/workflow/WorkflowNodeShell.tsx`: shared card frame (overlay button, handles, dimming, status label, footer).
- `components/workflow/IssueNode.tsx`, `WorkerNode.tsx`, `ReviewerNode.tsx`, `FinalPrNode.tsx`, `SyncNode.tsx`, `EndNode.tsx` (+ `WorkflowNodes.test.tsx`).
- `components/workflow/WorkflowDependencyWait.tsx` (+ test).
- `components/workflow/WorkflowEdge.tsx` (+ test), `WorkflowPulses.tsx` (+ test).
- `components/workflow/WorkflowIssueMenu.tsx` (+ test).
- `components/workflow/WorkflowControls.tsx` (+ test).
- `components/workflow/WorkflowDetailPanel.tsx` (+ test): #34's hook.
- `components/workflow/workflow-map.css`.
- `test/react-flow-test-utils.ts`.

Modify:
- `frontend/package.json`, `frontend/package-lock.json`: add `@xyflow/react`.
- `lib/workflow-plan.ts`: no change (keys exist); only imported.
- `components/SessionView.tsx`: workflow tab entry, pane, order, selection (Task 6).
- `components/CenterPane.tsx` and `components/chat/ChatWorkspace.tsx`: only if the tab chip cannot ride the existing `workspaceTabs` (verify in Task 6).
- `i18n/{en,es,de,fr,ja,ko,pt-BR,ru,tr,zh-CN}.json`: `workflow.*` keys, added per task.
- `DESIGN.md`: reference-map row + decisions-log entry (Task 21).
- `docs/STATUS.md`: one line (Task 21).

## Demo data for the checkpoints (no fake data shipped)

**A. DEV fixture (all states, instant).** `dev/workflow-demo-fixture.ts` exports `workflowDemoPlan(scenario: WorkflowDemoScenario, sessionId: string): WorkflowPlan` typed against `components["schemas"]["WorkflowPlan"]`, so schema drift from #32 fails `npm run frontend:typecheck`. Scenarios: `created` (acceptance 1: every worker `waiting_deps`/`queued`, reviewers `waiting_pr`, final PR draft, end pending), `midflight` (the mockup: #41 integrated, #42 working, #43 fixing with reviewer `changes_requested`, #44 `waiting_deps` on 41/42/43), `done` (all integrated, final PR merged, plan `integrated`), `long` (12 workers, long titles, for scroll/fit). `useSessionWorkflowPlanQuery` returns the fixture only when `IS_DEV && localStorage["delegient.dev.workflowDemo"]` holds a scenario name, via a dynamic `import("../dev/workflow-demo-fixture")` inside the `IS_DEV` branch (so Vite removes it from production). Switch scenario from the renderer DevTools console: `localStorage.setItem("delegient.dev.workflowDemo","midflight"); location.reload()`. The flag also makes the tab appear on any orchestrator session without a real plan.

**B. Real path (acceptance 1 against the daemon).** Start the lab (`npm run dev:warm`, then `DELEGIENT_DATA_DIR=/tmp/delegient-lab-data ./node_modules/.bin/electron-forge start`), open an orchestrator session, copy its session id and the project id, then (port from `$DELEGIENT_DATA_DIR/running.json`, check the key name):
```bash
curl -sS -X PUT "http://127.0.0.1:$PORT/api/v1/workflow-plans" -H 'content-type: application/json' -d '{
  "projectId":"<project id>","orchestratorSessionId":"<orchestrator session id>",
  "issue":{"number":40,"url":"https://github.com/o/r/issues/40","title":"Social login","branch":"feat/40-login-social"},
  "defaultBranch":"main","status":"planning",
  "nodes":[
   {"kind":"worker","subIssue":{"number":41,"title":"OAuth endpoints"}},
   {"kind":"worker","subIssue":{"number":42,"title":"Login buttons"}},
   {"kind":"worker","subIssue":{"number":43,"title":"Session and token refresh"},"dependsOn":[41]},
   {"kind":"e2e","subIssue":{"number":44,"title":"End to end tests"},"dependsOn":[41,42,43]}]}'
```
The tab must appear with every card before any worker exists (this is #33's first acceptance criterion). Re-run with a changed title to see a live update with no reload. Nothing here is committed to the repo.

## i18n keys (milestone column says when each is added)

`en` / `es` below; the eight other locales are translated by the implementer in the same task as the key. Interpolation names are fixed.

| Key | en | es | M |
|---|---|---|---|
| `workflow.tab` | Workflow | Flujo de trabajo | 1 |
| `workflow.tab.aria` | Workflow of issue #{{number}} | Flujo de trabajo del issue #{{number}} | 1 |
| `workflow.map.aria` | Workflow map | Mapa del flujo de trabajo | 1 |
| `workflow.loading` | Loading the workflow… | Cargando el flujo de trabajo… | 1 |
| `workflow.error` | Could not load the workflow. | No se pudo cargar el flujo de trabajo. | 1 |
| `workflow.retry` | Try again | Reintentar | 1 |
| `workflow.empty` | The orchestrator has not planned any sub-issues yet. | El orquestador todavía no ha planificado sub-issues. | 1 |
| `workflow.detail.title` | Details | Detalles | 1 |
| `workflow.detail.close` | Close details | Cerrar detalles | 1 |
| `workflow.detail.pending` | The detail of this step is coming soon. | El detalle de este paso llega pronto. | 1 |
| `workflow.role.orchestrator` | Orchestrator | Orquestador | 2 |
| `workflow.role.worker` | Worker | Worker | 2 |
| `workflow.role.reviewer` | Reviewer | Revisor | 2 |
| `workflow.role.you` | You | Tú | 2 |
| `workflow.footer.worker` | Worker · {{agent}} | Worker · {{agent}} | 2 |
| `workflow.footer.reviewer` | Reviewer · {{agent}} | Revisor · {{agent}} | 2 |
| `workflow.state.waitingDeps` | Waiting | En espera | 2 |
| `workflow.state.queued` | Queued | En cola | 2 |
| `workflow.state.working` | Working | Trabajando | 2 |
| `workflow.state.waitingCi` | Checking | Comprobando | 2 |
| `workflow.state.inReview` | In review | En revisión | 2 |
| `workflow.state.fixing` | Fixing | Corrigiendo | 2 |
| `workflow.state.waitingHuman` | Needs you | Te necesita | 2 |
| `workflow.state.readyToIntegrate` | Ready to integrate | Listo para integrar | 2 |
| `workflow.state.integrated` | Integrated | Integrado | 2 |
| `workflow.state.failed` | Failed | Falló | 2 |
| `workflow.state.terminated` | Stopped | Detenido | 2 |
| `workflow.plan.planning` | Planning | Planificando | 2 |
| `workflow.plan.running` | Running | En marcha | 2 |
| `workflow.plan.syncing` | Syncing with main | Sincronizando con main | 2 |
| `workflow.plan.ready` | Ready for you | Listo para ti | 2 |
| `workflow.plan.integrated` | Merged into main | Integrado en main | 2 |
| `workflow.plan.abandoned` | Abandoned | Abandonado | 2 |
| `workflow.reviewer.waitingPr` | Waits for the PR | Espera el PR | 2 |
| `workflow.reviewer.reviewing` | Reviewing | Revisando | 2 |
| `workflow.reviewer.approved` | Approved | Aprobado | 2 |
| `workflow.reviewer.changesRequested` | Asked for changes | Pidió cambios | 2 |
| `workflow.reviewer.startsOnPr` | Starts when the PR opens | Empieza al abrir el PR | 2 |
| `workflow.reviewer.roundCommit` | Round {{round}} · {{commit}} | Ronda {{round}} · {{commit}} | 2 |
| `workflow.reviewer.rounds` | Rounds | Rondas | 2 |
| `workflow.reviewer.pip.approved` | Round {{round}}: approved | Ronda {{round}}: aprobado | 2 |
| `workflow.reviewer.pip.changes` | Round {{round}}: asked for changes | Ronda {{round}}: pidió cambios | 2 |
| `workflow.reviewer.pip.pending` | Round {{round}}: pending | Ronda {{round}}: pendiente | 2 |
| `workflow.reviewer.title` | Review of #{{number}} | Revisión de #{{number}} | 2 |
| `workflow.worker.noPr` | No PR yet | Sin PR todavía | 2 |
| `workflow.worker.pr` | PR #{{number}} | PR #{{number}} | 2 |
| `workflow.worker.onlyTests` | Only tests | Solo tests | 2 |
| `workflow.final.title` | Final PR to {{branch}} | PR final hacia {{branch}} | 2 |
| `workflow.final.notOpened` | Not opened yet | Sin abrir todavía | 2 |
| `workflow.final.draft` | Draft | Borrador | 2 |
| `workflow.final.open` | Open | Abierto | 2 |
| `workflow.final.merged` | Merged | Integrado | 2 |
| `workflow.final.closed` | Closed | Cerrado | 2 |
| `workflow.final.closes` | Closes {{count}} | Cierra {{count}} | 2 |
| `workflow.final.youIntegrate` | You integrate it | Lo integras tú | 2 |
| `workflow.sync.title` | Sync with main | Sincronización con main | 2 |
| `workflow.sync.idle` | Not needed now | Ahora no hace falta | 2 |
| `workflow.sync.syncing` | Syncing | Sincronizando | 2 |
| `workflow.sync.note` | merge, never rebase | merge, nunca rebase | 2 |
| `workflow.end.pending` | Merged into main · pending | Integrado en main · pendiente | 2 |
| `workflow.end.done` | Merged into main | Integrado en main | 2 |
| `workflow.wait.heading` | Waits for | Espera a | 3 |
| `workflow.wait.count` | {{done}} of {{total}} ready | {{done}} de {{total}} listos | 3 |
| `workflow.wait.startedAfter` | Started after | Empezó tras | 3 |
| `workflow.wait.chipIntegrated` | integrated | integrado | 3 |
| `workflow.wait.chipTipDone` | Open #{{number}} · already integrated into the issue branch | Abrir #{{number}} · ya está integrado en la rama del issue | 3 |
| `workflow.wait.chipTipPending` | Open #{{number}} · not integrated yet | Abrir #{{number}} · todavía no está integrado | 3 |
| `workflow.worker.changesRequested` | Its reviewer asked for changes | Su revisor pidió cambios | 4 |
| `workflow.return.label` | Asked for changes · back to #{{number}} | Pidió cambios · vuelve a #{{number}} | 4 |
| `workflow.issue.more` | More actions | Más acciones | 5 |
| `workflow.issue.goToChat` | Go to the orchestrator chat | Ir al chat del orquestador | 5 |
| `workflow.issue.viewRequest` | View what you asked | Ver lo que le pediste | 5 |
| `workflow.issue.openGithub` | Open the issue on GitHub | Abrir el issue en GitHub | 5 |
| `workflow.controls.aria` | Map controls | Controles del mapa | 5 |
| `workflow.controls.zoomIn` | Zoom in | Acercar | 5 |
| `workflow.controls.zoomOut` | Zoom out | Alejar | 5 |
| `workflow.controls.fit` | Fit to view | Ajustar a la vista | 5 |

---

# Milestone 0 - Setup (nothing visible)

### Task 0: Branch, dependency, React Flow test helpers

**Files:**
- Modify: `frontend/package.json`, `frontend/package-lock.json`
- Create: `frontend/src/renderer/test/react-flow-test-utils.ts`, `frontend/src/renderer/test/react-flow-test-utils.test.tsx`

**Interfaces:**
- Produces: `installReactFlowDomMocks(): void` (idempotent; stubs `DOMMatrixReadOnly`, `HTMLElement.prototype.offsetWidth/offsetHeight` (returns 226/120), `SVGElement.prototype.getBBox`, `Element.prototype.animate` (returns `{ cancel(){}, pause(){} }`), `SVGPathElement.prototype.getTotalLength` (100) and `getPointAtLength` (`{x:t,y:0}`); `setup.ts` already stubs `ResizeObserver`, check and reuse).

- [ ] **Step 1: Worktree and branch.** `git fetch origin && git worktree add /tmp/delegient-33 -b feat/33-workflow-map origin/feat/19-orchestrator-workflow`. Work only in `/tmp/delegient-33`.
- [ ] **Step 2: Write failing test** `react-flow-test-utils.test.tsx`: `renders two React Flow nodes in jsdom` (mount `<ReactFlowProvider><ReactFlow nodes={[a,b]} edges={[]} /></ReactFlowProvider>` after `installReactFlowDomMocks()`, expect both node labels in the document).
- [ ] **Step 3: Run** `cd frontend && npx vitest run --config vite.renderer.config.ts src/renderer/test/react-flow-test-utils.test.tsx` -> FAIL (module not found).
- [ ] **Step 4: Implement.** `cd frontend && npm install @xyflow/react@13.0.3` (confirm package.json shows `^13.0.3`, lockfile updated, `npm ls @xyflow/react` single version, license MIT in `node_modules/@xyflow/react/package.json`). Write the helper.
- [ ] **Step 5: Run** the same command -> PASS, then `npm run typecheck`.
- [ ] **Step 6: Commit**
```bash
git add frontend/package.json frontend/package-lock.json frontend/src/renderer/test
git commit -m "chore: add @xyflow/react for the workflow map"
```

---

# Milestone 1 - Tab appears, empty canvas, layout engine with plain nodes

### Task 1: i18n keys of milestone 1

**Files:** Modify `frontend/src/renderer/i18n/*.json` (10 files). Test: existing `i18n/instance.test.ts`, `renderer-coverage.test.ts`.

- [ ] **Step 1:** Add the 10 `M=1` keys of the table to all 10 locale files in the neighbourhood the file uses (alphabetical by key prefix; inspect neighbours of `shell.orchestrator`), real translations for the eight other locales.
- [ ] **Step 2: Run** `cd frontend && npx vitest run --config vite.renderer.config.ts src/renderer/i18n` -> PASS (parity test fails first if a locale was missed; run once before adding the last file to see it fail).
- [ ] **Step 3: Commit** `git commit -am "feat(i18n): add workflow tab texts"`.

### Task 2: Plan query hook and DEV fixture

**Files:**
- Create: `hooks/useWorkflowPlanQuery.ts`, `hooks/useWorkflowPlanQuery.test.tsx`, `dev/workflow-demo-fixture.ts`, `dev/workflow-demo-fixture.test.ts`

**Interfaces:**
- Produces:
```ts
export type WorkflowPlan = components["schemas"]["WorkflowPlan"];
export type WorkflowPlanQuery = { plan: WorkflowPlan | null; isLoading: boolean; isError: boolean; refetch: () => void };
/** `plan: null` and no error when the daemon answers 404 WORKFLOW_PLAN_NOT_FOUND (no tab yet). */
export function useSessionWorkflowPlanQuery(sessionId: string | undefined, enabled?: boolean): WorkflowPlanQuery;
export type WorkflowDemoScenario = "created" | "midflight" | "done" | "long";
export function workflowDemoPlan(scenario: WorkflowDemoScenario, sessionId: string): WorkflowPlan;
export function workflowDemoScenarioFromStorage(): WorkflowDemoScenario | null;
```
- Consumes: `workflowSessionPlanQueryKey(sessionId)` from `lib/workflow-plan.ts`, `apiClient.GET("/api/v1/sessions/{sessionId}/workflow-plan")`, `IS_DEV`.

- [ ] **Step 1: Write failing tests.** `useWorkflowPlanQuery.test.tsx`: `returns the plan from the session route`, `treats 404 WORKFLOW_PLAN_NOT_FOUND as no plan without an error`, `does not fetch when disabled`, `reports an error for a 500`, `refetches when the workflow-plan query root is invalidated` (invalidate `workflowPlanQueryRoot`, expect a second request), `serves the demo scenario only in dev with the storage flag` (mock `IS_DEV`). `workflow-demo-fixture.test.ts`: `created has every worker waiting and every reviewer waiting_pr`, `midflight has #43 fixing with a changes_requested reviewer`, `done has finalPr merged and status integrated`, `every dependency id exists in the node list`.
- [ ] **Step 2: Run** `npx vitest run --config vite.renderer.config.ts src/renderer/hooks/useWorkflowPlanQuery.test.tsx src/renderer/dev` -> FAIL.
- [ ] **Step 3: Implement.** Query key `workflowSessionPlanQueryKey(id)`, `retry: false` for 404, `staleTime` default (events invalidate), `refetchOnWindowFocus: false`. Read the error code the way sibling hooks do (`apiErrorCode`). Before relying on 404, check `lib/api-client.ts` `reportingFetch`/`captureApiErrorToSentry`: an expected 404 must not be reported to Sentry; if it is, add the route to the existing expected-status allowlist in the same file (smallest change) and cover it with a test next to `api-client.test.ts`. The fixture builds the mockup data (ids `node-41`..`node-44`, reviewer rounds, `serverNow = new Date().toISOString()`).
- [ ] **Step 4: Run** the same command -> PASS; `npm run typecheck`.
- [ ] **Step 5: Commit** `git commit -m "feat: query the workflow plan of an orchestrator session"`.

### Task 3: Graph model (plan -> map nodes and edges)

**Files:** Create `lib/workflow-graph.ts`, `lib/workflow-graph.test.ts`.

**Interfaces:**
```ts
export type MapOrientation = "horizontal" | "vertical";
export type WorkflowNode = components["schemas"]["WorkflowNodeResponse"];
export type WorkflowReviewer = components["schemas"]["WorkflowReviewerResponse"];
export type MapNodeKind = "issue" | "worker" | "reviewer" | "final" | "sync" | "end";
export type MapNodeData =
  | { kind: "issue"; plan: WorkflowPlan }
  | { kind: "worker"; plan: WorkflowPlan; node: WorkflowNode; waitingOn: WaitingChip[]; returned: boolean }
  | { kind: "reviewer"; plan: WorkflowPlan; node: WorkflowNode; reviewer: WorkflowReviewer; synthesized: boolean }
  | { kind: "final"; plan: WorkflowPlan }
  | { kind: "sync"; plan: WorkflowPlan; node: WorkflowNode | null }
  | { kind: "end"; plan: WorkflowPlan };
export type WaitingChip = { nodeId: string; mapId: string; number: number; state: WorkflowNode["state"]; integrated: boolean };
export type MapEdgeKind = "plan" | "review" | "merge" | "tail" | "return";
export type MapEdgeData = { kind: MapEdgeKind; integrated: boolean; pulse: "none" | "working" | "return" };
export type MapNode = { id: string; type: MapNodeKind; data: MapNodeData; position: { x: number; y: number } };
export type MapEdge = { id: string; source: string; target: string; sourceHandle: string; targetHandle: string; type: "workflow"; data: MapEdgeData };
export type WorkflowGraph = { nodes: MapNode[]; edges: MapEdge[] };
export const ALWAYS_SHOW_SYNC_NODE = true;
export const mapId: { issue: "issue"; worker(id: string): string; reviewer(id: string): string; final: "final"; sync: "sync"; end: "end" };
export function buildWorkflowGraph(plan: WorkflowPlan, orientation: MapOrientation): WorkflowGraph;
/** The node, its neighbours through edges (return edge included), what it waits on and what waits on it. */
export function relatedNodeIds(graph: WorkflowGraph, id: string): Set<string>;
```
Handle ids: horizontal `in` (left middle) / `out` (right middle) / `ret-out` (reviewer bottom centre) / `ret-in` (worker bottom centre); vertical `in` (left middle), `out-spine` (bottom, 14px from the left), `out-rail` / `in-rail` (right middle). Edge rules: `plan` issue -> every non-sync node; `review` worker -> its reviewer; `merge` reviewer -> final (worker -> final when there is no reviewer lane), `integrated` when the worker node state is `integrated`; `tail` final -> sync -> end, `integrated` when `plan.status === "integrated"`; `return` reviewer -> worker only when `reviewer.state === "changes_requested"` and `node.state` is `fixing` or `working` (horizontal only; omitted vertical). `pulse`: `plan` edge into a node `working`/`fixing` => `working`; `review` edge when `reviewer.state === "reviewing"` => `working`; `return` => `return`. A synthesized reviewer (`kind: "e2e"` or `reviewer === null`) is `{ reviewId: "", agent: "", rounds: [], ruleChecksAvailable: false, state: "waiting_pr" }`. `waitingOn` comes from `node.dependencies` + `plan.nodes` (number from `subIssue.number`). `sync` kind nodes of the plan are not workers: they become the sync map node. Nodes sorted by `position` then id.

- [ ] **Step 1: Write failing tests** (`workflow-graph.test.ts`): `created plan has issue, one worker and one reviewer per sub-issue, final, sync ghost and end`, `every sub-issue hangs from the issue, none from another worker`, `e2e node gets a synthesized waiting_pr reviewer`, `reviewer approved + worker integrated makes the merge edge integrated`, `changes_requested with a fixing worker adds a return edge only in horizontal`, `working worker pulses on its plan edge`, `fixing worker pulses the return edge`, `waitingOn lists dependencies with integrated flags`, `relatedNodeIds includes neighbours, waited-on and dependents`, `finalPr null still yields a final node`, `sync node of the plan replaces the ghost`, `vertical orientation uses spine and rail handles`, `buildWorkflowGraph is stable: same input, deep-equal output`.
- [ ] **Step 2: Run** `npx vitest run --config vite.renderer.config.ts src/renderer/lib/workflow-graph.test.ts` -> FAIL.
- [ ] **Step 3: Implement** exactly as specified. No React imports.
- [ ] **Step 4: Run** -> PASS; typecheck.
- [ ] **Step 5: Commit** `git commit -m "feat: model the workflow plan as map nodes and edges"`.

### Task 4: Layout engine

**Files:** Create `lib/workflow-layout.ts`, `lib/workflow-layout.test.ts`.

**Interfaces:**
```ts
export type Size = { width: number; height: number };
export type Point = { x: number; y: number };
export const NODE_WIDTH: Record<MapNodeKind, number>; // issue 226, worker 226, reviewer 176, final 226, sync 226, end 56
export const COLUMN_GAP = 34, ROW_GAP = 16, RETURN_ROW_GAP = 62, VERTICAL_GAP = 18, PAD = 20;
export const FIT_MIN_ZOOM: Record<MapOrientation, number>; // horizontal 0.8, vertical 0.6
export type LayoutResult = { positions: Record<string, Point>; bounds: Size; railX: number };
export function layoutWorkflow(graph: WorkflowGraph, sizes: Record<string, Size>, orientation: MapOrientation): LayoutResult;
export function sizeSignature(graph: WorkflowGraph, sizes: Record<string, Size>): string; // changes only when node ids or measured sizes change
```
Horizontal: columns `[issue] [workers by position] [reviewers] [final] [sync] [end]`, column x = previous column right edge + `COLUMN_GAP`, the workers column is as tall as the stack of workers (`ROW_GAP`, or `RETURN_ROW_GAP` under a worker that has a return edge), single-node columns are vertically centred on it, each reviewer is vertically centred on its worker. Vertical: stack in order issue, (worker, reviewer)*, final, sync, end with `VERTICAL_GAP`; x = 8 issue, 36 worker/final/sync/end, 64 reviewer; `railX` = max right edge + 8 (rail edges run there).

- [ ] **Step 1: Write failing tests:** `places the six columns left to right`, `centres the reviewer on its worker`, `leaves room under a worker with a return edge`, `centres single-node columns on the worker stack`, `same input gives the same positions`, `adding a worker only moves the nodes below it and re-centres the single columns`, `vertical stacks nodes top to bottom with spine offsets`, `bounds include padding and the rail`, `sizeSignature ignores node data but changes with a measured height`.
- [ ] **Step 2: Run** `npx vitest run ... workflow-layout.test.ts` -> FAIL.
- [ ] **Step 3: Implement** (pure, no DOM).
- [ ] **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit** `git commit -m "feat: add the workflow map layout engine"`.

### Task 5: Map shell with plain nodes

**Files:** Create `components/workflow/WorkflowMap.tsx`, `components/workflow/WorkflowMap.test.tsx`, `components/workflow/workflow-map.css`; import the CSS from `WorkflowMap.tsx`.

**Interfaces:**
```ts
export type WorkflowSelection = { nodeId: string; section?: "request" } | null;
export type WorkflowMapProps = {
  plan: WorkflowPlan;
  selection: WorkflowSelection;
  onSelect: (selection: WorkflowSelection) => void;
  onGoToChat: () => void;
};
export function WorkflowMap(props: WorkflowMapProps): JSX.Element;
```
Implementation contract: wraps `<ReactFlowProvider>`; an inner component measures its container with `ResizeObserver` (`orientation = width < 700 ? "vertical" : "horizontal"`, debounced to the frame), builds the graph, renders `<ReactFlow>` with module-level `nodeTypes`/`edgeTypes` (stable identity), the options of «Decisions» (draggable/connectable/selectable/focusable all `false`, `panOnScroll`, `minZoom 0.4`, `maxZoom 1.5`, `proOptions={{ hideAttribution: true }}`, `colorMode` not used in 12.x: theme comes from CSS tokens), and a `useLayoutEffect` that, once `useNodesInitialized()` is true, runs `layoutWorkflow` with `node.measured`, applies positions with `setNodes`, and calls `fitView({ minZoom: FIT_MIN_ZOOM[orientation], maxZoom: 1, padding: 0.05 })` on the FIRST layout and when orientation changes only. Later plan refetches keep the viewport. Until the first layout the flow container has `visibility: hidden` (no fade). `workflow-map.css` imports `@xyflow/react/dist/base.css`, sets the canvas to the panel surface token, and (per open question 2) the subtle dot grid via `<Background variant={BackgroundVariant.Dots} gap={20} size={1.2} />` using `--color-border` at low alpha. In this task the node components are placeholders (`type: "plain"` => `<div data-workflow-node>{title}</div>`); real cards arrive in M2.

- [ ] **Step 1: Write failing tests** (with `installReactFlowDomMocks`): `renders one plain node per map node from a plan`, `lays out columns left to right in a wide container and top to bottom in a narrow one` (mock container width via `ResizeObserver` stub that reports 1000 then 400), `does not refit when the plan refetches with the same structure` (spy on `fitView`), `refits when the orientation changes`, `does not run layout again when only node data changes`, `hides the canvas until the first layout`.
- [ ] **Step 2: Run** `npx vitest run ... WorkflowMap.test.tsx` -> FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit** `git commit -m "feat: draw the workflow plan on a pannable map"`.

### Task 6: The tab in the orchestrator session

**Files:**
- Create: `components/workflow/WorkflowTab.tsx`, `WorkflowTab.test.tsx`, `WorkflowTabChip.tsx`, `WorkflowTabChip.test.tsx`
- Modify: `components/SessionView.tsx` (and `CenterPane.tsx` / `ChatWorkspace.tsx` only if required)

**Interfaces:**
```ts
export const WORKFLOW_TAB_KEY = "workflow";
export function WorkflowTabChip(props: { active: boolean; issueNumber: number; onActivate: () => void }): JSX.Element;
export function WorkflowTab(props: { session: WorkspaceSession; active: boolean; onGoToChat: () => void }): JSX.Element;
```
Wiring contract (mirrors PR tabs, see `SessionView.tsx` `workspaceTabs`, `prTabs`, `resolvedAuxiliaryTabOrder`, `activeWorkspaceTabKey`, the `PRTabPane` block near the end of the render): the tab exists only when `isOrchestratorSession(session)` and `useSessionWorkflowPlanQuery(session.id).plan` is non-null; it is a `workspaceTabs` entry `{ key: WORKFLOW_TAB_KEY, content: <WorkflowTabChip/>, onSelect }` with NO `onClose` (not closable); it is first among workspace tabs; its pane stays mounted behind other tabs (`invisible pointer-events-none [content-visibility:hidden]` like the PR pane) so the map keeps viewport and selection; `activeWorkspaceTabKey` returns `WORKFLOW_TAB_KEY` while it is in front; selecting any other tab or the chat deactivates it. Active state lives in a small `useState` in SessionView keyed by `uiSessionId` (not a global store). `onGoToChat` selects the session's own tab (`selectSessionTerminal` / `SESSION_TAB_KEY`). Chip: `TerminalTabFrame` with a Lucide `Workflow` (or `GitFork`) icon, label `t("workflow.tab")`, `aria-label={t("workflow.tab.aria", { number })}`, `role="tab"`, no close action. `WorkflowTab` shows `t("workflow.loading")`, an error state with a `workflow.retry` button, `t("workflow.empty")` when `plan.nodes.length === 0` (canvas still draws issue/final/sync/end), else `WorkflowMap`.

- [ ] **Step 1: Investigate (no code):** confirm both views that render an orchestrator (`CenterPane` terminal mode and `ChatWorkspace` chat mode) pass `workspaceTabs` through `DraggableWorkspaceTab`; decide whether the chip may be dragged (default: let it reorder like other workspace tabs; if reorder breaks the «first» rule, wrap it so it is not draggable). Write the finding in the PR body.
- [ ] **Step 2: Write failing tests:** `WorkflowTabChip.test.tsx`: `renders the translated label and selected state`, `has no close button`, `calls onActivate`. `WorkflowTab.test.tsx`: `shows loading then the map`, `shows the empty message with zero sub-issues`, `shows an error with a retry that refetches`, `go to chat calls onGoToChat`. `SessionView.test.tsx` additions (follow existing patterns there): `orchestrator with a plan shows the Workflow tab`, `orchestrator without a plan (404) shows no tab`, `worker session never shows the tab`, `selecting the tab shows the map and hides the chat`, `selecting the chat tab returns to it and keeps the map mounted`.
- [ ] **Step 3: Run** `npx vitest run ... src/renderer/components/workflow src/renderer/components/SessionView.test.tsx` -> FAIL.
- [ ] **Step 4: Implement** the wiring and components.
- [ ] **Step 5: Run** the same -> PASS; `npm run typecheck`.
- [ ] **Step 6: Commit** `git commit -m "feat: add the Workflow tab to orchestrator sessions"`.

### CHECKPOINT 1 - tab, empty canvas, plain nodes (show the person)

- [ ] Run the desktop lab from `/tmp/delegient-33/frontend` (`npm run dev:warm`, then `DELEGIENT_DATA_DIR=/tmp/delegient-lab-data ./node_modules/.bin/electron-forge start`; see `.agents/skills/delegient-desktop-dev/SKILL.md`). Create an orchestrator session. In DevTools: `localStorage.setItem("delegient.dev.workflowDemo","midflight"); location.reload()`.
- [ ] Show: the «Flujo de trabajo» tab beside the chat; plain boxes in six columns, workers stacked, reviewers beside them, then final, sync, end; pan with the wheel, pinch/Ctrl-wheel zoom; resize the pane below 700px and watch the vertical layout; run the real `curl PUT` (Demo data B) and show the tab appearing with no workers started; switch scenario `long` and show the map pans instead of shrinking.
- [ ] Capture screenshots (light and dark) for the PR. **Wait for the person's go-ahead before Milestone 2.**

---

# Milestone 2 - Node cards with the board look

### Task 7: Presentation helpers and the card shell

**Files:** Create `lib/workflow-presentation.ts`, `lib/workflow-presentation.test.ts`, `components/workflow/WorkflowNodeShell.tsx`; add the `M=2` i18n keys to the 10 locales (Task 1 procedure).

**Interfaces:**
```ts
export type NodeTone = "working" | "needs-you" | "validating" | "in-review" | "ready" | "merged" | "failure" | "idle";
export type StateView = { tone: NodeTone; labelKey: MessageKey; spinning: boolean };
export function workerStateView(state: WorkflowNode["state"]): StateView;
export function reviewerStateView(state: WorkflowReviewer["state"]): StateView;
export function planStatusView(status: WorkflowPlan["status"]): StateView;
export function toneClass(tone: NodeTone): string; // text-status-* classes from the existing board tokens
export type NodeShellProps = {
  id: string;                    // map id, sets data-workflow-node
  label: string;                 // accessible name of the overlay button
  selected: boolean;
  dimmed: boolean;
  compact?: boolean;             // reviewer card
  ghost?: boolean;               // sync ghost
  handles: ReadonlyArray<{ id: string; type: "source" | "target"; position: Position; tone?: "default" | "return"; className?: string }>;
  onOpen: () => void;
  top: ReactNode; body: ReactNode; footer?: ReactNode;
  action?: ReactNode;            // fixed top-right slot (the issue's «⋯»)
};
export function WorkflowNodeShell(props: NodeShellProps): JSX.Element;
```
Mapping: `waiting_deps`/`queued`/`terminated` -> `idle`; `working` -> `working` + spinner; `waiting_ci`/`fixing` -> `validating` (+ spinner for `fixing`); `in_review` -> `in-review`; `waiting_human` -> `needs-you`; `ready_to_integrate` -> `ready`; `integrated` -> `merged`; `failed` -> `failure`. Reviewer: `waiting_pr` idle, `reviewing` validating + spinner, `approved` ready, `changes_requested` failure (red, as the mockup and DESIGN's sidebar rule; see open question 3). The shell renders the status label like `BoardSessionStatusLabel` (dot or spinner + `text-2xs font-medium` in the tone colour, never colour alone: the label text is always present), frame classes `rounded-lg border border-border bg-surface`, `selected` adds `border-border-strong`, `dimmed` sets `data-dimmed` (CSS: `opacity: .4`, `transition: opacity var(--duration-fast)`, nothing else), NO hover background, one invisible stretched `<button aria-label={label} aria-pressed={selected}>` for pointer/keyboard open, inner controls get `relative z-10` and stop propagation. Handles: 8px dots (`--color-border-strong` border, panel-surface fill), `isConnectable={false}`, `data-tone="return"` uses the failure colour; hidden in vertical via `data-orientation`.

- [ ] **Step 1: Write failing tests:** presentation: `maps every worker state to a tone and a label key present in en.json`, `fixing and working spin, integrated does not`, `reviewer changes_requested is failure`; shell: `renders the label and no hover class`, `overlay button opens on click and Enter`, `selected adds the strong border`, `dimmed sets data-dimmed`, `inner action does not trigger onOpen`, `renders its handles` (inside `ReactFlowProvider`).
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit** `git commit -m "feat: add the workflow node card shell and state presentation"`.

### Task 8: Worker and reviewer cards

**Files:** Create `components/workflow/WorkerNode.tsx`, `ReviewerNode.tsx`, `WorkflowNodes.test.tsx` (shared test file for all cards).

**Interfaces:** `WorkerNode: NodeProps<MapNode>` (React Flow node component, reads `data.kind === "worker"`), `ReviewerNode` likewise. Both read `selection`, `onSelect`, `hoveredId` from a `WorkflowMapContext` (`{ selection, select(id), hoveredId, related: Set<string>, orientation, goToChat }`) created in `WorkflowMap.tsx` (add `useWorkflowMap()` there; Task 5's placeholder gets replaced by the real `nodeTypes` map).

Worker card (board layout: status + time on top, title + branch in the middle, agent/refs at the bottom): top `workerStateView(node.state)` label and a tabular-nums time from `stateSince` (`formatTimeCompact`, refreshed every 30 s by one shared interval in `WorkflowMap` via context `now`); body `#{number}` (mono, muted) + title (2-line clamp, `font-medium`), branch row with `GitBranchIcon` and the mono branch (omitted when `""`), chips: PR `t("workflow.worker.pr")` when `node.pr`, else `t("workflow.worker.noPr")`; `kind === "e2e"` adds `t("workflow.worker.onlyTests")`; live progress bar (3px, `bg-muted`, inner element animated with `transform: translateX` only, none under reduced motion) when `working`/`fixing`; footer `AgentAvatar` + `t("workflow.footer.worker", { agent: agentLabel(node.agent) })`, or just the role when `agent === ""`. Reviewer card (176px, compact): status label, `t("workflow.reviewer.roundCommit")` from the last round (short 7-char commit, mono) or `t("workflow.reviewer.startsOnPr")`, «Rondas» pips (8px dots: approved green fill, changes_requested red fill, other hollow; each with `title` from `workflow.reviewer.pip.*`), footer `workflow.footer.reviewer` or the bare role when `agent === ""`. The dependency block and the «Su revisor pidió cambios» line arrive in Tasks 12 and 15; leave an empty slot component.

- [ ] **Step 1: Write failing tests:** `worker card shows state, number, title, branch and PR chip`, `worker without branch hides the branch row`, `e2e worker shows the only-tests chip`, `working worker shows the progress bar, waiting worker does not`, `reviewer card shows round and commit of the last round`, `reviewer without rounds says it starts on PR`, `reviewer pips reflect each round verdict`, `empty agent falls back to the bare role`, `card names itself for assistive tech`.
- [ ] **Step 2: Run** `... WorkflowNodes.test.tsx` -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit** `git commit -m "feat: draw worker and reviewer cards on the workflow map"`.

### Task 9: Issue, final PR, sync and end nodes

**Files:** Create `components/workflow/IssueNode.tsx`, `FinalPrNode.tsx`, `SyncNode.tsx`, `EndNode.tsx`; extend `WorkflowNodes.test.tsx`.

Specs: **Issue** card: `workflow.role.orchestrator` footer, `planStatusView`, `#{number}` + issue title, branch mono, chip `Closes N` is on the final card not here; the `⋯` slot is an empty placeholder until Task 16. **Final PR**: title `t("workflow.final.title", { branch: plan.defaultBranch })`, `#{finalPr.number}` when present else `t("workflow.final.notOpened")`, state label (`workflow.final.*`), branch row `issue.branch -> defaultBranch`, chip `t("workflow.final.closes", { count: nodes.filter(worker/e2e).length + 1 })`, footer `workflow.role.you` · `workflow.final.youIntegrate`. **Sync**: ghost styling (`ghost` prop: 55% surface via `color-mix`), title `workflow.sync.title`, state `workflow.sync.idle` or `workflow.sync.syncing` (`plan.status === "syncing"` or the real node `working`), mono note `workflow.sync.note`; real `sync` node shows its worker state. **End**: a 40px circle (Lucide `GitMerge`) with mono `main` under it, wrapped in the shared `Tooltip` (`workflow.end.pending` / `workflow.end.done` when `plan.status === "integrated"`), overlay button named by the same text; circle uses the merged tone when done.

- [ ] **Step 1: Write failing tests:** `issue card shows issue number, title and plan status`, `final card without a PR says not opened yet`, `final card shows draft state and closes count`, `sync ghost is marked ghost and idle`, `sync card says syncing while plan is syncing`, `real sync node replaces the ghost text with its state`, `end node is a circle labelled main with a tooltip`, `end node text changes when the plan is integrated`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS.
- [ ] **Step 5: Commit** `git commit -m "feat: draw issue, final PR, sync and end nodes"`.

### CHECKPOINT 2 - cards (show the person)

- [ ] In the lab with `midflight`: compare each card with the mockup side by side (screenshot the mockup HTML in a browser and the real app, light and dark). Show every state by switching `created`, `midflight`, `done`. Show no hover colour change, no entrance animation (reload and watch), long titles clamp.
- [ ] Capture PR screenshots. **Wait for go-ahead.**

---

# Milestone 3 - Connections, dependency waiting inside cards, hover highlighting

### Task 10: Edge path functions

**Files:** Create `lib/workflow-edge-paths.ts`, `lib/workflow-edge-paths.test.ts`.

**Interfaces:**
```ts
export function curvePath(a: Point, b: Point): string;                    // M a C mid a.y, mid b.y b (horizontal edges)
export function spinePath(a: Point, b: Point): string;                    // M a V b.y-8 Q ... H b.x (vertical plan/review edges); falls back to a rail when b.x < a.x + 8
export function railPath(a: Point, b: Point, railX: number): string;      // right-hand rail with 8px rounded corners (vertical merge edges)
export function returnPath(a: Point, b: Point): { d: string; label: Point }; // bottom loop 34px below the lower endpoint; label at the curve midpoint
export function pulseKeyframes(path: SVGPathElement, samples?: number): Keyframe[]; // translate3d keyframes, samples default 32
export function pulseOffsets(count: number, durationMs: number): number[];       // negative delays, evenly staggered
```
- [ ] **Step 1: Write failing tests:** `curvePath starts at a and ends at b with a horizontal midpoint`, `spinePath goes down the left spine then right into the target`, `spinePath uses a rail when the target is left of the spine`, `railPath leaves right, runs on railX and returns right`, `returnPath loops below both nodes and labels the curve midpoint`, `pulseKeyframes samples start and end points of the path` (mock `getTotalLength`/`getPointAtLength`), `pulseOffsets staggers evenly with negative delays`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: add workflow edge path geometry"`.

### Task 11: Custom edge (lines, styles, no arrowheads)

**Files:** Create `components/workflow/WorkflowEdge.tsx`, `WorkflowEdge.test.tsx`; extend `WorkflowMap.tsx` (`edgeTypes = { workflow: WorkflowEdge }`, real edges from the graph with `selectable=false`, `interactionWidth={0}`).

Contract: `WorkflowEdge(props: EdgeProps<MapEdge>)` draws one `<path>` (own element, with a ref for pulses; no `BaseEdge`, no `markerEnd`). Path by `(data.kind, orientation, handle ids)` from Task 10. Style from tokens: neutral `--color-border-strong` 1.5px for `plan`/`review`/`tail`; `merge` is purple (`--color-status-merged`) 2px SOLID when `data.integrated`, else the neutral colour DASHED (`5 4`); `return` red (`--color-status-exited`) 1.75px dashed. Dimming: `data-dimmed` from `WorkflowMapContext.related` (`opacity .15`, `transition: opacity var(--duration-fast)`). Edges never intercept pointer events.

- [ ] **Step 1: Write failing tests:** `plan edge is a solid neutral path`, `merge edge is solid purple when integrated and dashed neutral otherwise`, `return edge is dashed red`, `no marker end is rendered`, `edges are dimmed when the hovered node is unrelated`, `uses the rail path in vertical orientation`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: draw dotted-handle connections on the workflow map"`.

### Task 12: Dependency waiting inside the card

**Files:** Create `components/workflow/WorkflowDependencyWait.tsx`, `WorkflowDependencyWait.test.tsx`; plug into `WorkerNode.tsx`; add the `M=3` i18n keys.

**Interfaces:** `WorkflowDependencyWait(props: { chips: WaitingChip[]; onOpen: (mapId: string) => void }): JSX.Element | null` (null for zero chips). While some dependency is not integrated: heading `t("workflow.wait.heading")` + `t("workflow.wait.count", { done, total })`, a segmented bar (one 3px segment per dependency, merged colour when integrated), one chip per dependency (`#41 integrado` with a check, or `#42 <state label>` with a dot), each chip a real `<button>` (`relative z-10`, stops propagation) with a shared `Tooltip` (`workflow.wait.chipTipDone` / `chipTipPending`) and `onOpen(chip.mapId)`. When all are integrated (the worker already started): a single line `t("workflow.wait.startedAfter")` + the chips. Chips use the tone of the dependency's `workerStateView`.

- [ ] **Step 1: Write failing tests:** `shows 1 of 3 ready with a three-segment bar`, `integrated chip shows the check and the integrated word`, `pending chip shows the dependency state label`, `all integrated renders the started-after line`, `no dependencies renders nothing`, `chip click opens that worker and does not open the card`, `chip is keyboard reachable and has a tooltip`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: show dependency waiting inside worker cards"`.

### Task 13: Hover and focus highlighting of related nodes

**Files:** Modify `WorkflowMap.tsx` (hover state + context), `WorkflowNodeShell.tsx`; test in `WorkflowMap.test.tsx`.

Contract: `hoveredId` is set by `pointerenter`/`focusin` on a card and cleared on `pointerleave`/`focusout` (focus keeps working without hover, DESIGN); `related = relatedNodeIds(graph, hoveredId)`; nodes outside `related` get `data-dimmed`, edges not touching the hovered node dim. Opacity only, 120 ms, instant under reduced motion. The selected node never dims.

- [ ] **Step 1: Write failing tests:** `hovering a worker keeps its reviewer, the issue and its dependencies lit and dims the rest`, `focusing a card does the same`, `leaving clears the dimming`, `the selected node is never dimmed`, `no inline background or colour changes happen on hover` (assert the card class list is unchanged apart from `data-dimmed`).
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: light up related nodes on hover and focus"`.

### Task 14: Selection and the #34 hook

**Files:** Create `components/workflow/WorkflowDetailPanel.tsx`, `WorkflowDetailPanel.test.tsx`; modify `WorkflowTab.tsx`, `WorkflowMap.tsx`.

**Interfaces:**
```ts
export type WorkflowDetailPanelProps = { plan: WorkflowPlan; selection: NonNullable<WorkflowSelection>; onClose: () => void; onSelect: (selection: WorkflowSelection) => void };
/** #34 replaces the body of this component. Keep the props stable. */
export function WorkflowDetailPanel(props: WorkflowDetailPanelProps): JSX.Element;
```
`WorkflowTab` owns `selection` state (`useState<WorkflowSelection>(null)`), lays the map and the panel side by side on desktop (panel 360px on the right, `rounded-panel`, the map keeps the rest) and stacked on mobile (panel below), drops the selection if the node no longer exists in the plan. Today's panel renders the node's title and sub-issue number plus `t("workflow.detail.pending")` and a close button (`icon-sm`, tooltip `workflow.detail.close`). `Escape` while focus is inside the tab closes it and returns focus to the selected card's overlay button. Selecting a card, a dependency chip or the `viewRequest` menu item (Task 16) all go through `onSelect`.

- [ ] **Step 1: Write failing tests:** `clicking a card opens the panel with that node`, `clicking a dependency chip selects that worker`, `Escape closes the panel and restores focus to the card`, `selection of a removed node is dropped when the plan refetches`, `the viewport is untouched when the panel opens` (spy on `setViewport`/`fitView`), `panel is below the map in a narrow container`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: select workflow nodes and expose the detail panel hook"`.

### CHECKPOINT 3 - connections, waiting, highlighting (show the person)

- [ ] Lab with `midflight`: show dotted handles at both ends of every line, no arrowheads, merge lines dashed until a worker is integrated (#41 purple solid), #44's card with «Espera a · 1 de 3 listos», bar and chips; click a chip and see the worker selected with the placeholder panel; hover each card and see related nodes stay lit; use Tab to move focus and see the same. Switch to `done` and see the purple lines into the end point.
- [ ] Capture screenshots. **Wait for go-ahead.**

---

# Milestone 4 - Reviewer rounds, return line, pulses

### Task 15: Return line, its label and the worker note

**Files:** Modify `WorkflowEdge.tsx` (label), `WorkerNode.tsx`, `ReviewerNode.tsx`; add the `M=4` keys.

Contract: for a `return` edge, an HTML label in `EdgeLabelRenderer` positioned with `transform: translate(-50%, -50%) translate(Xpx, Ypx)` at `returnPath().label`, pill (`rounded-full`, red text on a 16% red/panel mix via `color-mix`, `text-xs font-medium`, `pointer-events-none`) reading `t("workflow.return.label", { number })` (worker's sub-issue number), dimmed with the edge. The worker card shows `t("workflow.worker.changesRequested")` in the failure colour when `data.returned`. The reviewer card's bottom handle (`ret-out`) and the worker's (`ret-in`) carry `tone="return"` (red dots). Horizontal only; in vertical the line and label are omitted and only the card note remains (as the mockup). Layout already reserves `RETURN_ROW_GAP`.

- [ ] **Step 1: Write failing tests:** `shows the return label with the worker number`, `the worker card says its reviewer asked for changes`, `return handles are red`, `vertical orientation has no return edge or label`, `no return edge when the reviewer approved`, `the label does not take pointer events`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: draw the reviewer return line on the workflow map"`.

### Task 16: Pulses on working and return lines (compositor only)

**Files:** Create `components/workflow/WorkflowPulses.tsx`, `WorkflowPulses.test.tsx`; modify `WorkflowEdge.tsx`; CSS for `.workflow-pulse`.

**Interfaces:** `WorkflowPulses(props: { pathRef: RefObject<SVGPathElement | null>; tone: "working" | "return"; count?: number; durationMs?: number })`. Renders `count` (default 1 for `working`, 2 for `return`) 7px `div.workflow-pulse` dots through `EdgeLabelRenderer` (absolute, `left:0; top:0`, `will-change: transform`, fill `--color-status-working` or `--color-status-exited`), and in a layout effect starts one `el.animate(pulseKeyframes(path), { duration, iterations: Infinity, easing: "linear", delay })` per dot (delays from `pulseOffsets`, durations 2200 ms working / 2400 ms return as the mockup), re-created when the path string changes, `cancel()`ed on cleanup. Nothing renders when `useReducedMotion()` (`motion/react`) is true or when `Element.animate` is missing. Only `transform` is animated; no JS runs per frame.

- [ ] **Step 1: Write failing tests** (mock `Element.animate` with a spy): `starts one infinite linear animation per pulse`, `staggers pulses with negative delays`, `re-creates the animation when the path changes and cancels the old one`, `cancels on unmount`, `renders nothing under reduced motion`, `only working and return edges render pulses` (through `WorkflowEdge`), `pulses never animate anything but transform` (assert keyframe property names).
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS.
- [ ] **Step 5: Performance check (manual, include the trace in the PR):** in the lab open DevTools Performance, record 5 s of the idle `midflight` map: no Recalculate Style/Paint every frame from pulses (DESIGN §10), cards do not re-render.
- [ ] **Step 6: Commit** `git commit -m "feat: pulse working and return lines with compositor animations"`.

### CHECKPOINT 4 - rounds, return line, pulses (show the person)

- [ ] Lab with `midflight`: red dashed line from #43's reviewer back to #43 with «Pidió cambios · vuelve a #43» and pulses, the worker note, blue pulses on #42's line, reviewer pips for two rounds; toggle `prefers-reduced-motion` (DevTools Rendering) and show pulses gone and cards intact; show the performance trace. Switch to the real daemon with a live PUT edit (Demo data B) to show an in-place update with the viewport kept.
- [ ] Capture screenshots/recording. **Wait for go-ahead.**

---

# Milestone 5 - Menu, controls, keyboard, themes, mobile

### Task 17: Orchestrator «⋯» menu

**Files:** Create `components/workflow/WorkflowIssueMenu.tsx`, `WorkflowIssueMenu.test.tsx`; modify `IssueNode.tsx`; add the `M=5` keys.

**Interfaces:** `WorkflowIssueMenu(props: { issueUrl: string; onGoToChat: () => void; onViewRequest: () => void })`. Uses the shared `DropdownMenu` (`components/ui/dropdown-menu.tsx`) and a `Button size="icon-xs" variant="ghost"` with Lucide `Ellipsis`, `aria-label` and `Tooltip` = `t("workflow.issue.more")`, in the card's fixed top-right slot (`relative z-10`, stops propagation, does not shift layout). Items (Lucide icons `MessageSquare`, `FileText`, `ExternalLink`): `goToChat` -> `onGoToChat` (switches to the Chat tab), `viewRequest` -> `onSelect({ nodeId: "issue", section: "request" })` (#34 fills it), `openGithub` -> the repo's external-link opener (`AppLink` / the bridge call it uses; open nothing when `issueUrl === ""`, item disabled).

- [ ] **Step 1: Write failing tests:** `the trigger has an accessible name and a tooltip`, `opens with the three items`, `go to chat calls onGoToChat`, `view request selects the issue with section request`, `open issue opens the issue url externally`, `open issue is disabled without a url`, `menu is keyboard operable and Escape closes it`, `opening the menu does not select the card`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: add the orchestrator actions menu to the issue node"`.

### Task 18: Zoom controls with tooltips

**Files:** Create `components/workflow/WorkflowControls.tsx`, `WorkflowControls.test.tsx`; mount inside `WorkflowMap` bottom-left (`<Panel position="bottom-left">`, no browser default controls).

**Interfaces:** `WorkflowControls(props: { orientation: MapOrientation })` uses `useReactFlow()` (`zoomIn`, `zoomOut`, `fitView`) and `useViewport()` to disable zoom in at `maxZoom` and zoom out at `minZoom`. Three `Button size="icon-sm"` (Lucide `Plus`, `Minus`, `Maximize2`), group `role="group" aria-label={t("workflow.controls.aria")}`, each with `aria-label` + shared `Tooltip` (`zoomIn`, `zoomOut`, `fit`), surface `--card`-level tone, no border, no shadow. Fit uses `FIT_MIN_ZOOM[orientation]`, `maxZoom: 1`, `padding: 0.05`, `duration: 0` under reduced motion else 150.

- [ ] **Step 1: Write failing tests:** `renders three named buttons with tooltips`, `zoom in and out call the React Flow instance`, `fit respects the readable minimum for the orientation`, `buttons disable at the zoom limits`, `controls are reachable by Tab in order`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: add zoom controls with tooltips to the workflow map"`.

### Task 19: Keyboard navigation

**Files:** Create `lib/workflow-keynav.ts`, `lib/workflow-keynav.test.ts`; modify `WorkflowMap.tsx`.

**Interfaces:** `export type NavDirection = "left" | "right" | "up" | "down"; export function nextNodeInDirection(positions: Record<string, Point>, sizes: Record<string, Size>, from: string, direction: NavDirection): string | null` (nearest centre in the half-plane of the direction, ties broken by the smaller perpendicular distance, then by id). Map keys (when focus is inside the map): arrow keys move focus to the neighbouring card's overlay button and keep it scrolled into view (`setCenter` only if outside the viewport, `duration: 0`), `Enter`/`Space` open (native button), `+`/`=` zoom in, `-` zoom out, `0` fit, `Escape` handled by Task 14. Shortcuts are scoped to the map's container and ignored inside the menu, chips' tooltips or text inputs. `tabIndex`: a single roving tab stop on the map (the selected card, else the issue card).

- [ ] **Step 1: Write failing tests:** pure: `moves right from a worker to its reviewer`, `moves down between workers`, `returns null at the edge`, `ties resolve deterministically`. Component: `arrow keys move focus between cards`, `plus, minus and zero drive the viewport`, `keys do nothing while the menu is open`, `Tab enters the map on one stop and leaves to the controls`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: navigate the workflow map by keyboard"`.

### Task 20: Themes, mobile vertical, reduced motion polish

**Files:** Modify `workflow-map.css`, `WorkflowNodeShell.tsx`, `WorkflowMap.tsx`; add `WorkflowMap.theme.test.tsx` (class/token assertions only).

Checklist (each a small change, each with a test or an explicit lab check): every colour is a token (a test greps `workflow-map.css` and the workflow components for `#[0-9a-f]{3,8}` and `rgb(` and fails on any; `color-mix` of tokens is fine); light and dark read the same layering (canvas on the panel tone, cards on `--surface`, handles on the panel tone); vertical: handles hidden, spine/rail edges, cards 226px wide stacked with the offsets of Task 4, the detail panel below, `FIT_MIN_ZOOM.vertical`; narrow-pane behaviour (compact controls); long titles clamp to 2 lines; reduced motion removes pulses, the progress bar slide and the opacity transitions; no scrollbars anywhere in the tab (the global rule applies; assert no `overflow: scroll` is added); the attribution is hidden (open question 4).

- [ ] **Step 1: Write failing tests:** `no hard-coded colours in workflow css or components`, `vertical orientation hides the handle dots`, `reduced motion disables transitions on cards and edges` (matchMedia mock), `long titles carry the line clamp`.
- [ ] **Step 2-4:** run -> FAIL, implement, run -> PASS. **Step 5: Commit** `git commit -m "feat: finish workflow map themes, mobile layout and motion rules"`.

### CHECKPOINT 5 - the finished tab (show the person)

- [ ] Lab, `midflight` then real data: open the `⋯` menu (chat jump works, «Ver lo que le pediste» selects the issue with the placeholder, GitHub opens); hover each control to see its tooltip; zoom in/out/fit and the minimum-readable behaviour; drive the map with the keyboard only; toggle light/dark/System; narrow the pane to see the vertical layout; run the desktop `delegient preview` view too if asked. Compare with the mockup one last time and list the deliberate differences (open questions).
- [ ] Capture final screenshots/recording. **Wait for go-ahead before the PR.**

---

### Task 21: Docs, full verification and the PR

**Files:** Modify `DESIGN.md` (reference-map row «Mapa de flujo de trabajo» pointing at `components/workflow/*`; decisions-log entry listing the exceptions the person approved: dot grid, outlined node cards, red for «pidió cambios»), `docs/STATUS.md` (one line: Workflow tab shipped on `feat/19`, detail panels pending #34).

- [ ] **Step 1: Production purity.** `cd frontend && npm run build`, then `grep -rl "midflight" <build output dir>` and `grep -rl "workflowDemo" <build output dir>` must return nothing (add a marker constant `WORKFLOW_DEMO_FIXTURE_MARKER` in the fixture to make this greppable); `react-flow-test-utils` must not be in the bundle either.
- [ ] **Step 2: Full local verification** (record real output, no claims without it): `npm run frontend:typecheck`; `cd frontend && npx vitest run --config vite.renderer.config.ts` (the COMPLETE suite, including `i18n/instance.test.ts`, `renderer-coverage.test.ts` and `packages/product-ui` boundary tests); `npm run lint` (backend untouched but CI runs it); `npx @redwoodjs/agent-ci run --all` if the Docker socket exists, otherwise name the gap in the PR and check the remote jobs.
- [ ] **Step 3: Commit** `git commit -m "docs: document the workflow map in DESIGN and STATUS"`.
- [ ] **Step 4: PR.** `git push -u origin feat/33-workflow-map` then `gh pr create --base feat/19-orchestrator-workflow --head feat/33-workflow-map --title "feat: workflow map tab for orchestrator sessions" --body-file <file>`. The body follows `.agents/skills/pr-description/SKILL.md` (category counts, the five checkpoint screenshots before/after), lists the API gaps above as follow-ups for #32/#34, the answers to the open questions, ends with `Refs #33` and `Part of #19`, and contains NO AI attribution.

---

## Open design questions (DESIGN.md vs the approved mockup vs the issue)

1. **Card outline.** DESIGN: «borders are exceptional», avoid cards with outlines; mockup: borderless cards on the lane tone; the real board card (`SessionCardView`) has `border border-border`. Plan default: match the board card (the issue asks for the board's cards) and log it. Alternative: borderless on `--group` tone like the mockup.
2. **Dot grid background.** Mockup draws a radial-gradient dot grid on the canvas; DESIGN anti-patterns list textures/decorative gradients. Plan default: keep a very subtle grid (it signals a pannable surface and was approved in the mockup) and log an exception in DESIGN's decisions log; one constant removes it.
3. **Colour of «pidió cambios».** DESIGN's semantic table puts «changes requested» in amber (`--color-status-in-review`), while the sidebar glyph rules say «changes requested: red alert icon», and the mockup/issue say a red dashed return line. Plan default: red (`--color-status-exited`) for reviewer state, return line and worker note; amber stays for «in review». Needs a one-line DESIGN fix.
4. **React Flow attribution.** MIT permits hiding the «React Flow» attribution; xyflow asks (does not require) to keep it unless subscribed to Pro. Plan default: hide it. Decide.
5. **Status label vs pill.** Mockup uses tinted pills; DESIGN reserves pills for states but the board draws a dot/spinner plus tone-coloured text with no fill. Plan default: board's label style.
6. **Tooltip arrow.** Mockup tooltips have an arrow and sit inverted; DESIGN says inverted, flat, no callout treatment. Plan default: the shared `Tooltip` with its own arrow settings (repo primitive wins).
7. **Hover arrow «->» on cards.** Mockup reveals an arrow on hover; the issue forbids hover colour effects and DESIGN allows one fixed hover action slot. Plan default: omit it in #33 (no detail panel yet); #34 may add the slot.
8. **Fit minimum.** Mockup fits at min 0.82 horizontal and 0.4 vertical; the plan uses 0.8 / 0.6 so mobile text stays readable. Confirm the numbers on a real phone-width pane.
9. **Sync node visibility.** #33 lists «siempre o solo cuando haga falta» as undecided. Plan ships «always» (ghost) behind `ALWAYS_SHOW_SYNC_NODE`; decide before merge.
10. **Pulses with GSAP vs WAAPI.** The issue mentions GSAP is available; DESIGN's compositor rule favours WAAPI keyframes (no per-frame JS). Plan uses WAAPI and no GSAP; confirm.
