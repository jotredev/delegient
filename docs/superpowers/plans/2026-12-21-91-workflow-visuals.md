# #91 Workflow map visuals — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The workflow map reads at a glance: status pills follow the app's status glyph rules, review rounds are understandable, cards that need the person stand out, and while work is running only the active cards are lit.

**Architecture:** Renderer-only. The pills keep reading the derived status (Part 1/2); this changes how they look, adds a rounds component, an amber mark on needs-you cards, and an idle "focus" layer on the existing hover dim (`.wf-dim`).

**Tech Stack:** React + TS, CSS in `frontend/src/renderer/components/workflow/workflow-map.css`, i18n JSON (10 locales).

**Spec:** `docs/superpowers/specs/2026-12-21-88-unified-workflow-states-design.md` («Visual design», «Decisions taken with the person»: focus on what works, active cards lit and the rest dimmed with the existing hover dim, hover keeps working on top). Issue #91. `DESIGN.md` «Status glyph rules» (~:148) and «Mapa de flujo de trabajo» (~:365).

## Global Constraints

- Status is never colour alone: glyph shape + label text always (DESIGN.md).
- Glyphs follow DESIGN.md «Status glyph rules»: working = spinner; waiting on the person (question) = amber `?` with no circle; a review that is yours / needs attention = amber `!`; failure / changes requested = coral alert; ready = green pull-request icon; approved (reviewer) = green check; merged = purple merge; anything else = dot. No hourglass, clock or refresh glyphs in pills.
- Use the map's existing tone tokens (`--sb-*`, `--wf-*`); no new colour tokens.
- Reduced motion: no new animation; transitions stay opacity-only and are disabled under `prefers-reduced-motion` like `.wf-dim`.
- All new strings via i18n in 10 locales with real translations.
- Code, commits in English, no AI attribution.

## Review Focus

1. Hovering a card while focus dimming is on: hover rules win (related lit, others at hover opacity); leaving restores focus dimming.
2. No active card (plan done or all idle): nothing is dimmed.
3. A selected card is never dimmed.
4. A reviewer with 9 rounds stays one line (overflow summarized), each round has an accessible label.
5. Needs-you mark and selection ring together: selection ring wins visibly.

---

### Task 1: Pills and rounds

**Files:**
- Modify: `frontend/src/renderer/lib/workflow-presentation.ts` (`StateGlyph` = `"dot" | "spinner" | "merge" | "check" | "alert" | "question" | "pr"`; `GLYPH_FOR`: `question → "question"`, `pr → "pr"`; timing fallbacks `queue`/`wait`/`sync` → `dot` or `spinner` for syncing; orchestrator waiting (`issuePillView`) → `question`)
- Modify: `frontend/src/renderer/components/workflow/WorkflowStatusPill.tsx` (render `question` as a bold `?` text glyph with no circle, `alert` as the alert icon, `pr` as GitPullRequest; drop Hourglass/Clock/RefreshCw)
- Modify: `workflow-map.css`: idle-tone pills have no tinted background (transparent, muted text) so only meaningful states are tinted.
- Create: `frontend/src/renderer/components/workflow/WorkflowRounds.tsx`: one chip per verdicted round, newest last, at most 4 shown; older ones summarized by a leading `+N` chip (`workflow.reviewer.moreRounds`: «+{{count}}»). Chip = round number + icon (Check for approved, CircleAlert for changes requested) on the tone background (`wf-tone-ready` / `wf-tone-failure`), `title` and `aria-label` from the existing `workflow.reviewer.pip.*` keys, keep `data-workflow-pip`. The row keeps the «Rondas» label.
- Modify: `ReviewerNode.tsx` to use it.
- Test: `lib/workflow-presentation.test.ts`, `components/workflow/WorkflowNodes.test.tsx` (pill glyph per state; 9 rounds → `+5` and 4 chips; pip labels).

- [ ] Failing tests → implement → `cd frontend && npm run typecheck && npx vitest run --config vite.renderer.config.ts src/renderer/components/workflow src/renderer/lib src/renderer/i18n` → commit `feat: workflow pills follow the status glyph rules and rounds read as numbered verdicts (#91)`.

### Task 2: Needs-you mark and focus on what works

**Files:**
- Modify: `frontend/src/renderer/lib/workflow-graph.ts` (or a new small helper next to `relatedNodeIds`): `activeNodeIds(graph): Set<string> | null` — map ids of worker/reviewer/issue/sync/final nodes whose pill view is spinning or has tone `needs-you` (use `workerPillView`, `reviewerPillView`, `issuePillView`, and the sync/final views already used by their nodes). Returns `null` when the set is empty.
- Modify: `WorkflowMap.tsx` (compute `focus` with `useMemo`, put it in the map context next to `related`), `WorkflowMapContext.ts` (type).
- Modify: `WorkflowNodeShell.tsx` `useNodeInteraction`: `hoverDimmed = related !== null && !related.has(id) && !selected`; `focusDimmed = related === null && focus !== null && !focus.has(id) && !selected`; render `data-dimmed="true"` for hover and `data-dimmed="focus"` for focus. Add prop `needsYou?: boolean` → `data-needs-you="true"`; nodes pass it when their pill tone is `needs-you`.
- Modify: `WorkflowEdge.tsx`: when not hovering and focus is on, an edge is focus-dimmed unless its source or target is in focus.
- Modify: `workflow-map.css`: `.wf-dim[data-dimmed="focus"]:not([data-selected="true"]) { opacity: 0.55 }`; focus-dimmed edges/pulses `opacity: 0.35`; `.wf-card[data-needs-you="true"]:not([data-selected="true"]) { box-shadow: 0 0 0 1px color-mix(in srgb, var(--sb-amber) 60%, transparent) }`.
- Modify: `DESIGN.md` «Mapa de flujo de trabajo»: replace the last bullet with one that allows the idle focus («Mientras hay trabajo en curso, las tarjetas activas —trabajando o esperando a la persona— se ven encendidas y el resto se atenúa por opacidad; pasar el puntero manda encima. Sin color al pasar el puntero, sin animaciones de entrada y sin franja de resumen.») and add bullets for the amber 1 px mark on cards that need the person and for untinted idle pills + numbered round chips. Add a decision-log entry dated 2026-12-21 (find the log section near the end).
- Test: `WorkflowMap.test.tsx` / `WorkflowNodes.test.tsx` / `lib/workflow-graph.test.ts`: midflight fixture → active ids include the working worker and the reviewing reviewer, idle ones are `data-dimmed="focus"`; hover overrides; done fixture → no dimming; selected never dimmed; needs-you card has `data-needs-you`. `WorkflowMap.theme.test.tsx` CSS assertions if it checks `.wf-dim`.

- [ ] Failing tests → implement → same vitest command + `npm run typecheck` → commit `feat: light the cards at work and mark the ones that need you on the workflow map (#91)`.

### Task 3: Verification and screenshots

- [ ] Full renderer suite, typecheck, typecheck:e2e.
- [ ] Screenshots of the map (dev web build + demo fixture `midflight`, light and dark) attached to the PR as the visual reference.
