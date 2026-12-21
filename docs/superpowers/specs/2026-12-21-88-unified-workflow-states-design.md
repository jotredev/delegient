# One state model for the sidebar, board, workflow and chat (#88)

## Intent

The person runs real issues through Delegient (orchestrator → workers →
reviewers → final PR) and cannot tell what is happening. The same piece of
work shows contradictory states depending on where they look. Seen live on
#80, at the same moment:

| Surface | Worker #83 | Worker #84 |
|---|---|---|
| Sidebar row / hover card | Trabajando | ! Revisión fallida |
| Board card | Revisión programada | Revisión fallida |
| Workflow worker card | Comprobando / En revisión | En revisión |
| Workflow reviewer card | Espera el PR (PR #87 open) | Espera el PR (PR #85 open) |
| Orchestrator plan | «Integrando PR #87» while it waited for the person | — |
| Chat | «1 te necesita» for a report the orchestrator had already answered | |

The worst case, called out by the person: a worker card says **«En revisión»**
while its reviewer card says **«Espera el PR»**. That must be impossible.

What success looks like: at any moment every surface says the same thing about
the same piece, in plain Spanish, and amber/red only appear when the person
has to act.

## Why it happens today (recon)

- Two independent derivations in the daemon:
  - sidebar and board: `contract.DeriveKanbanPresentation`
    (`backend/pkg/contract/kanban.go`), fed by `service/session/kanban.go`, over
    the current PR head's review runs;
  - workflow: `domain.DeriveNodeState` / `DeriveReviewerState`
    (`backend/internal/domain/workflow_state.go`), applied in
    `service/workflow/reader.go`, over all review runs of every head.
  They order `activity=active` differently and use different label sets
  (`displayStatus.*` vs `workflow.state.*`).
- `DeriveNodeState` falls back to `in_review` when the PR is open and CI is
  passing, even when no review runs. `DeriveReviewerState` falls back to
  `waiting_pr` without looking at the PR, and ignores failed and cancelled
  runs. Together they produce «En revisión» next to «Espera el PR».
- The reviewer verdict in the workflow is not checked against the current head
  (`TargetSHA`), while the worker's `ChangesRequested` is.
- «Rondas» counts every run of every head, including failed, cancelled and
  superseded ones.
- The frontend has three different "needs attention" predicates
  (`sessionNeedsInput`, `sessionNeedsYou`, `boardSessionNeedsAttention`), and
  the PR badge (`compactPRStatus`) colours itself from PR facts, so it can be
  green next to «Revisión fallida».
- Chat worker reports (`chat/WorkerUpdates.tsx`) are parsed from prompt text,
  labelled in English, and never resolve; only a newer report from the same
  worker replaces one.
- The orchestrator plan is free text from the agent. A plain-text question at
  the end of a turn ends as `idle`, so the app never knows the orchestrator is
  waiting for the person.
- `DESIGN.md` §5 already requires this: "Status is derived from durable
  runtime, PR, CI, and review facts. The renderer communicates it; it does not
  invent or store a separate display truth."

## Goals

1. **One derivation** in the daemon produces the state of every worker,
   reviewer and orchestrator. The sidebar, the board (cards and columns), the
   workflow map and its panels, and the chat all render that one state. No
   surface computes its own.
2. **The approved state table below** is the whole vocabulary: label, colour,
   icon, when it shows, and whether the person has to act.
3. **Worker and reviewer can never contradict each other**: the worker's
   review-related state is derived from the same reviewer state the reviewer
   card shows.
4. **«Te necesita»** only when the person has to act, and it clears as soon as
   they no longer have to.
5. **Focus on what works**: in the workflow map, active cards are lit and the
   rest are dimmed, without hover.
6. **Redesigned status pills and review-round indicators** in the workflow map
   (the person finds today's «⌛ Espera el PR» pill and «Rondas ○○○○○» ugly and
   unclear).
7. Every label goes through i18n in the 10 locales.

## Non-goals

- Making the reviewer report its GitHub verdict back to Delegient (the reason
  many runs end "without verdict"). Separate issue.
- New workflow features (new node kinds, new actions).
- Changing how auto review, CI injection or retries behave. Only how they are
  shown.

## Anti-goals

- A surface showing a state that is not in the table, or a different label for
  the same state.
- Amber or red for something the person cannot or need not act on.
- A worker «En revisión» while its reviewer is not reviewing.

## The state table (approved by the person, 2026-12-21)

Rules:
- The same label everywhere: sidebar, board, workflow, panels, chat.
- If the agent is actively working, that wins over PR/review facts.
- Amber and red only when the person has to act. Grey for waiting that is
  nobody's action yet.
- Colours map to the `DESIGN.md` §5 tokens. The table names them by meaning.

### Worker

| State | Colour / icon | When | Person acts? | Board column |
|---|---|---|---|---|
| En cola | grey | no session yet (worker limit, or waiting on dependencies) | no | En desarrollo |
| Trabajando | blue spinner | agent active, no open non-draft PR or PR clean | no | En desarrollo |
| Corrigiendo | blue spinner | agent active and CI failing or changes requested | no | En desarrollo |
| Necesita al orquestador | grey | open report `needs_input`/`stuck` addressed to the orchestrator | no | En desarrollo |
| Te necesita | amber `?` | the worker is waiting on the person (permission, question to the human) | **yes** | En desarrollo |
| Comprobando | rose (validating) | PR open, CI running | no | Validando |
| Esperando revisión | grey | PR open, CI done, auto review will run but has not started | no | Validando |
| En revisión | rose spinner | **only** while its reviewer is «Revisando» | no | Validando |
| Cambios pedidos | coral | reviewer asked for changes on the current head, worker not yet fixing | no | Validando |
| CI fallando | coral | CI failing on the current head, worker not fixing | no | Validando |
| El revisor no terminó · reintentando | grey | last run on the current head failed, retries left | no | Validando |
| Te toca revisar | amber `!` | PR ready and auto review is off (review is the person's) | **yes** | Tu turno |
| El revisor no terminó · necesita atención | amber `!` | review failed and no retries left (`AutoReviewFailedRetryLimit` = 3) | **yes** | Tu turno |
| Listo para integrar | green | approved on the current head, CI passing, mergeable | depends on who integrates | Listo |
| Integrado | purple | sub-PR merged into the issue branch | no | Listo |

### Reviewer

| State | Colour / icon | When |
|---|---|---|
| Sin PR todavía | grey | the worker really has no PR yet |
| Programada | grey | PR exists, no run active or finished on the current head |
| Revisando · ronda N | rose spinner | a run is queued, launching or running |
| Aprobó | green | latest verdict **on the current head** is approved |
| Pidió cambios | coral | latest verdict **on the current head** is changes requested |
| No terminó · reintentando | grey | latest run on the current head failed or was cancelled, retries left |
| No terminó · necesita atención | amber `!` | no retries left |

Hover on «No terminó» shows the reason (failed, cancelled, no verdict).

### Orchestrator

| State | Colour / icon | When |
|---|---|---|
| Trabajando | blue spinner | its turn is running |
| Esperando a los trabajadores | grey | turn ended, workers still running |
| Esperando tu respuesta | amber `?` | its turn ended with a question to the person |
| Listo para ti | green | final PR ready for the person to integrate |
| Integrado | purple | final PR merged |

The plan's in-progress step shows «Esperando tu respuesta» instead of its own
text (e.g. «Integrando PR #87») while the orchestrator waits on the person.

### Board columns

| Column | States |
|---|---|
| En desarrollo | En cola · Trabajando · Corrigiendo · Necesita al orquestador · Te necesita |
| Validando | Comprobando · Esperando revisión · En revisión · Cambios pedidos · CI fallando · El revisor no terminó · reintentando |
| **Tu turno** (renamed from «En revisión») | Te toca revisar · El revisor no terminó · necesita atención |
| Listo | Listo para integrar · Integrado |

Renaming the column leaves «En revisión» with one meaning: the reviewer is
reviewing now.

### Review rounds

A round is one review **that finished with a verdict**. Failed, cancelled and
superseded runs are not rounds (they show as «No terminó» instead). The
reviewer card shows the current round and its verdict. The visual design is
decided with mockups (see Visual design).

### Precedence (my call, after the builder check)

When several worker rows apply at once, the first match wins:

1. Integrado
2. Te necesita (the session waits on the person; the agent is not active then)
3. Corrigiendo
4. Trabajando
5. Necesita al orquestador
6. Cambios pedidos
7. CI fallando
8. El revisor no terminó · necesita atención
9. Te toca revisar (only once CI has finished; while CI runs it is Comprobando)
10. En revisión
11. Revisión cancelada
12. El revisor no terminó · reintentando
13. Comprobando
14. Listo para integrar
15. Esperando revisión
16. En cola

The reviewer uses its own table in the order listed, all facts taken from the
**current PR head** only.

### Added row (my call)

| State | Colour / icon | When | Person acts? | Board column |
|---|---|---|---|---|
| Revisión cancelada | grey | the latest run on the current head was cancelled by hand (no automatic retry follows) | no, they cancelled it | Validando |

The reviewer shows «Cancelada» in grey for the same case. «No terminó ·
reintentando» is only used when an automatic retry will really happen.

### Worker reports in the chat

- Reports always go to the orchestrator (there is no recipient field in
  `domain.ReportRecord`). So a pending report shows as «Necesita al
  orquestador». «Te necesita» comes only from the session itself waiting on the
  person (permission prompt or question tool), never from a report.
- A report `needs_input` or `stuck` is **pending** until it is answered (a
  message from the orchestrator or the person to that worker after it), the
  worker leaves that state, or a newer report replaces it. Then it is
  **resolved**.
- The chat keeps every report as history. The «N te necesita» counter only
  counts pending reports addressed to the person.
- A pending report shows on its worker card in the workflow, with one line of
  what it asks. Resolved reports disappear from the map.
- Labels («needs you», «done», «stuck», «checkpoint») go through i18n.

## Decisions taken with the person

- **The orchestrator always asks the person through its harness's question
  tool**, never with a plain-text question (2026-12-21). This is what makes
  «Esperando tu respuesta» reliable. It changes the orchestrator's
  instructions.
- The table and the columns above are approved as written (2026-12-21).
- Focus on what works: active cards lit, the rest dimmed with the existing
  hover dim (`.wf-dim`); hover keeps working on top.

## Approaches

1. **One derivation in the daemon (chosen, my call).** A single function per
   node kind over the facts the daemon already has (session activity, PR,
   CI, review runs of the current head, retry counts, reports, turn state).
   The kanban presentation, the workflow reader and the chat read its result.
   It follows `DESIGN.md` §5 and makes contradictions impossible by
   construction.
2. Unify in the renderer: one TypeScript function over the data each screen
   already loads. Rejected: the screens load different facts (the workflow
   reader has all heads' runs, the kanban has the current head's), so they
   would still disagree, and §5 forbids a renderer-side display truth.
3. Patch each surface's rules to agree. Rejected: that is how today's drift
   happened; nothing keeps them aligned.

## Bug in scope: the coral return line is not drawn

When a reviewer asks for changes, the worker and reviewer cards gain the
`ret-in` / `ret-out` handles (`WorkflowNodeShell.tsx`) only at that moment.
React Flow measures a node's handles once, and nothing calls
`useUpdateNodeInternals`, so the return edge and its label are not drawn (the
two coral handle dots are visible, the line is not). Fix: tell the map to
re-measure a node when its handles change, with a test where the changes
request arrives after the map is already shown.

## Visual design (decided with mockups before it is built)

- The status pill of workflow cards (e.g. «⌛ Espera el PR»).
- The review-round indicator on reviewer cards.
- The «Te necesita» mark and the one-line request on a worker card.
- The lit/dimmed focus state.

These follow `DESIGN.md` (status glyph rules, workflow map exceptions) and get
the person's approval on mockups. Any new exception goes into `DESIGN.md`.

## Constraints

- State is derived, never stored as display truth (`DESIGN.md` §5).
- The workflow map's approved exceptions stay (`DESIGN.md` «Mapa de flujo de
  trabajo»); the focus state extends the existing hover dim, so it is added
  there as an approved exception.
- All strings via i18n, 10 locales.
- Mobile (`packages/mobile`) and `packages/product-ui` consume the same
  `displayStatus` values; they must keep working with the new vocabulary.
- No change to auto review, retries or CI behaviour.

## Calls made after the builder check

- **Who acts on «Listo para integrar»:** sub-PRs are integrated into the issue
  branch by the orchestrator, so a worker's «Listo para integrar» does not ask
  anything of the person (green, not counted as «te necesita»). The final PR
  («Listo para ti») is the person's: green, and it counts as something for
  them in notifications and the orchestrator card.
- **Colours exist already:** coral is `--color-status-needs-you`, rose is
  `--color-status-validating` (`styles.css`). No new tokens.
- **Harness without a question tool:** the orchestrator keeps today's
  behaviour for that harness (its finished turn shows «Esperando a los
  trabajadores» or nothing). No extra state. Claude Code, Codex and ACP
  harnesses already expose a question mechanism the daemon sees.
- **Mobile and `product-ui`:** they are built from this repo; the new
  vocabulary replaces the old values directly in the same change, no
  compatibility layer.
- **Report history:** pending/resolved is derived when read, so existing
  reports need no migration; old ones resolve by the same rule.

## Left to the builder

- Where the single derivation lives and how the kanban contract, the workflow
  reader and the chat consume it, as long as there is exactly one.
- How «answered» is detected for a report (message after it, worker state
  change, newer report), within the rule above.
- How a turn that ended in the question tool is told apart from a finished
  turn, per harness, and what happens for a harness without a question tool.
- Migration of the existing `displayStatus.*` and `workflow.state.*` keys.
