# Workflow Detail Panels («Flujo de trabajo» side panels) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. **The person watches this work visually: stop at every `CHECKPOINT` and show the real desktop app (skill `delegient-desktop-dev`, with `localStorage.setItem("delegient.dev.workflowDemo", "midflight")`) before starting the next milestone.**

**Goal:** Clicking a card on the workflow map opens a side panel that explains, to a person and without reading chats or GitHub, everything behind that card: the worker (8 tabs), the reviewer (rounds and the project rules it checked), the orchestrator/issue (4 tabs), the final PR, the sync with main and the end point. Where the daemon has no data for a field, the panel says so honestly and the gap is logged as a follow-up.

**Architecture:** Renderer only. `WorkflowDetailPanel` (the #33 placeholder, props already frozen) becomes a router over per-node panels. Each tab reads its own data lazily (TanStack Query, `enabled` only while the tab is visible) through one seam file, `lib/workflow-panel-queries.ts`, which is also the only place that reaches the DEV demo fixture. Panels reuse what the app already has: workspace history/diffs/files hooks and `AoDiffFile` for Cambios, `TopbarOpenEditorButton` patterns and `OpenTargetIcon` for «Abrir en», `useSessionScmSummary` for PR/CI/threads, the #32 plan/time/tool-call/server routes, `Segmented`, `Tooltip`, `DropdownMenu`. One new dependency, **ECharts**, is wrapped once as a reusable `<TimelineChart>` and loaded with `React.lazy` so it only ships when a Tiempo tab opens. Live clocks are derived from the server snapshot (`serverNow` + open counted segment), never from invented client state.

**Tech Stack:** React 19, TypeScript, TanStack Query, i18next (10 locales), Tailwind v4 + tokens, `@xyflow/react` 13 (already there), **`echarts` 6.1.0 (Apache-2.0)**, Vitest + Testing Library, Electron main/preload (one small IPC extension for open-at-line).

**Spec:** GitHub issue #34 (child of #19, section «Vista "Flujo de trabajo"» -> paneles), approved mockup `workflow-maqueta.html` (`renderWorker`/`TABS`, `renderIssue`/`ITABS`, `prFinalHTML`, `endHTML`, reviewer panel, `ganttOption`, `tickSpan`, `diffHTML`), `DESIGN.md` (incl. «Mapa de flujo de trabajo»), `docs/superpowers/plans/2026-12-09-32-workflow-plan-data.md` «Public contract for #33 / #34», `docs/superpowers/plans/2026-12-09-33-workflow-map.md` («API gaps found in #32»). Decisions by the person, 2026-12-09: the worker panel keeps **8 tabs** (Resumen, Cambios, Instrucciones, Actividad, Historial, Git, Tiempo, Consumo) in icon mode with tooltips as a documented DESIGN.md exception to the 2-5 limit; stopped time is shown as «Detenido» and excluded from every total.

## Global Constraints

- Code, comments, branch name and commit messages in English. Branch `feat/34-workflow-panels` created from `origin/feat/19-orchestrator-workflow` (NOT main; #33/PR #43 is already merged there). Work in an isolated worktree (AGENTS.md "Desktop lab"), never the invoking tree: `git fetch origin && git worktree add /tmp/delegient-34 -b feat/34-workflow-panels origin/feat/19-orchestrator-workflow`.
- Conventional commits (`feat:`, `test:`, `chore:`, `docs:`). **NEVER add AI attribution anywhere**: commits, PR body, comments, code, issues. This overrides any default trailer.
- PR targets `feat/19-orchestrator-workflow`; the body carries `Refs #34` and `Part of #19`; it follows `.agents/skills/pr-description/SKILL.md` (category counts, before/after screenshots from the checkpoints) and lists every backend gap below as a separate follow-up.
- **Do not plan or write backend changes inside #34** (`backend/`, `openapi.yaml`, `frontend/src/api/schema.ts`). The only non-renderer change is the Electron open-at-line IPC (Task 7), which the issue itself scopes into #34; if the daemon turns out to need a change there, split it into its own PR and flag it.
- All user-facing text through `t("workflow.*")`. `es.json` and `en.json` by hand; the other eight locales (`de, fr, ja, ko, pt-BR, ru, tr, zh-CN`) get real translations in the same commit, because `i18n/instance.test.ts` requires every English key in every locale and `renderer-coverage.test.ts` bans English literals in JSX attributes (`aria-label`, `title`, `alt`, `placeholder` use `t()`). Add keys per milestone so the suite is green at every checkpoint.
- `DESIGN.md` is the standard: tokens only (no new hex), sentence case, no ALL CAPS, Lucide icons through the shared primitives, **every icon-only control has a `Tooltip` AND an accessible name**, every action is `Button`, rows/tabs/disclosures are `Pressable` (never a raw `<button>` outside `components/ui/`), keyboard focus is the single inset 2px `--ring` outline, no scrollbars (scroll by wheel/trackpad/keyboard), looping animation only on `transform`/`opacity`, `prefers-reduced-motion` removes motion, no nested outlined cards (group by tone `--group`/`--piece` and hairline dividers), no repeated metric tiles when a table or list is clearer, tabular figures for every number, mono only for code-like values (branches, paths, commands, hashes).
- Issue-specific: **no hover colour effects, no entrance animations (panel, tabs and content appear in their final state; the Segmented pill slide is the one approved tab motion and stays), no summary strip.** `packages/product-ui` must not import hooks, i18n, the API schema or ECharts (`import-boundary.test.ts`).
- State is derived on the daemon; the UI never stores or invents a status. Running clocks are drawn from `serverNow` plus the open counted segment. Stopped time is never added to any total on the client.
- The DEV demo fixture is DEV-only and must be unreachable from production. Every dynamic `import("../dev/...")` lives inside a function whose body contains the literal `import.meta.env.DEV && IS_DEV` (Vite folds only the literal; a re-exported constant alone is not folded, the #33 lesson). Verified in Task 23.
- Verification before the PR handover: `npm run frontend:typecheck`; the COMPLETE `cd frontend && npx vitest run --config vite.renderer.config.ts`; `cd frontend && npm run build`; `npm run lint`; `npx @redwoodjs/agent-ci run --all` if the Docker socket exists, otherwise name the exact gap and check the remote jobs.

## Decisions made in this plan

| Decision | Choice | Why |
|---|---|---|
| Chart library | **`echarts` 6.1.0**, published 2026-05-19 (about 3 weeks old, newest stable at least 2 weeks old; `6.1.0-rc.*` are newer prereleases and are not used), license **Apache-2.0**, range `^6.1.0`. Source https://github.com/apache/echarts | Issue #34 names it. 6.0.0 (2025-07-30) is the fallback if 6.1.0 shows a regression. Verify with `npm view echarts version time license` before installing and note the same in the PR. Check the installed `.d.ts` for every import below (v6, not v5 docs). |
| Chart wrapper | `<TimelineChart>` in `components/charts/`, generic (rows + items + now), imported through `React.lazy`; tree-shaken: `echarts/core` + `CustomChart` + `GridComponent` + `TooltipComponent` + `DataZoomInsideComponent` + `MarkLineComponent` + `CanvasRenderer` only | Keeps the full bundle out of the main chunk (~ a few hundred KB instead of ~1 MB) and the issue wants it "cargada solo en esta vista". |
| Chart theming | Colours come from CSS tokens resolved at runtime (`resolveCssColor` through a 1x1 canvas round trip so `color-mix()` and `var()` become `rgba()`; a plain computed style can return `color(srgb ...)`, which zrender does not parse). The option is rebuilt on theme change (reuse the theme hook #33 feeds React Flow `colorMode` from) | Light/dark parity with no new hex. |
| Chart motion | `animation: false` always; markLine «ahora» redrawn on the 1 s clock tick (no animated transition); reduced motion changes nothing else | DESIGN: motion is functional; a Gantt needs none. |
| Chart accessibility | The canvas is `role="img"` with an `aria-label` summary, and every chart sits above or beside a real table («Registro de tramos» / «Por worker») that carries the same data | Canvas is not readable by assistive tech. |
| Segment colours | `working` `--color-status-working`; `fixing` `--color-status-exited`; `waiting_ci` `--color-status-validating`; `in_review` `--color-status-in-review`; `ready_to_integrate` `--color-status-ready`; `integrated` `--color-status-merged`; `waiting_human` `--color-status-needs-you`; `queued`/`waiting_deps` muted; **`stopped`: no fill, dashed outline in `--color-text-passive`, label «Detenido»** (reads as a gap). Colour is never the only signal: the legend and table name every state | DESIGN semantic table; the mockup's pink/strong extras are not new tokens. |
| Live clock | One shared 1 s store (`useSyncExternalStore`), not one interval per clock; paused while the document is hidden; `aria-live="off"`; tabular figures. Displayed value = server snapshot at `serverNow` + (now - `serverNow`) only when the open segment is a counted state (working/fixing for work; any non-stopped state for elapsed). A `stopped` open segment freezes every clock and shows «Detenido» | Mirrors backend `AggregateTime` without re-implementing it; stopped time can never leak into a total. |
| Panel width | 8 icons at 40 px plus the chosen label do not fit 360 px. Panel is **480 px** (min(480, 45 % of the pane)); Cambios and Tiempo widen to **min(760, 65 %)** like the mockup's `.wide`; below 900 px pane width it sits under the map (60 % height); below 700 px it becomes a full-pane sheet with a Back button. Segmented falls back to icon-only (tooltips carry the names) when `getRevealWidths` says the label does not fit | Fits #19 «el panel se ensancha». Confirm the numbers in the P1 checkpoint. |
| Command explanations | `ToolCallResponse.summary` first; when empty, `describeCommand(command)` maps a closed table of well-known families (`go test`, `npm run <script>`, `git push`, `npm run dev*` ...) to an i18n key; otherwise nothing is shown. No guessing, no outcome claims | Daemon gives the agent's own description only when the agent supplied one (Claude's Bash `description`). See gap G3. |
| Reviewer comments on diff lines | `SessionPRSummary.threads` (path, line, comments, resolved) of the worker session, matched by `path` + `line` to diff rows; shown as «Revisor · {agent}» with resolved/open state. The round and verdict next to a comment are NOT claimed (threads carry no round) | See gap G6. |
| Key figures | Tiempo/Git/PR use a two-column definition list and the shared group/divider rows, not big metric tiles | DESIGN anti-pattern «repeated metric tiles»; the mockup's `.thero`/`.gstats` tiles are rendered as lists (open question 3). |
| Disclosures | `Pressable` + chevron + `aria-expanded` with the content mounted only when open (no `<details>`) | Shared primitive rule; keyboard and focus behave like the rest of the app. |
| Copy buttons | `Button size="icon-xs" variant="quiet"` + `Tooltip` «Copiar» + `showGlobalToast` (same toast as `TopbarOpenEditorButton`) | Reuse. |

## Coordinator decisions (binding, from the person on 2026-12-09)

- **The approved mockup is the visual source of truth, as in #33.** Where this plan defaulted away from the mockup (open design questions 2-7: outlined boxes, big numbers/clocks and stat tiles, tinted status pills, Gantt colours, disclosures), follow the MOCKUP and document each difference as a workflow-panel exception in DESIGN.md (same section style as «Mapa de flujo de trabajo»). Exceptions that still hold: no hover colour effects, no entrance animations, no summary strip, colours only from tokens (no hard-coded hex), and the shared repo `Tooltip` (as decided for #33). Accessibility rules (keyboard, `aria-*`, reduced motion) are never relaxed.
- **8 tabs:** decided, icon mode with tooltips, DESIGN.md exception (Task 1).
- **Live clock:** 1 s shared tick, as the mockup.
- **Missing data:** honest empty states, never invented text. The backend gaps G1-G9 are built IN PARALLEL in a separate sub-issue (see `gh issue list` for «Datos del daemon para los paneles»); when a field lands on `feat/19-orchestrator-workflow`, wire it. Until then the empty state stays.
- **«Cerrará al integrarse»:** use «Hace referencia a» while the daemon does not know the final PR body.
- **Reviewer line comments:** show them without round/verdict until G6 lands.
- **Open at line:** stays in #34 (the issue scopes it).
- **«Detenido» in the Gantt:** dashed-gap treatment, to be confirmed by the person at P4.
- **Watching live:** add a DEV-only `import.meta.env.VITE_WORKFLOW_DEMO` switch next to the localStorage one in `dev/workflow-demo-fixture.ts` (localStorage wins; both behind the literal `import.meta.env.DEV` gate) so the coordinator can launch the dev app already on a scenario. Never ship it in production.

## Data sources: which panel fields have a source and which do not

Legend: OK = real source today; PARTIAL = usable with a stated limit; MISSING = honest empty state + follow-up.

| Panel / field | Source | Status |
|---|---|---|
| **Worker header**: number, title, state, «Worker · agente · modelo · razonamiento» | `GET /sessions/{id}/workflow-plan` node `subIssue`, `state`, `agent`, `model`, `effort` | OK (`model` is `""` until the worker session reports it: show agent only) |
| Worker header: «Revisor · agente · veredicto» | node `reviewer.agent`, `reviewer.state` | PARTIAL (`agent` is `""` before the first review; e2e nodes have `reviewer: null`; #33 gaps 1-2) |
| **Resumen** «¿Se puede integrar en la rama del issue?» (3 conditions) | node `pr.integrable {ci, approved, noConflicts, checksRan}` + node `state` | OK |
| Resumen: what CI ran (names, status, link) | `useSessionScmSummary(workerSessionId)` -> `SessionPRSummary.ci.checks` | OK once the PR exists; else «Empiezan cuando el worker abra su PR» |
| Resumen: «Qué va a hacer» | sub-issue body / the brief's goal | MISSING (plan has only `number/title/url`; gap G1). Fallback: the first user request of the worker conversation (`GET /sessions/{id}/history`) shown as «Lo que se le pidió», plus a link to the sub-issue |
| Resumen: «Qué debe cumplir» (criteria, how checked, met?) | acceptance criteria of the sub-issue + per-criterion verdict | MISSING (G1). Honest empty state with link to the sub-issue; reviewer rule checks (below) are shown separately |
| Resumen: «Orden con los demás workers» | node `dependencies[]` (waits for) + inverse of every node's `dependsOn` (unblocks) | OK (derived client-side) |
| **Cambios**: commit selector («Todos», each commit, «Sin commit») | `GET /sessions/{id}/workspace/history` -> `commits[]` (sha, subject, author, timestamp, files), `view`, `ahead/behind`; PR: `GET /sessions/{id}/pr/{n}/files` -> `commits[]` | OK |
| Cambios: file list (status, +/-) filtered by commit | `commits[].files[]` (`WorkspaceFileSummary`: status added/modified/deleted/renamed, additions, deletions) or `GET .../workspace/files` / `GET .../pr/{n}/files` -> `files[]` | OK |
| Cambios: «Sin commit» (work in progress) | `POST /sessions/{id}/workspace/diffs` with `scope: "uncommitted"` / files response sections | OK |
| Cambios: diff of ONE file | `POST /sessions/{id}/workspace/diffs` `{paths:[path], scope, commitSha \| commitShas \| prNumber}` -> `groups[].patch` rendered by the existing `AoDiffFile` | OK |
| Cambios: reviewer comment on the exact line | `SessionPRSummary.threads[]` (`path`, `line`, `comments[]`, `resolved`) | PARTIAL (only with a PR; no round/verdict per thread; G6) |
| Cambios: «Abrir» in the editor at the first changed line | `editorHandoff:open` (Electron IPC) opens the worktree only | MISSING today: needs `{ path, line }` support in Electron main + preload + `shared/editor-handoff.ts` (Task 7; G5 for the daemon side if needed). First changed line is computed client-side from the patch |
| **Instrucciones**: exact text received | first user turn(s) of `GET /sessions/{id}/history` (`turns[].userRequest`, `at`, `harness`) | PARTIAL (history of the conversation; the daemon does not persist the composed delivery text separately; G2) |
| Instrucciones: structured card (Objetivo, Contexto, Puede tocar, No debe tocar, Criterios, Entrega) | none: the brief is free text | MISSING (G1/G2). Render the exact text as markdown; do not parse it into fields |
| Instrucciones: later corrections with time and origin | later `turns[]` (time `at`); origin (orchestrator vs reviewer vs person) | PARTIAL (time yes, origin no; G2) |
| **Actividad** «Ahora mismo»: what, since | `GET /sessions/{id}/activity` (`SessionStepResponse`: tool, startedAt, endedAt) + node `state`/`stateSince` | OK |
| Ahora mismo: file being edited | none | MISSING (G4) |
| Ahora mismo: command in progress | `GET /sessions/{id}/tool-calls?kind=command` entry with `endedAt: null` | OK |
| Herramientas: skills used | tool-calls `kind=skill` (`name`, `startedAt`) + skill descriptions from `GET /sessions/{id}/conversation/skills` (`description`) | OK (description absent for unknown skills) |
| Herramientas: MCPs, count, for what | tool-calls `kind=mcp` (`mcpServer`, `name`, `summary`, `startedAt`); count derived | PARTIAL (what the MCP server is: no catalog, G8; per-call purpose only via `summary`) |
| Herramientas: servers (on/off, address, time range) | `GET /sessions/{id}/servers` (`command`, `url`, `port`, `running`, `startedAt`, `stoppedAt`) | OK (the «para qué» line is MISSING, G8) |
| Comandos: command, time, duration, result, exit code, output | tool-calls `kind=command` (`command`, `startedAt`, `durationMs`, `failed`, `exitCode`, `output`, `outputTruncated`) | OK (TUI sessions persist these via #32 Task 10; chat sessions too) |
| Comandos: «qué hace en palabras» | `ToolCallResponse.summary` | PARTIAL (only when the agent supplied it; client family table fallback; G3) |
| **Historial**: full timeline | no single endpoint: merge tool-calls (all kinds), `time.segments`, `SessionPRSummary.commits`, review `rounds[]` (`createdAt`, verdict), PR `stateChangedAt`/`createdAt`, history turns | PARTIAL (file reads/edits and a per-run CI history do not exist: G4) |
| **Git**: branch, where it comes from | node `branch`, `pr.targetBranch` / `plan.issue.branch` | OK |
| Git: commits ahead/behind | `workspace/history` `ahead`/`behind` (checked-out view only) | OK |
| Git: last push, commits still to push | none | MISSING (G7). Show «Sin datos de subida» only when ahead > 0 and no PR head is known |
| Git: PR (state, target, CI, review, conflicts, integrates?) | node `pr` + `SessionPRSummary` (`mergeability`, `review`, `ci`, `htmlUrl`) | OK |
| Git: commits with GitHub link | `SessionPRSummary.commits[]` (`sha`, `headline`, `committedAt`) + `htmlUrl`/repo to build the commit URL | OK |
| **Tiempo**: work, total since launch, live | `GET /workflow-plans/{planId}/time` -> `perNode[]`, `segments[]`, `serverNow`, plus node `timing` | OK |
| Tiempo: estimated by the orchestrator and difference | node `estimateSeconds` (nullable) | PARTIAL (null until the orchestrator sets it: show «Sin estimar», no difference) |
| Tiempo: rework, overrun warning | node `timing.reworkSeconds`, `timing.overrun` | OK |
| Tiempo: where the time went (per state), segment log, Gantt | `time.segments[]` (`state`, `startedAt`, `endedAt`, `subjectKind`) | OK |
| Tiempo: stopped («Detenido») | segment `state: "stopped"` (excluded by the daemon from every aggregate) | OK |
| **Consumo**: cost, tokens uncached/cache read/cache write/output, cache % | node `usage` (`available`, `uncachedInputTokens`, `cacheReadTokens`, `cacheWriteTokens`, `outputTokens`, `cacheHitRatio`, `costNanos`, `costKind`) | OK (`available:false` -> honest empty state) |
| Consumo: turns, duration, model line | none | MISSING (omit the line; G9) |
| **Reviewer**: who it reviews, agent | node `reviewer.agent`, `subIssue`, worker `agent` | OK (agent `""` before first review) |
| Reviewer: model/harness per round, reviewer tokens | none on the plan round; reviewer tokens not recorded (#32 R2) | MISSING (G6) |
| Reviewer: «Qué revisa» (the sub-issue's criteria) | sub-issue body | MISSING (G1): static sentence + link to the sub-issue |
| Reviewer: rounds (commit, verdict, text, time, status) | `reviewer.rounds[]` | OK (verdict enum has no `comment`: any other value reads as «sin veredicto») |
| Reviewer: «Reglas del proyecto que comprobó» (one by one, source file) | `rounds[].ruleChecks[]` (`text`, `status`, `source`, `sourceLine`, `kind`) + `reviewer.ruleChecksAvailable` | OK (`ruleChecksAvailable:false` -> «Esta revisión es anterior a las reglas del proyecto», not a failure) |
| Reviewer: what happens next | derived from `reviewer.state` + node state | OK |
| **Issue header**: agent, model, effort | orchestrator session (`GET /sessions/{id}` -> `harness`, `model`, `effort`) | OK |
| Issue header: «N sub-issues · ...» and the live «lleva» clock | plan `nodes[].state`, `totals.issueElapsedSeconds`, `serverNow` | OK |
| Issue Resumen | plan `status`, nodes, `estimateSeconds`, `totals` | OK (derived) |
| Issue Instrucciones: what the person asked (with time, later messages) | `GET /sessions/{orchestratorSessionId}/history` -> `turns[].userRequest/at` | OK |
| Issue Instrucciones: what Delegient added (orchestrator rules, project rules, settings, repo context) and the EXACT text the model received | none persisted as such | MISSING (G2). Show the person's messages and a plain statement that Delegient's own rules are not stored with the session |
| Issue Workers | plan `nodes[]` (state, agent, reviewer, `timing`) | OK |
| Issue Tiempo: real issue time, summed agent work, estimate, parallel factor, waits, per-worker Gantt and table with «Total del issue» | plan `totals` + `GET /workflow-plans/{planId}/time` (`perNode`, `segments`, `totals`) | OK (estimate PARTIAL as above) |
| **PR final** header: `issue branch -> main`, GitHub link, state | plan `issue.branch`, `defaultBranch`, `finalPr {url, number, state}` | OK (`finalPr` null until opened: «Todavía no se ha abierto») |
| PR final: opened-at | none | MISSING (omit) |
| PR final: «¿Se puede integrar en main?» - sub-issues integrated | nodes `state === "integrated"` | OK |
| PR final: automatic checks with everything together (list), conflicts, your review | `finalPr.ci`, `finalPr.mergeability`, `finalPr.reviewDecision`; check names via `useSessionScmSummary(orchestratorSessionId)` if the daemon tracks the final PR on the orchestrator session (verify at start of Task 19) | PARTIAL (summary yes; list of checks unverified; G7) |
| PR final: «al día con main» | none (`lastSyncedAt` / `mainAdvanced`, #33 gap 3) | MISSING (G7) |
| PR final: accumulated changes (files, +, -) | `GET /sessions/{orchestratorSessionId}/pr/{finalPr.number}/files` if tracked on that session | PARTIAL (verify; G7) |
| PR final: what it will close, steps «Al pasar a listo» | issue + sub-issue numbers from the plan; steps are static i18n | OK (wording says «Hace referencia a», not «cerrará», when the PR body is unknown) |
| **Sync node** panel: what / when / how, current state | static i18n + plan `status === "syncing"` | OK; «main no ha cambiado desde» MISSING (G7) |
| **End node** panel: what happens on integration, link to final PR, finished time | static i18n + `finalPr.url` + plan `finishedAt` | OK |

## Backend gaps (each a separate follow-up issue; none is implemented in #34)

- **G1 Sub-issue content in the plan:** body, acceptance criteria, planned files and a per-criterion check result. Unblocks «Qué va a hacer», «Qué debe cumplir», the structured brief card and the reviewer's «Qué revisa». (#32)
- **G2 Persist the delivered prompts:** the composed text sent to the orchestrator (rules version, project rules, settings, repo context) and to each worker, plus the origin of each later correction (orchestrator, reviewer, person). Unblocks «Lo que Delegient le añadió» and «Texto exacto». (#29/#32)
- **G3 Command explanation when the agent gave none:** a daemon-side classifier or summary field filled for every command. Client fallback table ships meanwhile. (#32 Task 10)
- **G4 Activity events:** file being edited now, file reads/edits as timeline events, per-run CI history; ideally one `GET /sessions/{id}/events` merged timeline so the client stops merging 5 sources. (#32)
- **G5 Open at line:** if `editorHandoff:open` needs a daemon route to resolve a worktree-relative path safely (verify in Task 7 whether `GET /sessions/{id}/workspace/resolve` is enough).
- **G6 Review round metadata:** link a thread/comment to its round and verdict, the reviewer model/harness per round, and reviewer token usage (#32 R2). (#31/#32)
- **G7 Git/sync facts:** last push time and commits still to push per worker; `lastSyncedAt` / `mainAdvanced` / behind-count for the issue branch vs main; the final PR's check list, opened-at and accumulated changes when the final PR is not tracked on the orchestrator session. (#32; carries #33 gap 3)
- **G8 Catalog text:** what an MCP server is and what a server the agent started is for. (#32/#4)
- **G9 Usage detail:** turns and duration per worker. Plus the two #33 gaps still open: reviewer lane for `e2e` nodes and the planned reviewer harness before the first review.
- **Estimates:** `estimateSeconds` stays null until the orchestrator sets it (#29 prompt); the panels already read it when present.

## Review Focus

1. Lazy data: a tab that is not visible issues no request; switching nodes cancels nothing that matters and never shows another node's data (query keys include the node/session id).
2. Honest states: every field marked PARTIAL/MISSING renders an explicit empty or limited state; nothing is fabricated; the fixture never leaks into production (Task 23).
3. Time truth: stopped time is excluded from totals, the clock never ticks across a `stopped` open segment, running clocks agree across header, Tiempo tab and Workers table (one shared tick).
4. Diff correctness: only the selected file's patch is parsed and rendered; changing the commit selection resets a selection that is no longer in the list; reviewer comments land on the exact line; «Abrir» is disabled for deleted files and opens at the first changed line.
5. Tab bar: 8 tabs, tooltips + accessible names, roving keyboard, the active tab named, the exception documented in DESIGN.md.
6. Chart: tree-shaken imports only, lazy chunk, themed in light/dark, no animation, a real table beside it, disposed on unmount, resized by `ResizeObserver`.
7. Panel lifecycle: a plan refetch while a panel is open does not reset its tab, scroll, commit selection or expanded disclosures; Escape closes and restores focus to the card (#33 behaviour kept).
8. i18n: all keys in 10 locales, plural-safe, no concatenated sentences.

## File Structure

Create (all under `frontend/src/renderer/`):
- `lib/workflow-panel-model.ts` (+ `.test.ts`): pure helpers: `unblockedBy`, `integrationGate`, `segmentLabelKey`, `segmentTone`, `countedDelta`, `firstChangedLine`, `groupToolCalls`, `buildHistoryEvents`, `describeCommand`, `finalPrChecklist`.
- `lib/workflow-panel-queries.ts` (+ `.test.ts`): query keys, fetchers and the only DEV-fixture gate for panels.
- `hooks/useWorkflowPanelData.ts` (+ `.test.tsx`): `useWorkflowTime`, `useWorkerToolCalls`, `useWorkerServers`, `useWorkerHistory`, `useWorkerWorkspace`, `useWorkerScm`, `useSessionSkills`, `useSessionView`.
- `hooks/useLiveClock.ts` (+ `.test.ts`): shared 1 s store and `useLiveSeconds`.
- `dev/workflow-demo-panels.ts` (+ `.test.ts`): DEV-only panel fixture, typed against the schema.
- `components/charts/TimelineChart.tsx`, `TimelineChart.lazy.tsx`, `timeline-chart-option.ts` (+ tests), `resolve-css-color.ts` (+ test).
- `components/workflow/panel/`:
  - `PanelFrame.tsx` (header, close, width mode, scroll body), `PanelSection.tsx`, `PanelDisclosure.tsx`, `PanelEmpty.tsx`, `ChecklistRow.tsx`, `LiveDuration.tsx`, `CopyButton.tsx`, `StateChip.tsx`.
  - `WorkerPanel.tsx`, `WorkerTabs.tsx`, `worker-tabs.ts` (tab ids, icons, widths).
  - `WorkerSummaryTab.tsx`, `WorkerChangesTab.tsx` (`CommitPicker.tsx`, `ChangedFileList.tsx`, `FileDiffPane.tsx`, `OpenInMenu.tsx`), `WorkerInstructionsTab.tsx`, `WorkerActivityTab.tsx` (`CommandRow.tsx`, `ToolsList.tsx`), `WorkerHistoryTab.tsx`, `WorkerGitTab.tsx`, `WorkerTimeTab.tsx`, `WorkerUsageTab.tsx`.
  - `ReviewerPanel.tsx`, `IssuePanel.tsx` (`IssueSummaryTab.tsx`, `IssueInstructionsTab.tsx`, `IssueWorkersTab.tsx`, `IssueTimeTab.tsx`), `FinalPrPanel.tsx`, `SyncPanel.tsx`, `EndPanel.tsx`.
  - one `*.test.tsx` per component above.

Modify:
- `components/workflow/WorkflowDetailPanel.tsx` (router; props unchanged), `WorkflowTab.tsx` (panel widths, mobile sheet), `WorkflowMapContext.ts` (no change to `WorkflowSelection`; `section` gains no new values in #34).
- `lib/workflow-presentation.ts` (segment labels/tones next to the node-state ones).
- `dev/workflow-demo-fixture.ts` (richer `midflight`/`done` nodes: estimates, usage, a failing rule check, a stopped segment id wiring).
- `shared/editor-handoff.ts`, `preload.ts`, `main/*editor-handoff*` (open-at-line, Task 7).
- `i18n/{es,en,de,fr,ja,ko,pt-BR,ru,tr,zh-CN}.json`.
- `frontend/package.json` + `package-lock.json` (`echarts`).
- `DESIGN.md` (segmented exception, workflow panels section, decisions-log rows), `docs/STATUS.md`.

## i18n keys (new, `workflow.panel.*`; Spanish and English written by hand, other 8 locales translated for real)

| Key | es | en |
|---|---|---|
| `workflow.panel.back` | Volver al mapa | Back to the map |
| `workflow.panel.workerRole` | Worker | Worker |
| `workflow.panel.reviewerRole` | Revisor | Reviewer |
| `workflow.panel.orchestratorRole` | Orquestador | Orchestrator |
| `workflow.panel.reasoning` | razonamiento {{effort}} | {{effort}} reasoning |
| `workflow.panel.noData` | Todavía no hay datos. | No data yet. |
| `workflow.panel.notAvailable` | Delegient todavía no guarda este dato. | Delegient does not store this yet. |
| `workflow.panel.openOnGithub` | Abrir en GitHub | Open on GitHub |
| `workflow.panel.copy` | Copiar | Copy |
| `workflow.panel.copied` | Copiado | Copied |
| `workflow.tab.summary` | Resumen | Summary |
| `workflow.tab.changes` | Cambios | Changes |
| `workflow.tab.instructions` | Instrucciones | Instructions |
| `workflow.tab.activity` | Actividad | Activity |
| `workflow.tab.history` | Historial | History |
| `workflow.tab.git` | Git | Git |
| `workflow.tab.time` | Tiempo | Time |
| `workflow.tab.usage` | Consumo | Usage |
| `workflow.tab.workers` | Workers | Workers |
| `workflow.tab.listLabel.worker` | Detalle del worker | Worker detail |
| `workflow.tab.listLabel.issue` | Detalle del issue | Issue detail |
| `workflow.gate.title.issueBranch` | ¿Se puede integrar en la rama del issue? | Can it be integrated into the issue branch? |
| `workflow.gate.yes` | Sí | Yes |
| `workflow.gate.notYet` | Todavía no | Not yet |
| `workflow.gate.no` | No | No |
| `workflow.gate.why.ready` | Los checks pasan, su revisor lo aprobó y no hay conflictos. | Checks pass, its reviewer approved it and there are no conflicts. |
| `workflow.gate.why.missing` | Falta: {{missing}}. | Missing: {{missing}}. |
| `workflow.gate.cond.ci` | Checks del CI | CI checks |
| `workflow.gate.cond.review` | Aprobación del revisor | Reviewer approval |
| `workflow.gate.cond.conflicts` | Sin conflictos con la rama del issue | No conflicts with the issue branch |
| `workflow.gate.cond.checksRan` | Los checks llegaron a correr | The checks actually ran |
| `workflow.gate.noPr` | Todavía no hay PR: se evalúa cuando el worker lo abra. | There is no PR yet: it is evaluated when the worker opens it. |
| `workflow.ci.whatTitle` | Qué comprobó el CI | What the CI checked |
| `workflow.ci.whatBody` | Pruebas automáticas que GitHub corre sobre el PR. Si una falla, no se puede integrar y el error vuelve al worker. | Automatic tests GitHub runs on the PR. If one fails it cannot be integrated and the error goes back to the worker. |
| `workflow.ci.none` | Empiezan cuando el worker abra su PR. | They start when the worker opens its PR. |
| `workflow.summary.willDo` | Qué va a hacer | What it will do |
| `workflow.summary.askedOf` | Lo que se le pidió | What it was asked |
| `workflow.summary.mustMeet` | Qué debe cumplir | What it must meet |
| `workflow.summary.mustMeetEmpty` | Los criterios de este sub-issue viven en GitHub; Delegient aún no los guarda. | This sub-issue's criteria live on GitHub; Delegient does not store them yet. |
| `workflow.summary.order` | Orden con los demás workers | Order among the other workers |
| `workflow.summary.waitedFor` | Esperó a {{list}} | Waited for {{list}} |
| `workflow.summary.waitsFor` | Espera a {{list}} | Waits for {{list}} |
| `workflow.summary.unblocks` | Desbloquea a {{list}} | Unblocks {{list}} |
| `workflow.summary.independent` | No depende de nadie ni bloquea a nadie. | It depends on nobody and blocks nobody. |
| `workflow.changes.base` | respecto a {{branch}} | against {{branch}} |
| `workflow.changes.pickerLabel` | Elegir qué cambios ver | Choose which changes to see |
| `workflow.changes.all` | Todos los cambios | All changes |
| `workflow.changes.allMeta` | {{count}} commits | {{count}} commits |
| `workflow.changes.uncommitted` | Sin commit | Uncommitted |
| `workflow.changes.uncommittedMeta` | Trabajo en curso, todavía no está en ningún commit | Work in progress, not in any commit yet |
| `workflow.changes.fileCount` | {{count}} archivo | {{count}} file (one) |
| `workflow.changes.fileCount_other` | {{count}} archivos | {{count}} files |
| `workflow.changes.filesLabel` | Archivos cambiados | Changed files |
| `workflow.changes.status.added` | Creado | Created |
| `workflow.changes.status.modified` | Modificado | Modified |
| `workflow.changes.status.deleted` | Borrado | Deleted |
| `workflow.changes.status.renamed` | Renombrado | Renamed |
| `workflow.changes.comments` | {{count}} comentario | {{count}} comment |
| `workflow.changes.comments_other` | {{count}} comentarios | {{count}} comments |
| `workflow.changes.empty` | Todavía no hay cambios: este worker no ha tocado ningún archivo. | No changes yet: this worker has not touched any file. |
| `workflow.changes.noWorkspace` | No se encuentra el espacio de trabajo de este worker. | This worker's workspace could not be found. |
| `workflow.changes.deferred` | Diff demasiado grande para mostrarlo aquí. Ábrelo en el editor. | Diff too large to show here. Open it in the editor. |
| `workflow.changes.reviewerComment` | Revisor · {{agent}} | Reviewer · {{agent}} |
| `workflow.changes.commentResolved` | Resuelto | Resolved |
| `workflow.changes.commentOpen` | Sin resolver | Unresolved |
| `workflow.changes.viewCommit` | Ver el commit en GitHub | View the commit on GitHub |
| `workflow.open.mainAtLine` | Abrir en la línea {{line}} en {{editor}} | Open at line {{line}} in {{editor}} |
| `workflow.open.main` | Abrir en {{editor}} | Open in {{editor}} |
| `workflow.open.more` | Más opciones para abrir | More ways to open |
| `workflow.open.deleted` | El archivo está borrado: no se puede abrir en un editor | The file is deleted: it cannot be opened in an editor |
| `workflow.open.copyPath` | Copiar ruta | Copy path |
| `workflow.open.finder` | Finder | Finder |
| `workflow.open.terminal` | Terminal | Terminal |
| `workflow.instructions.exact` | Texto exacto que recibió | Exact text it received |
| `workflow.instructions.exactHint` | Todo junto, como lo recibió el modelo. | All together, as the model received it. |
| `workflow.instructions.first` | Instrucciones iniciales | Initial instructions |
| `workflow.instructions.followUps` | Correcciones posteriores | Later corrections |
| `workflow.instructions.followUpAt` | {{time}} | {{time}} |
| `workflow.instructions.notStoredCard` | La ficha por apartados todavía no se guarda: aquí va el texto tal cual. | The per-section card is not stored yet: here is the text as is. |
| `workflow.instructions.notStarted` | Aún no tiene instrucciones: el orquestador las escribe al lanzarlo. | It has no instructions yet: the orchestrator writes them when it launches it. |
| `workflow.activity.now` | Ahora mismo | Right now |
| `workflow.activity.nowIdle` | No está haciendo nada ahora mismo. | It is doing nothing right now. |
| `workflow.activity.currentCommand` | Comando en curso | Running command |
| `workflow.activity.since` | Desde {{time}} | Since {{time}} |
| `workflow.activity.sub.tools` | Herramientas que usó | Tools it used |
| `workflow.activity.sub.commands` | Comandos que corrió | Commands it ran |
| `workflow.activity.subLabel` | Qué ver de la actividad | What to see of the activity |
| `workflow.activity.skills` | Skills | Skills |
| `workflow.activity.skillsHint` | guías de trabajo que cargó | work guides it loaded |
| `workflow.activity.mcps` | MCPs | MCPs |
| `workflow.activity.mcpsHint` | servicios externos que consultó | external services it queried |
| `workflow.activity.servers` | Servidores | Servers |
| `workflow.activity.serversHint` | procesos que levantó | processes it started |
| `workflow.activity.uses` | {{count}} uso | {{count}} use |
| `workflow.activity.uses_other` | {{count}} usos | {{count}} uses |
| `workflow.activity.serverOn` | Encendido | On |
| `workflow.activity.serverOff` | Apagado | Off |
| `workflow.activity.address` | Dirección | Address |
| `workflow.activity.schedule` | Horario | Hours |
| `workflow.activity.none` | Ninguno. | None. |
| `workflow.activity.noTools` | Todavía no ha usado ninguna herramienta. | It has not used any tool yet. |
| `workflow.activity.noCommands` | Todavía no ha corrido ningún comando. | It has not run any command yet. |
| `workflow.activity.cmd.ok` | Bien · salida {{code}} | Passed · exit {{code}} |
| `workflow.activity.cmd.failed` | Falló · salida {{code}} | Failed · exit {{code}} |
| `workflow.activity.cmd.running` | En curso | Running |
| `workflow.activity.cmd.server` | Servidor | Server |
| `workflow.activity.cmd.showOutput` | Ver la salida | Show the output |
| `workflow.activity.cmd.truncated` | La salida está recortada. | The output is truncated. |
| `workflow.activity.cmd.copy` | Copiar el comando | Copy the command |
| `workflow.activity.cmd.what.goTest` | Corre los tests de Go | Runs the Go tests |
| `workflow.activity.cmd.what.npmScript` | Corre el script «{{script}}» de npm | Runs the npm script "{{script}}" |
| `workflow.activity.cmd.what.typecheck` | Comprueba que el TypeScript compila sin errores | Checks that the TypeScript compiles with no errors |
| `workflow.activity.cmd.what.devServer` | Levanta la app en modo desarrollo | Starts the app in development mode |
| `workflow.activity.cmd.what.gitPush` | Sube sus commits a GitHub | Pushes its commits to GitHub |
| `workflow.activity.cmd.what.gitCommit` | Guarda un commit | Records a commit |
| `workflow.history.title` | De principio a fin | From start to finish |
| `workflow.history.count` | {{count}} evento | {{count}} event |
| `workflow.history.count_other` | {{count}} eventos | {{count}} events |
| `workflow.history.type.plan` | Plan | Plan |
| `workflow.history.type.prompt` | Instrucciones | Instructions |
| `workflow.history.type.command` | Comando | Command |
| `workflow.history.type.skill` | Skill | Skill |
| `workflow.history.type.mcp` | MCP | MCP |
| `workflow.history.type.server` | Servidor | Server |
| `workflow.history.type.commit` | Commit | Commit |
| `workflow.history.type.pr` | PR | PR |
| `workflow.history.type.review` | Revisión | Review |
| `workflow.history.type.state` | Estado | State |
| `workflow.history.partial` | No incluye lo que leyó ni lo que editó: Delegient todavía no lo guarda. | It does not include what it read or edited: Delegient does not store that yet. |
| `workflow.git.branch` | Rama | Branch |
| `workflow.git.from` | sale de | comes from |
| `workflow.git.ahead` | Commits por delante | Commits ahead |
| `workflow.git.behind` | Commits por detrás | Commits behind |
| `workflow.git.uncommitted` | Cambios sin commit | Uncommitted changes |
| `workflow.git.pushUnknown` | Delegient todavía no guarda cuándo subió por última vez. | Delegient does not store when it last pushed yet. |
| `workflow.git.noBranch` | Todavía no tiene rama: no ha arrancado. | It has no branch yet: it has not started. |
| `workflow.git.pr` | Pull request | Pull request |
| `workflow.git.prTo` | hacia {{branch}} | into {{branch}} |
| `workflow.git.noPr` | Todavía no ha abierto el PR. Lo abrirá contra la rama del issue cuando termine. | It has not opened the PR yet. It will open it against the issue branch when done. |
| `workflow.git.commits` | Commits | Commits |
| `workflow.git.noCommits` | Ninguno subido todavía. | None pushed yet. |
| `workflow.pr.state.draft` | Borrador | Draft |
| `workflow.pr.state.open` | Abierto | Open |
| `workflow.pr.state.merged` | Integrado | Merged |
| `workflow.pr.state.closed` | Cerrado | Closed |
| `workflow.time.work` | Trabajo real del agente | Real agent work |
| `workflow.time.total` | Desde que se lanzó | Since it was launched |
| `workflow.time.live` | En vivo | Live |
| `workflow.time.stopped` | Detenido | Stopped |
| `workflow.time.stoppedHint` | Los agentes estaban detenidos. Este tiempo no cuenta. | Agents were stopped. This time does not count. |
| `workflow.time.estimate` | Estimado por el orquestador | Estimated by the orchestrator |
| `workflow.time.noEstimate` | Sin estimar | Not estimated |
| `workflow.time.over` | {{duration}} sobre lo estimado | {{duration}} over the estimate |
| `workflow.time.under` | {{duration}} menos de lo estimado | {{duration}} under the estimate |
| `workflow.time.rework` | Retrabajo | Rework |
| `workflow.time.reworkBody` | {{duration}} corrigiendo lo que pidió el revisor | {{duration}} fixing what the reviewer asked for |
| `workflow.time.overrunAlert` | Lleva {{work}} trabajando: más de lo estimado ({{estimate}}). Conviene mirar si está atascado. | It has been working for {{work}}: more than estimated ({{estimate}}). Worth checking whether it is stuck. |
| `workflow.time.timeline` | Línea de tiempo | Timeline |
| `workflow.time.chartHint` | ⌘/Ctrl + rueda para acercar · arrastra para moverte | ⌘/Ctrl + wheel to zoom · drag to pan |
| `workflow.time.chartLabel` | Línea de tiempo con {{count}} tramos | Timeline with {{count}} segments |
| `workflow.time.whereTitle` | Dónde se fue el tiempo | Where the time went |
| `workflow.time.waitTag` | espera | waiting |
| `workflow.time.log` | Registro de tramos | Segment log |
| `workflow.time.logState` | Estado | State |
| `workflow.time.logStart` | Inicio | Start |
| `workflow.time.logEnd` | Fin | End |
| `workflow.time.logDuration` | Duración | Duration |
| `workflow.time.now` | ahora | now |
| `workflow.time.chartLoading` | Cargando la línea de tiempo… | Loading the timeline… |
| `workflow.time.chartError` | No se pudo cargar la línea de tiempo. | The timeline could not be loaded. |
| `workflow.segment.working` | Trabajando | Working |
| `workflow.segment.fixing` | Corrigiendo | Fixing |
| `workflow.segment.waiting_ci` | Esperando el CI | Waiting for CI |
| `workflow.segment.in_review` | En revisión | In review |
| `workflow.segment.queued` | En cola | Queued |
| `workflow.segment.waiting_deps` | Espera a otros | Waiting for others |
| `workflow.segment.waiting_human` | Espera tu decisión | Waiting for you |
| `workflow.segment.ready_to_integrate` | Listo para integrar | Ready to integrate |
| `workflow.segment.integrated` | Integrado | Integrated |
| `workflow.segment.stopped` | Detenido | Stopped |
| `workflow.usage.cost` | Gasto | Cost |
| `workflow.usage.costReported` | Coste reportado por el proveedor | Cost reported by the provider |
| `workflow.usage.costCalculated` | Coste calculado con los precios del modelo | Cost calculated from model prices |
| `workflow.usage.costNone` | Sin coste disponible | No cost available |
| `workflow.usage.tokens` | Tokens | Tokens |
| `workflow.usage.uncached` | Entrada sin caché | Input without cache |
| `workflow.usage.cacheRead` | Entrada leída de caché | Input read from cache |
| `workflow.usage.cacheWrite` | Escrita en caché | Written to cache |
| `workflow.usage.output` | Salida | Output |
| `workflow.usage.cacheRatio` | {{percent}} % de la entrada salió de la caché (más barato) | {{percent}} % of the input came from the cache (cheaper) |
| `workflow.usage.unavailable` | Todavía no hay consumo: no ha arrancado o su agente no lo reporta. | No usage yet: it has not started or its agent does not report it. |
| `workflow.reviewer.reviews` | Revisa a | Reviews |
| `workflow.reviewer.what` | Qué revisa | What it reviews |
| `workflow.reviewer.whatBody` | El PR del worker contra los criterios del sub-issue y las reglas del proyecto. | The worker's PR against the sub-issue's criteria and the project rules. |
| `workflow.reviewer.rounds` | Rondas | Rounds |
| `workflow.reviewer.noRounds` | Todavía no ha revisado nada: espera al PR del worker. | It has not reviewed anything yet: it waits for the worker's PR. |
| `workflow.reviewer.round` | Ronda {{round}} · commit {{commit}} | Round {{round}} · commit {{commit}} |
| `workflow.reviewer.verdict.approved` | Aprobado | Approved |
| `workflow.reviewer.verdict.changes_requested` | Pidió cambios | Requested changes |
| `workflow.reviewer.verdict.none` | Sin veredicto | No verdict |
| `workflow.reviewer.verdict.running` | Revisando | Reviewing |
| `workflow.reviewer.next` | Qué pasa después | What happens next |
| `workflow.reviewer.next.waiting_pr` | Revisará el PR en cuanto el worker lo abra. | It will review the PR as soon as the worker opens it. |
| `workflow.reviewer.next.reviewing` | Está revisando. Cuando termine, el veredicto aparece aquí. | It is reviewing. When it finishes, the verdict appears here. |
| `workflow.reviewer.next.approved` | Aprobado: el PR puede integrarse en la rama del issue. | Approved: the PR can be integrated into the issue branch. |
| `workflow.reviewer.next.changes_requested` | Pidió cambios: vuelven al worker, que sube correcciones al mismo PR y se revisa otra ronda. | It requested changes: they go back to the worker, who pushes fixes to the same PR and another round follows. |
| `workflow.reviewer.rules` | Reglas del proyecto que comprobó | Project rules it checked |
| `workflow.reviewer.rulesPending` | Las comprobará una por una cuando el worker abra su PR. | It will check them one by one when the worker opens its PR. |
| `workflow.reviewer.rulesDone` | Las comprobó una por una. Si una falla, no aprueba aunque todo lo demás esté bien. | It checked them one by one. If one fails it does not approve, even if everything else is fine. |
| `workflow.reviewer.rulesUnavailable` | Esta revisión es anterior a las reglas del proyecto: no hay una lista que mostrar. | This review predates project rules: there is no list to show. |
| `workflow.reviewer.rule.passed` | Se cumple | Met |
| `workflow.reviewer.rule.failed` | No se cumple | Not met |
| `workflow.reviewer.rule.pending` | Pendiente | Pending |
| `workflow.reviewer.rule.source` | {{source}} · línea {{line}} | {{source}} · line {{line}} |
| `workflow.issue.subIssues` | {{count}} sub-issues | {{count}} sub-issues |
| `workflow.issue.tally` | {{integrated}} integrados · {{working}} trabajando · {{waiting}} en espera | {{integrated}} integrated · {{working}} working · {{waiting}} waiting |
| `workflow.issue.elapsed` | lleva {{duration}} | running for {{duration}} |
| `workflow.issue.summary.status` | Estado del plan | Plan status |
| `workflow.issue.summary.progress` | {{done}} de {{total}} sub-issues integrados | {{done}} of {{total}} sub-issues integrated |
| `workflow.issue.request.title` | Lo que pediste | What you asked |
| `workflow.issue.request.later` | mensaje posterior | later message |
| `workflow.issue.request.empty` | No se encontró lo que pediste en el historial de esta sesión. | What you asked was not found in this session's history. |
| `workflow.issue.added.title` | Lo que Delegient le añadió antes de enviárselo | What Delegient added before sending it |
| `workflow.issue.added.body` | Las reglas del orquestador, las del proyecto, los ajustes y el contexto del repositorio se componen al lanzarlo. Delegient todavía no guarda ese texto con la sesión. | The orchestrator rules, project rules, settings and repository context are composed at launch. Delegient does not store that text with the session yet. |
| `workflow.issue.workers.title` | Sub-issues y sus workers | Sub-issues and their workers |
| `workflow.issue.workers.queued` | en cola | queued |
| `workflow.issue.time.real` | Tiempo real del issue | Real issue time |
| `workflow.issue.time.since` | desde que se planificó a las {{time}} | since it was planned at {{time}} |
| `workflow.issue.time.agents` | Trabajo de agentes sumado | Summed agent work |
| `workflow.issue.time.workingNow` | {{count}} trabajando ahora | {{count}} working now |
| `workflow.issue.time.estimate` | Trabajo estimado por el orquestador | Work estimated by the orchestrator |
| `workflow.issue.time.parallel` | En paralelo: los agentes llevan {{factor}}× el trabajo del tiempo transcurrido | In parallel: agents are doing {{factor}}× the work of the elapsed time |
| `workflow.issue.time.waits` | {{duration}} sumados en esperas (CI, revisión, cola) | {{duration}} summed in waits (CI, review, queue) |
| `workflow.issue.time.timeline` | Línea de tiempo del issue · una fila por worker | Issue timeline · one row per worker |
| `workflow.issue.time.perWorker` | Por worker | Per worker |
| `workflow.issue.time.colWorker` | Worker | Worker |
| `workflow.issue.time.colWork` | Trabajo | Work |
| `workflow.issue.time.colWaits` | Esperas | Waits |
| `workflow.issue.time.colEstimate` | Estimado | Estimated |
| `workflow.issue.time.total` | Total del issue | Issue total |
| `workflow.finalPr.heading` | PR final hacia {{branch}} | Final PR into {{branch}} |
| `workflow.finalPr.notOpened` | Todavía no se ha abierto: el orquestador lo abre en borrador al crear el plan. | It has not been opened yet: the orchestrator opens it as a draft when it creates the plan. |
| `workflow.finalPr.gate.title` | ¿Se puede integrar en {{branch}}? | Can it be integrated into {{branch}}? |
| `workflow.finalPr.gate.notYet` | Faltan {{count}} sub-issues por integrar en la rama del issue. Cuando estén todos, el orquestador lo pasa a listo y te avisa. | {{count}} sub-issues are still to integrate into the issue branch. When all are in, the orchestrator marks it ready and tells you. |
| `workflow.finalPr.gate.ready` | Está todo integrado y los checks pasan. Solo falta tu revisión. | Everything is integrated and checks pass. Only your review is left. |
| `workflow.finalPr.cond.subIssues` | Sub-issues integrados · {{done}} de {{total}} | Sub-issues integrated · {{done}} of {{total}} |
| `workflow.finalPr.cond.ci` | Pruebas automáticas con todas las piezas juntas | Automatic tests with all the pieces together |
| `workflow.finalPr.cond.conflicts` | Sin conflictos con {{branch}} | No conflicts with {{branch}} |
| `workflow.finalPr.cond.upToDate` | Al día con {{branch}} | Up to date with {{branch}} |
| `workflow.finalPr.cond.upToDateUnknown` | Delegient todavía no sabe si {{branch}} ha cambiado. | Delegient does not know yet whether {{branch}} has changed. |
| `workflow.finalPr.cond.yourReview` | Tu revisión | Your review |
| `workflow.finalPr.ciWhatTitle` | Qué pruebas corren con todo junto | What tests run with everything together |
| `workflow.finalPr.ciWhatBody` | Las mismas que en cada sub-PR, pero sobre la rama del issue con todas las piezas integradas. Detectan lo que falla al juntar partes que por separado pasaban. | The same as on each sub-PR, but on the issue branch with every piece integrated. They catch what breaks when parts that passed alone are put together. |
| `workflow.finalPr.missing.title` | Qué falta para integrar en {{branch}} | What is missing to integrate into {{branch}} |
| `workflow.finalPr.missing.progress` | {{done}} de {{total}} sub-issues listos | {{done}} of {{total}} sub-issues ready |
| `workflow.finalPr.missing.sync` | Sincronizar con {{branch}} y pasar el PR a listo | Sync with {{branch}} and mark the PR ready |
| `workflow.finalPr.missing.syncBy` | Lo hace el orquestador cuando estén todos | The orchestrator does it when all are in |
| `workflow.finalPr.missing.you` | Tu revisión e integración | Your review and integration |
| `workflow.finalPr.missing.youBy` | Lo integras tú; el orquestador nunca integra en {{branch}} | You integrate it; the orchestrator never integrates into {{branch}} |
| `workflow.finalPr.accumulated` | Cambios acumulados | Accumulated changes |
| `workflow.finalPr.accumulatedUnknown` | Delegient todavía no calcula los cambios acumulados del PR final. | Delegient does not compute the final PR's accumulated changes yet. |
| `workflow.finalPr.refs` | Hace referencia a | References |
| `workflow.finalPr.steps.title` | Al pasar a listo | When it is marked ready |
| `workflow.finalPr.steps.1` | El orquestador trae lo último de {{branch}} a la rama del issue (merge, nunca rebase). | The orchestrator brings the latest {{branch}} into the issue branch (merge, never rebase). |
| `workflow.finalPr.steps.2` | Vuelve a correr las pruebas automáticas con todo junto. | It runs the automatic tests again with everything together. |
| `workflow.finalPr.steps.3` | Lo pasa de borrador a listo y te avisa. | It moves it from draft to ready and tells you. |
| `workflow.finalPr.steps.4` | Lo revisas e integras tú. El orquestador nunca integra en {{branch}}. | You review and integrate it. The orchestrator never integrates into {{branch}}. |
| `workflow.sync.what` | Qué es | What it is |
| `workflow.sync.whatBody` | Traer lo último de {{branch}} a la rama del issue antes de pasar el PR final a listo. | Bringing the latest {{branch}} into the issue branch before the final PR is marked ready. |
| `workflow.sync.when` | Cuándo se hace | When it happens |
| `workflow.sync.whenBody` | Cuando todos los sub-issues están integrados. Si {{branch}} no ha cambiado, no hace falta. | When every sub-issue is integrated. If {{branch}} has not changed, it is not needed. |
| `workflow.sync.how` | Cómo se hace | How it is done |
| `workflow.sync.howBody` | Con un merge, nunca con rebase, a través del daemon. Después se vuelven a correr las pruebas. | With a merge, never a rebase, through the daemon. The tests then run again. |
| `workflow.sync.stateNotNeeded` | No hace falta todavía | Not needed yet |
| `workflow.sync.stateRunning` | Sincronizando ahora | Syncing now |
| `workflow.end.heading` | Integrado en {{branch}} | Integrated into {{branch}} |
| `workflow.end.finalLabel` | Final del flujo | End of the flow |
| `workflow.end.pending` | Lo integras tú cuando el PR final esté listo. | You integrate it when the final PR is ready. |
| `workflow.end.done` | Integrado {{time}}. | Integrated {{time}}. |
| `workflow.end.whatHappens` | Qué pasa al integrarlo | What happens when it is integrated |
| `workflow.end.closes` | GitHub cierra {{list}} | GitHub closes {{list}} |
| `workflow.end.dot` | Este punto se pone morado y el issue queda terminado | This dot turns purple and the issue is finished |
| `workflow.end.archive` | Se archivan las sesiones de los workers y se limpian sus worktrees | The workers' sessions are archived and their worktrees cleaned up |
| `workflow.end.seeFinalPr` | Lo que falta está en el PR final {{number}}. | What is left is in final PR {{number}}. |

Notes: plurals use i18next `_one`/`_other` suffixes in the locales that need them (the `fileCount`, `comments`, `uses`, `history.count` rows above show the one/other pair; ru adds `_few`/`_many`). The existing keys from #33 (`workflow.detail.*`, `workflow.final.title`, `workflow.sync.title`, `workflow.end.*`, `workflow.reviewer.title`) stay untouched; `workflow.end.done` / `workflow.end.pending` already exist from #33: reuse them for the node title and name the new panel strings with the keys above (resolve any key collision in Task 20 by suffixing the panel key, e.g. `workflow.end.panel.done`).

---

# MILESTONES

Each milestone ends in a **CHECKPOINT**: run the real desktop app (`.agents/skills/delegient-desktop-dev/SKILL.md`: `npm run dev:warm`, then `DELEGIENT_DATA_DIR=/tmp/delegient-lab-data ./node_modules/.bin/electron-forge start`), open any orchestrator session, run `localStorage.setItem("delegient.dev.workflowDemo", "midflight"); location.reload()` in the renderer DevTools, open the Workflow tab and click the listed cards. Stop and show the person; do not start the next milestone without their go-ahead. Take the before/after screenshots for the PR here (light and dark).

| Milestone | Visible result |
|---|---|
| P1 | Click a worker: panel opens with header, the 8-icon tab bar (tooltips, chosen name), and a complete **Resumen** |
| P2 | **Cambios** (commit picker, file list, one file's diff with reviewer comments, «Abrir en» menu with real app icons) and **Git** |
| P3 | **Instrucciones**, **Actividad** (now / tools / commands with what each does) and **Historial** |
| P4 | **Tiempo** (live clock, ECharts Gantt, «Detenido» gap, where the time went, segment log) and **Consumo** |
| P5 | **Reviewer** panel (rounds, verdict, rules one by one), **Issue** panel (4 tabs, exact prompt), **PR final**, **Sync**, **End** |
| P6 | Mobile sheet, keyboard pass, light/dark audit, docs, full verification, PR |

---

## P1 - Panel shell, worker tab bar, Resumen

### Task 1: DESIGN.md exception and Segmented capacity check

**Files:**
- Modify: `DESIGN.md` (section «Segmented control and tabs», new subsection «Paneles del flujo de trabajo», decisions log)
- Test: `frontend/src/renderer/components/ui/segmented/segmented.eight.test.tsx` (new)

**Interfaces:** consumes the existing `Segmented` API (read `components/ui/segmented/segmented.tsx` and `constants.ts` first; do not change them unless a hard cap on option count exists).

- [ ] **Step 1: Write the failing test** `segmented.eight.test.tsx`: render `Segmented display="reveal"` with 8 icon items inside a 480 px wrapper; expect 8 `role="tab"` elements, each with an accessible name, the selected one exposes its label text, arrow keys move the selection (Left/Right/Home/End), and every tab trigger is wrapped in a Tooltip whose content equals its name. Add a second case in a 300 px wrapper expecting icon-only mode (no visible label) while names stay on `aria-label` + tooltip.
- [ ] **Step 2: Run** `cd frontend && npx vitest run --config vite.renderer.config.ts src/renderer/components/ui/segmented/segmented.eight.test.tsx` -> expected FAIL if the narrow fallback does not exist yet; if it passes as-is, keep the test as a regression guard and skip to Step 4.
- [ ] **Step 3: Implement** only what the test needs, smallest change, in `get-reveal-widths.ts`/`segmented.tsx` (icon-only fallback when the reveal label does not fit). Run the full `segmented` folder tests.
- [ ] **Step 4: Edit DESIGN.md.** In «Segmented control and tabs» add: «Excepción aprobada (2026-12-09): el panel lateral de un worker del mapa de flujo de trabajo mantiene 8 pestañas (Resumen, Cambios, Instrucciones, Actividad, Historial, Git, Tiempo, Consumo) en modo icono con tooltip y el nombre de la elegida; si no cabe, solo iconos. Es la única excepción al límite de 2 a 5 opciones; el panel del issue (4 pestañas) y los subselectores (2) lo cumplen.» Add the row to the decisions log (date 2026-12-09, decision, rationale: the tabs are peers of one object and each is a distinct, frequently used view; merging them would hide Cambios/Tiempo behind a menu). In the reference map row «Mapa de flujo de trabajo» append `components/workflow/panel/*`.
- [ ] **Step 5: Run** the segmented tests again + `npx vitest run --config vite.renderer.config.ts src/renderer/components/ui` -> PASS.
- [ ] **Step 6: Commit** `git commit -m "docs: document the eight-tab worker panel exception in DESIGN"` (code + docs together: `feat: let Segmented fall back to icons when labels do not fit` if code changed, as a separate commit first).

### Task 2: Panel model, query seam, panel fixture

**Files:**
- Create: `lib/workflow-panel-model.ts`, `lib/workflow-panel-queries.ts`, `hooks/useWorkflowPanelData.ts`, `dev/workflow-demo-panels.ts` (+ tests for each)
- Modify: `lib/workflow-presentation.ts`, `dev/workflow-demo-fixture.ts`

**Interfaces:**
```ts
// lib/workflow-panel-model.ts
export type PlanNode = WorkflowPlan["nodes"][number];
export type Segment = components["schemas"]["WorkflowSegment"];
export function unblockedBy(plan: WorkflowPlan, nodeId: string): PlanNode[];            // nodes whose dependsOn includes nodeId
export type GateCondition = { id: "ci" | "review" | "conflicts" | "checksRan"; ok: boolean | null };
export function integrationGate(node: PlanNode): { verdict: "yes" | "notYet" | "no" | "noPr"; conditions: GateCondition[]; missing: GateCondition["id"][] };
export function segmentLabelKey(state: string): `workflow.segment.${string}`;  // unknown -> workflow.segment.working fallback is NOT allowed: unknown returns the raw state key
export type SegmentTone = "working" | "fixing" | "waitingCi" | "inReview" | "ready" | "integrated" | "needsYou" | "muted" | "stopped";
export function segmentTone(state: string): SegmentTone;
export function isCountedState(state: string): boolean;                                // false for "stopped"
export function isWorkState(state: string): boolean;                                   // working | fixing
/** Seconds to add to a server snapshot taken at `serverNow` for the node's open segment. */
export function countedDelta(segments: Segment[], nodeId: string, serverNowMs: number, nowMs: number): { work: number; elapsed: number; stopped: boolean };
export function firstChangedLine(patch: string): number | null;                        // first '+'/'-' row's new-file line (old-file line for pure deletions); null for deleted files
export type ToolGroups = { skills: SkillUse[]; mcps: McpUse[]; commands: ToolCallResponse[] };
export function groupToolCalls(calls: ToolCallResponse[]): ToolGroups;                 // mcps grouped by mcpServer with counts and call list
export type HistoryEvent = { id: string; at: string; type: HistoryType; title: string; detail?: string; tone: SegmentTone | "neutral" };
export function buildHistoryEvents(input: HistorySources): HistoryEvent[];             // merged, stable sort by at then id, no dupes
export function describeCommand(command: string): { key: string; values?: Record<string, string> } | null;
```
```ts
// lib/workflow-panel-queries.ts  (the ONLY file with the DEV gate for panels)
export const workflowPanelKeys: {
  toolCalls(sessionId: string): readonly unknown[]; servers(id: string): ...; history(id: string): ...;
  skills(id: string): ...; session(id: string): ...; workspaceHistory(id: string): ...; scm(id: string): ...;
  diff(id: string, key: string): ...;
};
export async function fetchWorkflowTime(planId: string): Promise<WorkflowTime>;
export async function fetchToolCalls(sessionId: string, kind?: "command" | "skill" | "mcp"): Promise<ToolCallResponse[]>;
export async function fetchSessionServers(sessionId: string): Promise<SessionServerResponse[]>;
export async function fetchSessionHistory(sessionId: string): Promise<SessionHistoryTurn[]>;
async function demoPanels(): Promise<typeof import("../dev/workflow-demo-panels") | null>; // contains the literal `import.meta.env.DEV && IS_DEV`
```
```ts
// hooks/useWorkflowPanelData.ts  (every hook takes `enabled` = tab visible)
export function useWorkflowTime(planId: string | undefined, enabled: boolean): UseQueryResult<WorkflowTime>;
export function useWorkerToolCalls(sessionId: string | null, enabled: boolean): UseQueryResult<ToolCallResponse[]>;
export function useWorkerServers(sessionId: string | null, enabled: boolean): UseQueryResult<SessionServerResponse[]>;
export function useWorkerHistory(sessionId: string | null, enabled: boolean): UseQueryResult<SessionHistoryTurn[]>;
export function useSessionSkills(sessionId: string | null, enabled: boolean): UseQueryResult<ConversationSkillResponse[]>;
export function useSessionView(sessionId: string | null, enabled: boolean): UseQueryResult<{ harness?: string; model?: string; effort?: string }>;
```
```ts
// dev/workflow-demo-panels.ts (DEV only; typed against schema; exports a marker for the prod-purity test)
export const WORKFLOW_DEMO_PANELS_MARKER = "__workflow_demo_panels__";
export function demoTime(scenario, planId, now): WorkflowTime;                 // includes one "stopped" segment on #42 and an open "working" one
export function demoToolCalls(scenario, sessionId, now): ToolCallResponse[];   // commands (ok, failed, running, server), 2 skills, MCP uses on 2 servers
export function demoServers(...): SessionServerResponse[]; export function demoHistory(...): SessionHistoryTurn[];
export function demoWorkspaceHistory(...): WorkspaceHistoryResponse; export function demoPatch(sessionId, scope, path): string;
export function demoScm(...): SessionPRSummary;                                 // CI checks, commits, threads with a reviewer comment on a real diff line
export function demoSkills(): ConversationSkillResponse[]; export function demoSession(sessionId): { harness; model; effort };
```
Fixture rules: `midflight` ids are `worker-41` (integrated: full history), `worker-42` (working, a `stopped` segment, an open server), `worker-43` (fixing: failing rule check, threads with comments, `overrun: true`, estimate set), `worker-44` not started (every tab shows its honest empty state). `created` gives every tab's empty state. `done` has the end point integrated. Times are relative to `Date.now()` so clocks tick.

- [ ] **Step 1: Write failing tests.** `workflow-panel-model.test.ts`: `integrationGate` table (`pr:null` -> `noPr`; all true -> `yes`; `checksRan:false` -> `notYet` with `missing:["checksRan"]`; `approved:false` -> `notYet`; `noConflicts:false` -> `no`); `unblockedBy` returns only direct dependants; `countedDelta` open `working` segment -> `work = elapsed = now - serverNow`; open `in_review` -> `work 0, elapsed > 0`; open `stopped` -> `{0, 0, stopped:true}`; closed segments add nothing; `firstChangedLine` for added file (line 1), modified hunk (`@@ -12,9 +12,19 @@` with 2 context lines -> 14), pure deletion (old line), empty patch -> null; `groupToolCalls` counts per `mcpServer`; `buildHistoryEvents` merges 5 sources sorted and deduped; `describeCommand("go test ./internal/auth/...")` -> goTest, `("npm run frontend:typecheck")` -> typecheck, `("npm run dev:web")` -> devServer, `("npm run lint")` -> npmScript with `{script:"lint"}`, `("rm -rf x")` -> null. `workflow-panel-queries.test.ts`: with `localStorage` scenario unset, fetchers call `apiClient`; with it set (DEV), they return fixture data (mock `import.meta.env.DEV`). `workflow-demo-panels.test.ts`: every fixture value satisfies the schema types at compile time (typecheck) and the `stopped` segment exists, ids are unique.
- [ ] **Step 2: Run** `npx vitest run --config vite.renderer.config.ts src/renderer/lib/workflow-panel src/renderer/dev` -> FAIL (modules missing).
- [ ] **Step 3: Implement** the signatures above. `countedDelta` is the only time arithmetic on the client; it never sums stopped time. Extend `workflow-presentation.ts` with `segmentTone` colour-token mapping (CSS var names, no hex).
- [ ] **Step 4: Run** the same command + `npm run frontend:typecheck` -> PASS.
- [ ] **Step 5: Commit** `git commit -m "feat: add workflow panel data seam and demo fixture"`.

### Task 3: Panel frame, router, worker tab bar, widths

**Files:**
- Create: `components/workflow/panel/{PanelFrame,PanelSection,PanelDisclosure,PanelEmpty,ChecklistRow,StateChip,CopyButton,WorkerPanel,WorkerTabs,worker-tabs}.tsx|ts` (+ tests)
- Modify: `WorkflowDetailPanel.tsx`, `WorkflowTab.tsx`, i18n files (tab keys, `workflow.panel.*`)

**Interfaces:**
```ts
// worker-tabs.ts
export const WORKER_TABS = ["summary","changes","instructions","activity","history","git","time","usage"] as const;
export type WorkerTab = (typeof WORKER_TABS)[number];
export const WIDE_TABS: ReadonlySet<WorkerTab> = new Set(["changes","time"]);
export const workerTabIcon: Record<WorkerTab, AppIcon>; // Lucide via @/components/app-icons: AlignLeft, FilePlus2, MessageSquareText, Activity, History, GitBranch, Clock, Coins (verify each exists in app-icons; add the missing ones there, not inline)
// PanelFrame.tsx
export type PanelWidth = "default" | "wide";
export function PanelFrame(props: { title: ReactNode; eyebrow?: ReactNode; chips?: ReactNode; meta?: ReactNode; tabs?: ReactNode; width: PanelWidth; layout: "beside" | "below" | "sheet"; onClose: () => void; children: ReactNode }): JSX.Element;
// WorkerPanel.tsx
export function WorkerPanel(props: { plan: WorkflowPlan; node: PlanNode; onClose: () => void; onSelect: (s: WorkflowSelection) => void; onWidth: (w: PanelWidth) => void }): JSX.Element;
// WorkerTabs.tsx
export function WorkerTabs(props: { value: WorkerTab; onValueChange: (t: WorkerTab) => void }): JSX.Element; // Segmented display="reveal", aria-label t("workflow.tab.listLabel.worker")
```
- `WorkflowDetailPanel` keeps its exported props and `useSelectedNodeTitle`; its body routes by `selection.nodeId` using `mapId` from `lib/workflow-graph`: worker -> `WorkerPanel`, reviewer -> `ReviewerPanel` (P5; until then the #33 placeholder body), issue -> `IssuePanel` (P5), final/sync/end -> P5 panels; unknown -> `null` (the tab already drops the selection).
- `WorkflowTab` computes `PanelWidth` from the panel's `onWidth` callback and the pane width: `beside` => `w-[min(480px,45%)]` (`wide`: `w-[min(760px,65%)]`), `below` => `h-[60%]`, `sheet` (<700 px) => `absolute inset-2 z-20` with a Back `Button` (Task 21 completes mobile; here only the type and CSS hooks exist).
- Tab state: `WorkerPanel` holds `useState<WorkerTab>("summary")` keyed by `node.id` (`key={node.id}` on the panel so it resets per node and survives refetches). `PanelFrame` renders the `CloseButton` with Tooltip (existing keys).
- No entrance animation: no `animate-*`, no transition on mount.

- [ ] **Step 1: Write failing tests.** `WorkerTabs.test.tsx`: 8 tabs, names via tooltip on focus/hover, `aria-selected`, arrow keys, `onValueChange`. `WorkerPanel.test.tsx`: header shows `#41 title`, the state chip, «Worker · claude-code · razonamiento medium» and «Revisor · codex · Aprobado»; switching to Cambios calls `onWidth("wide")`, back to Resumen calls `onWidth("default")`; remounting with a new `node` resets to Resumen; a plan refetch with the same node keeps the tab. `WorkflowDetailPanel.test.tsx` (extend #33's): worker selection renders `WorkerPanel`; `Escape` still closes (WorkflowTab test).
- [ ] **Step 2: Run** `npx vitest run --config vite.renderer.config.ts src/renderer/components/workflow` -> FAIL.
- [ ] **Step 3: Implement** the components with shared primitives only (`Button`, `Pressable`, `Tooltip`, `Segmented`). Sections are `--group` toned blocks separated by hairline dividers (no outlines). Add `workflow.panel.*` and `workflow.tab.*` keys to the 10 locales.
- [ ] **Step 4: Run** the workflow folder tests + `src/renderer/i18n` -> PASS.
- [ ] **Step 5: Commit** `git commit -m "feat: add the workflow worker panel shell and tab bar"`.

### Task 4: Worker Resumen tab

**Files:** Create `panel/WorkerSummaryTab.tsx` (+ test); modify i18n (`workflow.gate.*`, `workflow.ci.*`, `workflow.summary.*`).

**Interfaces:**
```ts
export function WorkerSummaryTab(props: { plan: WorkflowPlan; node: PlanNode; onSelect: (s: WorkflowSelection) => void }): JSX.Element;
// uses: integrationGate(node), useSessionScmSummary(node.workerSessionId) for CI checks, useWorkerHistory for «Lo que se le pidió», unblockedBy(plan, node.id)
```
Rendering: (1) gate block «¿Se puede integrar en la rama del issue?» with the one-sentence answer and the 3 conditions as `ChecklistRow` (ok / not yet / failing icon + text; never colour alone) and, below, a `PanelDisclosure` «Qué comprobó el CI» (explanation sentence, then each check name + status + link). (2) «Qué va a hacer»: first user request of the worker conversation as «Lo que se le pidió» when present; else `PanelEmpty` (gap G1) with an «Abrir el sub-issue en GitHub» link. (3) «Qué debe cumplir»: `PanelEmpty` with `workflow.summary.mustMeetEmpty` and the sub-issue link (gap G1). (4) «Orden con los demás workers»: chips (the #33 dependency chip style) for waited-for / unblocks; each chip calls `onSelect({ nodeId: mapId.worker(id) })`.

- [ ] **Step 1: Write failing tests**: gate for each fixture state (`integrated` shows the «Integrado» answer, `fixing` shows «Todavía no» with the missing conditions named, `waiting_deps` with `pr:null` shows `noPr`); CI disclosure lists checks from a mocked scm summary and the empty sentence when none; dependency chips call `onSelect`; the «Qué debe cumplir» empty state is shown and no fabricated criteria; node `#44` (not started) renders every block without errors.
- [ ] **Step 2: Run** `npx vitest run --config vite.renderer.config.ts src/renderer/components/workflow/panel/WorkerSummaryTab.test.tsx` -> FAIL.
- [ ] **Step 3: Implement.** Hooks enabled only while the tab is mounted.
- [ ] **Step 4: Run** the panel folder + i18n tests -> PASS.
- [ ] **Step 5: Commit** `git commit -m "feat: add the worker summary tab to the workflow panel"`.

**CHECKPOINT P1** (show the person, light and dark): click #41 (integrated), #42 (working), #43 (fixing: shows what is missing), #44 (not started: empty states). Check: the 8 icons fit, tooltips on hover/focus, the chosen name shown, panel width 480, close with Esc returns focus to the card. Ask them to confirm the panel width and the tab bar density before P2.

---

## P2 - Cambios and Git

### Task 5: Workspace data hooks, commit picker and file list

**Files:** Create `panel/{WorkerChangesTab,CommitPicker,ChangedFileList}.tsx`, `hooks/useWorkerWorkspace.ts` (+ tests); modify `lib/workflow-panel-queries.ts` (workspace history/files/diff fetchers with the demo gate), i18n (`workflow.changes.*`, `workflow.pr.state.*`).

**Interfaces:**
```ts
export type ChangesSelection = { kind: "all" } | { kind: "uncommitted" } | { kind: "commit"; sha: string };
export function useWorkerChanges(sessionId: string | null, prNumber: number | null, enabled: boolean): {
  history: WorkspaceHistoryResponse | undefined; isLoading: boolean; isError: boolean; unavailable: boolean;
  filesFor(sel: ChangesSelection): WorkspaceFileSummary[];
};
export function CommitPicker(props: { commits: WorkspaceCommitSummary[]; hasUncommitted: { files: number; additions: number; deletions: number } | null; value: ChangesSelection; onChange: (s: ChangesSelection) => void; totals: { files: number; additions: number; deletions: number } }): JSX.Element; // DropdownMenu radio items, same chrome as ReviewChangesMenu
export function ChangedFileList(props: { files: WorkspaceFileSummary[]; selectedPath: string | null; onSelect: (path: string) => void; commentCounts: Record<string, number> }): JSX.Element; // listbox: ArrowUp/Down/Home/End, Enter selects
```
Sources: commits and per-commit files from `workspace/history` (`commits[].files`), «Sin commit» from the workspace files response (`sections.uncommitted`-style; read `useSessionWorkspaceFiles` for the exact section names and reuse its parsing helpers, do not re-derive), PR variant from `listSessionPRFiles` when the worktree is gone. A selection whose file is no longer in the list resets to the first file with a reviewer comment, else the first file. Row: status word (Creado/Modificado/Borrado/Renombrado, never colour-only), mono path (truncate middle, tooltip with the full path), «N comentarios», `+a −d` with tabular figures.

- [ ] **Step 1: Write failing tests** (mock the fetchers): picker lists «Todos los cambios · N commits», each commit (short sha mono + subject), and «Sin commit» only when there is uncommitted work; choosing a commit filters files; the commit's «Ver el commit en GitHub» link uses `SessionPRSummary` repo + sha; file list keyboard navigation; stale selection reset; worktree missing -> `workflow.changes.noWorkspace`; zero files -> `workflow.changes.empty`.
- [ ] **Step 2: Run** `npx vitest run --config vite.renderer.config.ts src/renderer/components/workflow/panel/WorkerChangesTab` -> FAIL.
- [ ] **Step 3: Implement.** The tab asks `onWidth("wide")` through `WorkerPanel` (already wired in Task 3).
- [ ] **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add commit picker and changed files to the workflow panel"`.

### Task 6: One file's diff with reviewer comments

**Files:** Create `panel/FileDiffPane.tsx` (+ test); extend `hooks/useWorkerWorkspace.ts` with `useWorkerFileDiff`.

**Interfaces:**
```ts
export function useWorkerFileDiff(args: { sessionId: string | null; prNumber: number | null; selection: ChangesSelection; path: string | null; enabled: boolean }): UseQueryResult<{ patch: string; deferred: WorkspaceDiffDeferredResponse | null; error: string | null }>;
// POST /sessions/{id}/workspace/diffs  { paths:[path], scope, commitSha | commitShas | prNumber, contextLines: 3, ignoreWhitespace:false }  -- exactly one path per request
export type LineComment = { path: string; line: number; author: string; body: string; resolved: boolean; isBot: boolean };
export function threadsToLineComments(threads: SessionPRThread[] | undefined, reviewerAgent: string): LineComment[];
export function FileDiffPane(props: { file: WorkspaceFileSummary; patch: string; comments: LineComment[]; reviewerAgent: string; headerAction: ReactNode }): JSX.Element;
```
Rendering reuses `AoDiffFile` (Pierre) in a read-only mode: read `components/diffs/AoDiffFile.tsx` and `WorkspaceDiffView.tsx` first and choose the narrowest existing entry point that accepts a patch plus line annotations (`annotation`/`FileAnnotationModel` is the composer model: pass a no-op/read-only model, do NOT enable composing comments). Reviewer comments render under the exact line as a flat row on the `--piece` tone: «Revisor · {agent}», the text, «Sin resolver/Resuelto», no outline. Deferred/oversized/binary -> `workflow.changes.deferred`. Only the selected file's patch is requested and parsed.

- [ ] **Step 1: Write failing tests**: one request per selected file (spy fetcher; changing the file refetches, changing nothing does not); a thread on `session_store.go:25` renders under line 25 and a thread on a line outside the patch renders in an «other comments» row at the top (never dropped); deferred reason renders the message; `threadsToLineComments` ignores threads without `path`/`line`.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS.
- [ ] **Step 5: Commit** `git commit -m "feat: show one file diff with reviewer comments in the workflow panel"`.

### Task 7: «Abrir en» menu and open-at-line

**Files:**
- Create: `panel/OpenInMenu.tsx` (+ test)
- Modify: `shared/editor-handoff.ts`, `preload.ts`, `frontend/src/main/` editor-handoff handler (locate: `grep -rn "editorHandoff:open" frontend/src/main`), `hooks/useEditorHandoff.ts` (`useOpenSessionTarget` input), the matching main/preload tests; i18n (`workflow.open.*`)

**Interfaces:**
```ts
// shared/editor-handoff.ts
export type OpenSessionTargetInput = { sessionId: string; targetId?: OpenTargetId; /** worktree-relative, forward slashes */ path?: string; /** 1-based */ line?: number };
// main: when `path` is set, resolve it against the session worktree, REJECT absolute paths and any `..` escape (realpath inside the worktree), then launch the editor with its goto flag:
//   vscode/vscode-insiders/vscodium/cursor/windsurf/trae/kiro/positron: `-g <abs>:<line>`; zed: `<abs>:<line>`; sublime: `<abs>:<line>`; JetBrains family: `--line <n> <abs>`; neovim/others without a flag: open the file without a line.
//   file-manager: reveal the file; terminal: open in the file's folder (existing behaviour for the worktree otherwise unchanged).
// renderer
export function OpenInMenu(props: { sessionId: string; projectId: string; path: string; line: number | null; deleted: boolean }): JSX.Element;
```
`OpenInMenu` copies the `TopbarOpenEditorButton` structure (main button with the preferred editor's `OpenTargetIcon`, chevron button with «Más opciones para abrir», `DropdownMenu` listing Finder, Terminal, the installed editors with their real app icons from `useEditorHandoffState().targets` (`iconDataUrl`/`OpenTargetIcon`, not hand-drawn marks), and «Copiar ruta»). Differences: it carries `path`/`line`; the main button's tooltip says «Abrir en la línea {n} en {editor}» (or «Abrir en {editor}» when `line` is null); it is **disabled with the reason as its tooltip for a deleted file**; ⌘O is NOT rebound here (the topbar owns it).

- [ ] **Step 1: Write failing tests.** main: `resolveOpenPath("/wt", "backend/a.go")` -> `/wt/backend/a.go`; `"../x"`, `"/etc/passwd"`, a symlink escaping the worktree -> rejected; per-editor argv builder table (`cursor -g /wt/a.go:14`, `zed /wt/a.go:14`, JetBrains `--line 14`, neovim without line). renderer: main button calls `open.mutateAsync({ sessionId, projectId, targetId, path, line })`; deleted file disables both buttons with the deleted tooltip; menu rows show the target icons; «Copiar ruta» copies the file path (relative) with the existing toast.
- [ ] **Step 2: Run** the new tests (main tests run with the renderer config only if the repo already does; otherwise the main test config the repo uses: check `frontend/package.json` scripts) -> FAIL.
- [ ] **Step 3: Implement.** If `GET /sessions/{id}/workspace/resolve` is needed because main cannot resolve the worktree path alone, stop and flag G5: ship the dropdown without line support behind the tooltip «Abre el archivo (sin línea)» and open the follow-up; never write a daemon change here.
- [ ] **Step 4: Run** -> PASS. **Step 5: Commit** `feat: open a changed file at its first changed line` (main/shared) then `feat: add the open-in menu to the workflow diff`.

### Task 8: Git tab

**Files:** Create `panel/WorkerGitTab.tsx` (+ test); i18n `workflow.git.*`.

**Interfaces:** `export function WorkerGitTab(props: { plan: WorkflowPlan; node: PlanNode }): JSX.Element;` Uses `useWorkerChanges` (ahead/behind, uncommitted count), `useSessionScmSummary(node.workerSessionId)` (PR, CI, review, mergeability, commits), node `branch`/`pr`. Layout: «Rama» definition list (mono branch, «sale de» mono `plan.issue.branch`, ahead, behind, uncommitted); a single muted line `workflow.git.pushUnknown` when pushes are unknown (G7); «Pull request» (number mono, state chip, «hacia {branch}», GitHub link `Button variant="link"` with external icon + tooltip; CI / review / conflicts as `ChecklistRow`s and the one-sentence «se integra / no se integra»); «Commits · N» rows (mono sha link to GitHub, headline, time). Node without branch -> `workflow.git.noBranch`; no PR -> `workflow.git.noPr`.

- [ ] **Step 1: Write failing tests** for #41 (PR merged, commits), #43 (PR open, changes requested -> review row failing), #44 (no branch), no PR with commits ahead.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add the git tab to the workflow worker panel"`.

**CHECKPOINT P2:** on #43 open Cambios: pick «Todos los cambios», a single commit, «Sin commit»; click files; the diff of only that file shows with the reviewer comment on its line; «Abrir» opens the editor at the line (real editor on the dev machine), the dropdown shows Finder/Terminal/editors with real icons, disabled on a deleted file; Git tab. Panel widens to 760 on Cambios. Light/dark.

---

## P3 - Instrucciones, Actividad, Historial

### Task 9: Instrucciones tab

**Files:** Create `panel/WorkerInstructionsTab.tsx` (+ test); i18n `workflow.instructions.*`.

**Interfaces:**
```ts
export function WorkerInstructionsTab(props: { node: PlanNode }): JSX.Element;
// useWorkerHistory(node.workerSessionId): turns[0].userRequest = initial instructions; turns[1..] = later corrections (time = turn.at)
export function splitInstructionTurns(turns: SessionHistoryTurn[]): { initial: SessionHistoryTurn | null; followUps: SessionHistoryTurn[] };
```
Layout: sender line «Orquestador → Worker · {time}» (the sender is stated only as «Instrucciones» when the origin is unknown: use `workflow.history.type.prompt`, do not claim «Orquestador»), the initial text rendered with the app's markdown component (read-only), the line `workflow.instructions.notStoredCard`, «Correcciones posteriores» as message blocks with time, and a `PanelDisclosure` «Texto exacto que recibió» with `CopyButton`. Not started -> `workflow.instructions.notStarted`.

- [ ] **Step 1: Write failing tests**: initial + 2 follow-ups ordering and times; copy button copies the exact initial text; not-started node; no sender claim.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add the instructions tab to the workflow worker panel"`.

### Task 10: Actividad tab (now, tools, commands)

**Files:** Create `panel/{WorkerActivityTab,CommandRow,ToolsList}.tsx` (+ tests); i18n `workflow.activity.*`.

**Interfaces:**
```ts
export function WorkerActivityTab(props: { node: PlanNode }): JSX.Element; // inner Segmented (2 options, display="full"): tools | commands
export function CommandRow(props: { call: ToolCallResponse; whatKey?: { key: string; values?: Record<string, string> } | null }): JSX.Element;
export function ToolsList(props: { groups: ToolGroups; servers: SessionServerResponse[]; skills: ConversationSkillResponse[] }): JSX.Element;
```
«Ahora mismo»: from `GET /sessions/{id}/activity` (current tool + `startedAt`) and node `state`/`stateSince`; the running command is the `kind=command` call with `endedAt: null`; no «archivo que edita» row (G4). Tools: skills (name mono, description from `useSessionSkills` when found, time), MCPs grouped by server with count and the per-call `summary` list (no invented purpose), servers (command mono, `url`, on/off with the spinner icon only when running, time range from `startedAt`/`stoppedAt`). Commands: each `CommandRow`: time, duration, state (Bien/Falló/En curso/Servidor) with icon + text, the «qué hace» line (`call.summary` else `describeCommand`, else omitted), the command in mono with `CopyButton`, a `PanelDisclosure` «Ver la salida» (mono, with `workflow.activity.cmd.truncated` when `outputTruncated`). Newest commands last, as the mockup (chronological). Tool-calls fetched with `limit` pages (`before` cursor) and a «Ver más» `Button` when a page is full.

- [ ] **Step 1: Write failing tests**: sub-tab switch; running command shows the running state; failed command shows `Falló · salida 2`; what-line precedence (summary > family table > none); MCP grouping/counts; server on/off; empty states; pagination button appears only for a full page.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add the activity tab to the workflow worker panel"`.

### Task 11: Historial tab

**Files:** Create `panel/WorkerHistoryTab.tsx` (+ test); i18n `workflow.history.*`.

**Interfaces:** `export function WorkerHistoryTab(props: { plan: WorkflowPlan; node: PlanNode }): JSX.Element;` calls `buildHistoryEvents({ toolCalls, segments, prCommits, rounds, pr, turns, plan })` (Task 2) and renders a vertical timeline: time (tabular), type label (text, tone via the same icon + colour mapping as segments), one-line title, optional mono detail (command, sha). Footer line `workflow.history.partial` (G4). Long lists are virtualized with `@tanstack/react-virtual` only above 200 events (reuse the notification-history pattern).

- [ ] **Step 1: Write failing tests**: the merged order across sources; commit and review-round events from #43; a `stopped` segment appears as a «Detenido» state event; the partial-history note is always visible; 0 events -> `workflow.panel.noData`.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add the history tab to the workflow worker panel"`.

**CHECKPOINT P3:** #42 (running command, server on), #43 (failed command, MCP uses, skills, corrections in Instrucciones), #41 (full history), #44 (empty states). Verify the «qué hace» lines, copy buttons and toasts, the output disclosure, and the honesty notes.

---

## P4 - Tiempo and Consumo

### Task 12: ECharts dependency and `<TimelineChart>`

**Files:**
- Modify: `frontend/package.json`, `frontend/package-lock.json`
- Create: `components/charts/{TimelineChart.tsx,TimelineChart.lazy.tsx,timeline-chart-option.ts,resolve-css-color.ts}` (+ tests)

- [ ] **Step 1: Pin the version.** Run `npm view echarts version time license --json` and confirm `6.1.0`, published 2026-05-19, `Apache-2.0`, newer than the 2-week floor; record both in the PR body. `cd frontend && npm install echarts@^6.1.0` (a real `npm ci` afterwards per AGENTS.md). Check the installed `echarts/types/dist/*.d.ts` exports for every symbol below before coding.
- [ ] **Step 2: Write failing tests.**
  - `resolve-css-color.test.ts`: `resolveCssColor("var(--color-status-working)")` and a `color-mix(in srgb, red 25%, white)` return `rgb(...)`/`rgba(...)` strings (jsdom has no canvas: inject a 2d-context stub that echoes `fillStyle` and returns known pixel bytes; the real round trip is verified at the checkpoint).
  - `timeline-chart-option.test.ts`: `buildTimelineOption({ rows, items, now, axis, colors })` returns: a category y axis (inverse) with the row labels, a time x axis at the top, one `custom` series whose data are `[rowIndex, start, end, open ? 1 : 0, itemIndex]`, `animation: false`, a markLine only when `now !== null`, a zero-width item clamped to 3 px, `stopped` items with `itemStyle` (`color: "transparent"`, dashed border) and no fill, and tooltip formatter output containing label, from, to and duration (all through injected `formatTime`/`formatDuration`, no locale in the option builder).
  - `TimelineChart.test.tsx` (mock `echarts/core`): inits once with the canvas renderer, `setOption` on prop change, `dispose` on unmount, resizes on `ResizeObserver`, rebuilds colours on theme change, exposes `role="img"` + the given aria-label, and never imports the full `echarts` entry (assert via a module-graph check in Step 5).
- [ ] **Step 3: Implement** with exactly these imports (verify names in the installed types):
```ts
import * as echarts from "echarts/core";
import { CustomChart } from "echarts/charts";
import { DataZoomInsideComponent, GridComponent, MarkLineComponent, TooltipComponent } from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import type { ComposeOption } from "echarts/core";
import type { CustomSeriesOption } from "echarts/charts";
import type { DataZoomComponentOption, GridComponentOption, MarkLineComponentOption, TooltipComponentOption } from "echarts/components";
echarts.use([CustomChart, DataZoomInsideComponent, GridComponent, MarkLineComponent, TooltipComponent, CanvasRenderer]);
```
```ts
export type TimelineTone = SegmentTone;
export type TimelineRow = { id: string; label: string };
export type TimelineItem = { id: string; rowId: string; start: number; end: number | null; label: string; tone: TimelineTone; who?: string };
export type TimelineChartProps = {
  rows: TimelineRow[]; items: TimelineItem[]; now: number | null;          // epoch ms; null = nothing is live
  axis?: { min: number; max: number };                                      // default: first start .. max(end, now) + 2 %
  ariaLabel: string; hint?: string;
  formatTime: (ms: number) => string; formatDuration: (ms: number) => string;
  rowHeight?: number;                                                       // default 38; height = rows * rowHeight + 62
  onItemSelect?: (itemId: string) => void;
};
export function TimelineChart(props: TimelineChartProps): JSX.Element;       // default export of TimelineChart.tsx
// TimelineChart.lazy.tsx
export const LazyTimelineChart: React.LazyExoticComponent<typeof TimelineChart>; // React.lazy(() => import("./TimelineChart"))
```
  Options: `grid {left:6,right:18,top:30,bottom:22,containLabel:true}`, `dataZoom inside` (`zoomOnMouseWheel:"ctrl"` plus meta for macOS, `moveOnMouseWheel:false`, `moveOnMouseMove:true`), tooltip with `bg-foreground`/`text-background` colours from tokens, no shadow, 6 px radius, `animation:false`. Row labels truncated at 118 px with the full name in the tooltip. The chart is height-stable (no resize jump on data refresh). Rendering happens only when the container has a non-zero size.
- [ ] **Step 4: Run** `npx vitest run --config vite.renderer.config.ts src/renderer/components/charts` -> PASS.
- [ ] **Step 5: Bundle check.** `cd frontend && npm run build`; confirm echarts lives only in a lazy chunk (`grep -l "echarts" <build output index chunk>` returns nothing; the lazy chunk contains `CustomChart`) and record the chunk size in the PR body. Add this as a script-free assertion in the Task 23 checklist.
- [ ] **Step 6: Commit** `git commit -m "feat: add a reusable ECharts timeline chart"` (lockfile included, `chore: add echarts` first if preferred).

### Task 13: Live clock

**Files:** Create `hooks/useLiveClock.ts`, `panel/LiveDuration.tsx` (+ tests).

**Interfaces:**
```ts
export function subscribeLiveClock(listener: () => void): () => void;      // one setInterval(1000) shared by all subscribers; cleared at 0 subscribers; skips ticks while document.hidden
export function useLiveNow(): number;                                       // Date.now() snapshot via useSyncExternalStore
export function formatClock(seconds: number): string;                       // "2 h 07 min 09 s" / "43 min 02 s" — localized units come from i18n keys, tabular-nums
export function LiveDuration(props: { baseSeconds: number; deltaPerSecond: 0 | 1 | number; label?: string }): JSX.Element; // ticks only when deltaPerSecond > 0
```
The caller computes `baseSeconds` from the server snapshot at `serverNow` (`perNode.workSeconds` etc.) and `deltaPerSecond` from `countedDelta(...)`: `LiveDuration` shows `base + (liveNow - fetchedAt) * rate` where `fetchedAt` is when the snapshot was received (`dataUpdatedAt`), so clock skew with the daemon is irrelevant. Number units go through `Intl.NumberFormat`/i18n, never hard-coded `h/min` English.

- [ ] **Step 1: Write failing tests** (fake timers): two components share one interval; the interval stops at zero subscribers; hidden document pauses; `rate 0` renders a static value and subscribes to nothing; `formatClock(7629)` per locale; a stopped open segment yields rate 0.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add a shared live clock for workflow panels"`.

### Task 14: Worker Tiempo tab

**Files:** Create `panel/WorkerTimeTab.tsx` (+ test); i18n `workflow.time.*`, `workflow.segment.*`.

**Interfaces:**
```ts
export function WorkerTimeTab(props: { plan: WorkflowPlan; node: PlanNode }): JSX.Element;
// uses useWorkflowTime(plan.id, true): segments filtered to nodeId + subjectKind "worker"; perNode for the node; node.estimateSeconds, node.timing
export function segmentsToTimeline(segments: Segment[], nodeId: string, labelOf: (state: string) => string, nowMs: number): { rows: TimelineRow[]; items: TimelineItem[] }; // rows = distinct states in first-seen order (the mockup's per-state rows)
export function timeBreakdown(segments: Segment[], nowMs: number): { state: string; seconds: number; counted: boolean; wait: boolean }[]; // stopped has counted:false and is listed separately, never in the percentage base
```
Layout (width `wide`): (1) overrun alert row when `node.timing.overrun` (amber icon + sentence, text carries the meaning); (2) definition list: «Trabajo real del agente» `LiveDuration` (+ «En vivo» tag), «Desde que se lanzó» `LiveDuration`, «Estimado por el orquestador» (or «Sin estimar»), the over/under line only when an estimate exists, «Retrabajo» when > 0; (3) «Línea de tiempo» `LazyTimelineChart` inside `Suspense` (fallback `workflow.time.chartLoading`, `ErrorBoundary` fallback `workflow.time.chartError`) with the hint line; (4) «Dónde se fue el tiempo»: one stacked bar (no gradient) + legend rows with duration and %, waits tagged «espera»; the percentage base excludes stopped time; stopped is a separate muted row «Detenido · no cuenta»; (5) «Registro de tramos» table: Estado, Inicio, Fin («ahora» for open), Duración, with «Detenido» rows visibly distinct (dashed marker + text).

- [ ] **Step 1: Write failing tests**: totals equal the sum of counted segments only (a 30 min stopped segment changes nothing); stopped renders as «Detenido» in chart items (tone `stopped`), legend and table; open segment shows «ahora» and drives `LiveDuration` rate 1 only when counted; queued worker shows `0 min` work and a ticking «en cola»; estimate null -> «Sin estimar» and no diff; overrun alert text uses the formatted durations; chart receives `now` only when a counted segment is open.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add the time tab with a timeline to the workflow worker panel"`.

### Task 15: Consumo tab

**Files:** Create `panel/WorkerUsageTab.tsx` (+ test); i18n `workflow.usage.*`.

**Interfaces:** `export function WorkerUsageTab(props: { node: PlanNode }): JSX.Element;` reads `node.usage` only (no request). Cost = `costNanos / 1e9` through the app's existing currency/usage formatter (locate it: `grep -rn "costNanos\|formatCost" frontend/src/renderer/lib` and reuse; do not add a second one), with the `costKind` sentence («reportado» / «calculado» / none). Tokens as a definition list (uncached, cache read, cache write, output; compact units «k»/«M» localized) and one stacked bar (cache read, cache write, uncached) with the sentence «{percent} % de la entrada salió de la caché» from `cacheHitRatio`. `available: false` -> `workflow.usage.unavailable`. No turns line (G9).

- [ ] **Step 1: Write failing tests**: normal usage, `available:false`, `costKind:"none"` hides the amount, zero tokens, ratio rounding.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add the usage tab to the workflow worker panel"`.

**CHECKPOINT P4:** #42: the clock ticks every second, the Gantt shows Trabajando/Esperando bars and the dashed «Detenido» gap, «ahora» line; #43 shows the overrun alert and rework; theme toggle re-colours the chart; ⌘/Ctrl + wheel zooms and drag pans; the registro table matches. Open Consumo for #41/#43 and the empty state for #44. DevTools Performance trace on the idle Tiempo tab: only the 1 s tick work, no per-frame paint (DESIGN check).

---

## P5 - Reviewer, Issue, PR final, Sync, End

### Task 16: Reviewer panel

**Files:** Create `panel/ReviewerPanel.tsx` (+ test); modify `WorkflowDetailPanel.tsx`; i18n `workflow.reviewer.*`.

**Interfaces:** `export function ReviewerPanel(props: { plan: WorkflowPlan; node: PlanNode; onSelect: (s: WorkflowSelection) => void }): JSX.Element;` Header: «Revisor de #{n}», state chip from `reviewer.state`, «Revisor · {agent}» (agent omitted when `""`), «Revisa a Worker · {agent} (#n)» (a chip that selects the worker). Sections: «Qué revisa» (static sentence + sub-issue link, G1); «Rondas» (each: «Ronda N · commit {sha}», time, verdict chip with icon + text, the review `body` as markdown, a «Ver los cambios de esta ronda» action that selects the worker and opens Cambios at that commit through `selection` (only if Cambios can take an initial commit: add optional `onOpenChanges(commit)` handled in `WorkflowTab`; otherwise omit the action); «Qué pasa después» from `reviewer.state`; «Reglas del proyecto que comprobó»: the LAST round's `ruleChecks`, one row each (pass/fail/pending icon + text, rule text, `source · línea N` in mono), the intro sentence by state (`rulesPending` / `rulesDone` / `rulesUnavailable` when `ruleChecksAvailable` is false). A failing rule row is the only red in the section.

- [ ] **Step 1: Write failing tests**: #41 approved (all rules met, intro «Las comprobó una por una»), #43 changes requested (one failing rule, round text, next-step sentence), #42 waiting_pr (no rounds, rules pending), `ruleChecksAvailable:false` shows the unavailable sentence and NOT a failure, unknown verdict -> «Sin veredicto».
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add the reviewer panel to the workflow map"`.

### Task 17: Issue panel (shell, Resumen, Instrucciones)

**Files:** Create `panel/{IssuePanel,IssueSummaryTab,IssueInstructionsTab}.tsx` (+ tests); i18n `workflow.issue.*`.

**Interfaces:**
```ts
export const ISSUE_TABS = ["summary","instructions","workers","time"] as const; export type IssueTab = (typeof ISSUE_TABS)[number];
export function IssuePanel(props: { plan: WorkflowPlan; section?: "request"; onClose: () => void; onSelect: (s: WorkflowSelection) => void; onWidth: (w: PanelWidth) => void }): JSX.Element;
export function IssueInstructionsTab(props: { plan: WorkflowPlan; focusRequest: boolean }): JSX.Element;
```
`selection.section === "request"` (from «Ver lo que le pediste») opens the Instrucciones tab and scrolls/focuses «Lo que pediste». Header: number/title, state chip, «Orquestador · {harness} · {model} · razonamiento {effort}» from `useSessionView(plan.orchestratorSessionId)`, the tally line and the live «lleva» clock (`totals.issueElapsedSeconds` + delta). Resumen: plan status sentence, progress `N de M sub-issues integrados`, a plain list of the sub-issues (state text + chip that selects the worker), estimate vs real when present. Instrucciones: «Lo que pediste» = the user turns of the orchestrator's history (`useWorkerHistory(plan.orchestratorSessionId)`), the first as the request and later ones tagged «mensaje posterior» with time; «Lo que Delegient le añadió» = the honest `workflow.issue.added.body` (G2) with NO invented rule list; the exact-text disclosure shows only what is real (the person's messages) and says so.

- [ ] **Step 1: Write failing tests**: 4 tabs with tooltips, `section:"request"` lands on Instrucciones and focuses the request heading, messages with times, honest «added» block, header clock ticks and freezes when `status` is not running, orchestrator not found -> header without model.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add the issue panel summary and instructions to the workflow map"`.

### Task 18: Issue Workers and Tiempo tabs

**Files:** Create `panel/{IssueWorkersTab,IssueTimeTab}.tsx` (+ tests).

**Interfaces:**
```ts
export function IssueWorkersTab(props: { plan: WorkflowPlan; onSelect: (s: WorkflowSelection) => void }): JSX.Element; // rows: number, title, state, worker agent, reviewer agent/state, work time (live); Pressable row selects the worker node
export function IssueTimeTab(props: { plan: WorkflowPlan }): JSX.Element;
export function workersToTimeline(plan: WorkflowPlan, segments: Segment[], nowMs: number): { rows: TimelineRow[]; items: TimelineItem[] }; // one row per worker node "#41 · claude-code"; reviewer segments excluded
export function issueTimeRows(plan: WorkflowPlan, time: WorkflowTime): { nodeId: string; work: number; wait: number; estimate: number | null }[] & { total: { work: number; wait: number; estimate: number | null } };
```
Tiempo (`wide`): definition list: «Tiempo real del issue» (live), «Trabajo de agentes sumado» (live, «N trabajando ahora»), «Trabajo estimado» (sum of `estimateSeconds` when ALL workers have one, else «Sin estimar» - never a partial sum presented as total), over/under, parallel factor sentence from `totals.parallelFactor`, waits sentence; `LazyTimelineChart` one row per worker (`stopped` shown dashed); legend; «Por worker» table (row Pressable selects the worker) with the final row «Total del issue» = the server `totals` (not re-summed client side except the live delta).

- [ ] **Step 1: Write failing tests**: rows/items mapping excludes reviewer segments; total row equals server totals; stopped excluded; partial estimates -> «Sin estimar»; row click selects the worker; chart gets `now` while any worker is working.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add workers and time tabs to the issue panel"`.

### Task 19: Final PR panel

**Files:** Create `panel/FinalPrPanel.tsx` (+ test); i18n `workflow.finalPr.*`.

**Interfaces:**
```ts
export function finalPrChecklist(plan: WorkflowPlan): { subIssues: { done: number; total: number; ok: boolean }; ci: boolean | null; conflicts: boolean | null; upToDate: null; yourReview: boolean | null; verdict: "yes" | "notYet" };
export function FinalPrPanel(props: { plan: WorkflowPlan; onSelect: (s: WorkflowSelection) => void }): JSX.Element;
```
First, verify whether the final PR is tracked on the orchestrator session: call `useSessionScmSummary(plan.orchestratorSessionId)` in a spike test against the fixture shape and in the real app at the checkpoint; if the summary contains `finalPr.number`, use its checks and `listSessionPRFiles` for «Cambios acumulados»; otherwise render `workflow.finalPr.accumulatedUnknown` and the CI state only (G7). Sections: header (`{issue.branch} → {defaultBranch}` mono, state chip, GitHub link, «Todavía no se ha abierto» when `finalPr === null`); «¿Se puede integrar en main?» (sentence + 5 `ChecklistRow`s: sub-issues integrated, CI with everything together (+ disclosure explaining it), no conflicts, «al día» = honest unknown row, your review); «Qué falta para integrar en main» (progress + one pressable row per sub-issue selecting it, then sync and your review rows); «Cambios acumulados»; «Hace referencia a» (issue + sub-issues chips); «Al pasar a listo» (4 numbered steps).

- [ ] **Step 1: Write failing tests**: midflight (1 of 4 integrated -> «Todavía no», count in the sentence), done (all integrated, merged), `finalPr:null`, unknown «al día» never rendered as green, sub-issue rows select the worker, steps interpolate the default branch name.
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** -> PASS. **Step 5: Commit** `git commit -m "feat: add the final PR panel to the workflow map"`.

### Task 20: Sync and End panels

**Files:** Create `panel/{SyncPanel,EndPanel}.tsx` (+ tests); i18n `workflow.sync.*`, `workflow.end.*` (watch for the #33 key collision noted above).

**Interfaces:** `SyncPanel({ plan })` -> «Qué es / Cuándo se hace / Cómo se hace» (static) + state chip («No hace falta todavía» / «Sincronizando ahora» from `plan.status === "syncing"`), no «main no ha cambiado desde» claim (G7). `EndPanel({ plan, onSelect })` -> heading «Integrado en main», state (pending vs integrated with `finishedAt` relative time), «Lo que falta está en el PR final #N» (pressable, selects the final PR node), «Qué pasa al integrarlo» as 3 informational rows (closes `#40 #41 ...` wording per the final-PR table, dot turns purple, sessions archived).

- [ ] **Step 1: Write failing tests** for pending/syncing/integrated states and the selectors. **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** the whole `src/renderer/components/workflow` + `src/renderer/i18n` -> PASS. **Step 5: Commit** `git commit -m "feat: add sync and end point panels to the workflow map"`.

**CHECKPOINT P5:** click the issue card (4 tabs; «⋯ > Ver lo que le pediste» lands on Instrucciones), Workers rows open workers, Tiempo Gantt with one row per worker and the total row; the reviewer cards (#41 approved with rules, #43 changes requested with one failing rule, #42 waiting); final PR, sync, end point. Compare against the mockup side by side.

---

## P6 - Mobile, keyboard, polish, verification

### Task 21: Mobile sheet and keyboard

**Files:** Modify `WorkflowTab.tsx`, `PanelFrame.tsx`, `workflow-map.css` (+ tests).

- **Layouts.** `beside` (pane >= 900 px), `below` (700-900 px: panel under the map, 60 % height), `sheet` (< 700 px: the panel covers the map pane with a visible Back `Button` («Volver al mapa») as the first focusable element; Esc also goes back; the map keeps its viewport underneath).
- **Tabs on narrow widths.** The 8-tab bar must remain fully reachable at 320-390 px: icon-only mode (8 x 40 = 320 px fits 360 px phones inside 16 px gutters; at 320 px reduce to 36 px options through the Segmented size token, not custom CSS).
- **Diff and chart on mobile.** Diff rows scroll horizontally inside their own region (no scrollbar); the file list stacks above the diff; `TimelineChart` renders at min width 640 px inside a horizontally pannable region (dataZoom inside + drag), table below.
- **Keyboard.** Tab order: close/back, tab bar (roving, Left/Right/Home/End), tab content; Cambios: commit picker (Enter/Space opens, arrows, Esc), file listbox arrows, «Abrir» buttons; Escape closes the panel and returns focus to the card (kept from #33); no keyboard trap in the chart (it is `role="img"`, the table is the keyboard route).
- [ ] **Step 1: Write failing tests** with `ResizeObserver` stubs at 1100/800/600 px: layout attribute values, Back button focus, Esc behaviour in `sheet`, tab-bar reachability, no horizontal page overflow (`scrollWidth <= clientWidth` on the panel root).
- [ ] **Step 2: Run** -> FAIL. **Step 3: Implement.** **Step 4: Run** the workflow folder -> PASS. **Step 5: Commit** `git commit -m "feat: make the workflow panels work on narrow panes and by keyboard"`.

### Task 22: Docs, i18n audit, design QA

**Files:** Modify `DESIGN.md`, `docs/STATUS.md`; verify all 10 locales.

- [ ] **Step 1:** Add a «Paneles del flujo de trabajo» subsection to `DESIGN.md` under «Mapa de flujo de trabajo»: the 8-tab exception (from Task 1), panel widths, no outlines (group tone + dividers), state shown by icon + text, the live clock and Gantt rules (stopped = dashed «Detenido» gap, never counted), honest empty states for missing data, the chart is a table plus a picture, and the decision-log row. Update `docs/STATUS.md` (panels shipped on the feature branch, gaps G1-G9 listed).
- [ ] **Step 2: i18n audit.** `grep -c "workflow.panel\|workflow.tab\|workflow.gate" ` across the 10 locale files must be equal; run `npx vitest run --config vite.renderer.config.ts src/renderer/i18n`; read each non-es/en locale's new strings for real translation (no copied English).
- [ ] **Step 3: DESIGN QA** against section 15 in light and dark, narrow pane, long titles (`long` scenario), keyboard only, `prefers-reduced-motion`, loading/error/empty per tab (throttle the demo fetchers to see skeleton-free loading text and a retry `Button` on error).
- [ ] **Step 4: Commit** `git commit -m "docs: document the workflow panels in DESIGN and STATUS"`.

### Task 23: Production purity, full verification, PR

- [ ] **Step 1: Production purity.** `cd frontend && npm run build`, then confirm the build output contains none of `delegient.dev.workflowDemo` and `__workflow_demo_panels__`, and no `echarts` string in the entry chunk (only in the lazy chunk). Keep this as a vitest test that reads the built output if #33's Task 21 already added one; extend it with the new marker. Confirm no static `import "../dev/..."` exists: `grep -rn "dev/workflow-demo" frontend/src/renderer --include=*.ts --include=*.tsx | grep -v "await import"` returns only tests.
- [ ] **Step 2: Full verification** (record the real output): `npm run frontend:typecheck`; `cd frontend && npx vitest run --config vite.renderer.config.ts` (COMPLETE suite incl. `i18n/instance.test.ts`, `renderer-coverage.test.ts`, `packages/product-ui` boundary tests); `npm run lint`; `cd frontend && npm run build`; `npx @redwoodjs/agent-ci run --all` if the Docker socket exists, otherwise state the exact gap and verify the remote jobs.
- [ ] **Step 3: Push and PR.** `git push -u origin feat/34-workflow-panels`, then `gh pr create --base feat/19-orchestrator-workflow --head feat/34-workflow-panels --title "feat: workflow detail panels" --body-file <file>`. The body follows `.agents/skills/pr-description/SKILL.md`: category counts, before/after screenshots from the six checkpoints (light and dark), ECharts 6.1.0 / Apache-2.0 / chunk size, the data-source table (OK/PARTIAL/MISSING), the gaps G1-G9 as separate follow-up issues to open, the answers to the open design questions below, `Refs #34` and `Part of #19`, and NO AI attribution anywhere.

---

## Open design questions (DESIGN.md vs approved mockup vs issue)

1. **Tab bar width.** The mockup panel is wide enough for 8 icons plus the chosen label; DESIGN's Segmented is 40 px options with a revealed label. Plan: 480 px default, icon-only fallback when it does not fit (names stay in tooltips and `aria-label`). Confirm the width at the P1 checkpoint; the issue's wording «icono con tooltip y nombre de la elegida» is honoured whenever it fits.
2. **Outlined boxes.** The mockup draws bordered boxes (`.cbox`, `.tool`, `.cmd`, `.row`, `.wtab`); DESIGN says borders are exceptional and forbids cards in cards. Plan: tone blocks (`--group` / `--piece`) with hairline dividers and no outlines. Confirm, or add an approved exception like the map's borderless cards.
3. **Big numbers and stat tiles.** The mockup's `.thero` (two large clocks), `.gstats` (ahead/behind tiles) and `.gstats` (files/+/-) are metric tiles; DESIGN lists «repeated metric tiles when a table or timeline is clearer» as an anti-pattern. Plan: definition lists, with the live clock in the control text size. Confirm; a single enlarged hero clock per Tiempo tab is the alternative.
4. **Status pills.** The mockup tints every status as a pill; DESIGN reserves pills for states and the board draws dot + toned text. Plan: the #33 `WorkflowStatusPill`/label style for node states and verdicts; checklists use icon + text.
5. **Semantic palette in the Gantt.** The mockup uses pink/strong/purple extras; DESIGN's table has no «waiting for CI» colour except `--color-status-validating`. Plan: the mapping in «Decisions» (existing tokens only), `stopped` as a dashed outline. Confirm the colours in both themes at P4.
6. **Tooltips.** The mockup's tooltips carry arrows and keyboard hints; DESIGN: flat inverted shared `Tooltip`. Plan: the shared primitive everywhere; the ECharts tooltip uses the same inverted tokens, flat, no shadow.
7. **`<details>` disclosures** in the mockup versus the shared `Pressable` rule: plan uses `Pressable` + `aria-expanded`.
8. **Live clock text.** DESIGN: «do not animate text, metrics merely to feel busy»; the issue asks for live clocks. Plan: one 1 s shared tick, tabular figures, `aria-live="off"`, paused when hidden, frozen when stopped. Confirm 1 s (alternative: 5 s).
9. **Mockup content the data cannot back.** The mockup shows the structured brief card, per-criterion check results, «archivo que está editando», per-round attribution of line comments, MCP descriptions, turns in Consumo and «main no ha cambiado desde». Plan: honest empty states (see the table); the person should confirm they accept visibly emptier panels until G1-G9 land, rather than the client inventing text.
10. **«Cerrará al integrarse».** The wording promises GitHub will close the issues; the daemon does not know the PR body. Plan: «Hace referencia a» until G7/G1 expose it.
11. **Reviewer comments on lines** are shown without round or verdict (G6); acceptable, or hide them until threads carry the round?
12. **Open at line** touches Electron main/preload (renderer-adjacent but outside `renderer/`); it ships in P2 as the issue scopes it, with a per-editor flag table. Confirm that is acceptable inside this PR rather than a separate one.
