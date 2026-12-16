# #67, first stage: performance from AO

## Intent

Delegient should feel smooth in daily local use while several agents work. AO
(OrchestratorInc/agent-orchestrator, read-only local ref
`refs/remotes/upstream/main`) shipped measured performance fixes after our
fork point (2026-11-30). This stage brings the ones that apply to Delegient.

None of the twelve upstream commits applies cleanly: each one conflicts,
mostly because it builds on upstream work Delegient does not have
(Quick Details, the v2 sidebar, Cloud surfaces) and on the `ao` → Delegient
rename and the RapidAuth redesign.

## Goals

- Port each change below by its idea, reading the upstream diff
  (`git show <sha>`) as the reference and adapting it to Delegient's code.
- Before porting, confirm the problem exists in Delegient by reading the
  code: the upstream target (or its renamed equivalent) is present and has
  the same slow pattern. No per-task profiling. Port only the parts whose
  target exists here. A part skipped because the problem is absent is listed
  in the task report with its reason, so the reviewer can check it (builder
  check, my call).
- No visual or behavioral change. Spinners, the working shimmer, fades,
  hover cards and the board must look and act as they do today.

## Non-goals

- Stage 2 of #67 (stability fixes), except AO #9539, which #9407 needs.
- Code whose only target is a surface Delegient lacks: Quick Details,
  `SidebarV2.tsx`, `CloudSuggestionsHost`, `SessionMarkerGlyph`, mobile,
  telemetry. Optimizations that remove work from the local path stay in
  scope even when they mention Cloud, e.g. #9522 skipping Cloud queries for
  sessions already resolved locally (builder check, my call). AO #10848 is dropped: its only
  target, `SidebarV2.tsx`, does not exist here.
- Prompt or agent-instruction changes (AO #10831, #10890 are out of scope).
- New features, new settings, redesign.

## Anti-goals

- A port that changes how something looks, or removes behavior, to save
  work.
- Pulling upstream files wholesale and dragging in their dependencies.
- `ao` names or upstream branding in new code, comments or tests.

## Delivery

Two independent pull requests, both `Refs #67`, each on its own branch and
worktree. The upstream file lists of the two groups share no file, so they
can be built in parallel and merged in either order; if an adaptation ends
up touching a file the other PR also changed, the PR merged second rebases. This spec
and the plan ship in PR 1; PR 2 links to them.

### PR 1: daemon and board (`perf/67-daemon-board`)

| Upstream | Commit | What to port |
| --- | --- | --- |
| AO #10827 | `24e526e24` | Reader pool `maxReaders` 8 → 2 in `backend/internal/storage/sqlite/db.go`; chat message search moves to the pool session search uses, so one slow search cannot hold both readers. |
| AO #9406 | `e07a6603c` | In `backend/internal/service/session/pr_conflicts.go`, remember the head-exists and base-SHA git lookups behind a ref stamp, so a repeat read of an unchanged conflicting PR starts no git process. Includes the per-OS inode files. |
| AO #9539 | `52ef33303` | CDC triggers so every stored change the PR summary shows emits `pr_updated` naming the session: extend `pr_cdc_update`; new triggers on `pr_details`, `pr_reviews`, `pr_comment`. |
| AO #9407 | `08f96aaaf` | The renderer refreshes the PR summary only for the session an event names, and id-only events stop invalidating every card's `session-scm-summary` and `kept-artifacts`. |
| AO #10575 | `65d20040b` | In `frontend/src/renderer/lib/event-transport.ts`, batch flushes with TanStack `notifyManager.batch`, route terminal-title events through the scheduled flush, and coalesce remote-host bursts. |

Migration rules for #9539 (decided by Delegient's repo rules):

- Create migrations with `npm run migration:create -- <name>`, never with
  upstream's file names or timestamps, and append each version to
  `shippedMigrations` in `migrate_burned_versions_test.go`.
- One migration is enough unless a split is needed for correctness. The
  upstream follow-up migration (`pr_comment_location_cdc`) exists only for
  databases that ran the first one, which no Delegient database did; fold it
  in.
- Each trigger column must exist in Delegient's schema. Upstream's third
  migration (`pr_check_url_cdc`) belongs to a later upstream feature; port it
  only if Delegient has the column it watches.
- Every PR summary field that exists in Delegient's schema must emit a
  session-named `pr_updated` when it changes. A field missing from the schema
  cannot change, so #9407 needs no fallback refresh for it (builder check, my
  call).
- Update the trigger fingerprint in `timestamp_fence_test.go` and regenerate
  with `npm run sqlc` if queries change.

### PR 2: interface (`perf/67-interface`)

| Upstream | Commit | What to port |
| --- | --- | --- |
| AO #9522 | `e42eac440` | Chat streaming: memoize the composer's inline props and callbacks so `memo(ChatComposer)` holds; memoize timeline rows and activity rows per turn; keep object identity for unchanged rows in conversation merges; skip Cloud queries for sessions resolved locally. |
| AO #9638 | `f0e8ae31f` | Rewrite `:has()` rules in `styles.css` that end in a bare tag or `[data-slot]` to target their own class or a rare attribute; add the `has-selector-targets.test.ts` guard; after a local send, read only the conversation tail. Skip the Quick Details part. |
| AO #9492 | `87a9bd2ad` | Replace `html:has()`/`body:has()` rules with document attributes; hover-intent delay on sidebar previews; mount hover cards and context menus only when open; hoist per-row mutations into one context; narrow the unread selector; freeze idle hidden browser tabs after 60 s; pause side-chat polling while hidden. |
| AO #10815 | `61a113b9d` | Sidebar hover: `data-preview-lit` instead of `:has(...:hover)`; debounce marquee distance updates; preview cards with `live={false}`; extend `style-invalidation.test.ts` to forbid `:has(...:hover)`. Port only the `Sidebar.tsx` side. |
| AO #10512 | `09e9e29a6` | Window resize: debounce native chrome sync, deduplicate zoom messages, skip unchanged bounds in `window-composition.ts`; coalesce renderer resize measurements; `contain` on the sidebar section scroller. |
| AO #10028 | `73a874936` | Renderer CPU: stop query hooks spreading results; memoize the shell layout; `:has(:focus-visible)` → `data-focus-visible-within` kept by a small helper; spin a wrapping span, not the SVG; per-dot keyframes for the lattice loader; transform-based shimmer for the working label. Skip Quick Details, Cloud and `SessionMarkerGlyph` parts. |
| AO #10569 | `18f9a815d` | Mirror window hidden/inactive onto `<html>`; pause all animations when hidden and decorative infinite ones when inactive; skip 1 s elapsed-time renders while hidden; on-demand main-process timers instead of fixed 1 s intervals. Skip Cloud parts. |

Order inside PR 2 (shared files: `styles.css`, `ChatWorkspace.tsx`,
`useSessionPreviewHover.ts`): chat (#9522, #9638), then sidebar (#9492,
#10815), then window and desktop (#10512, #10028, #10569). Tasks run in
series.

## Validation

- Each port keeps or adds the upstream tests that apply, renamed to
  Delegient terms; existing suites stay green.
- PR 1: Go race tests for `storage/sqlite`, `service/session` and the CDC
  tests; a test that a PR title, review or comment change emits one
  `pr_updated` naming its session; `event-transport.test.ts`; `npm run sqlc`
  and `npm run api` leave no drift.
- PR 2: `style-invalidation.test.ts` and the new `has-selector-targets` guard
  pass against Delegient's `styles.css`; typecheck, typecheck:e2e and the
  full vitest suite pass; the renderer smoke suite passes.
- No new screenshot tests; the existing renderer smoke suite plus a manual
  check in the real desktop app cover the look (builder check, my call).
  Manual check, light and dark: sidebar hover,
  spinners, working shimmer, lattice loader, chat send in a long chat.
- Measurement: where the repo's performance harness
  (`frontend/scripts/performance-web.mjs`, `e2e/performance`) covers a
  change, run it A/B against `main` and report the numbers in the PR.
  Do not invent numbers; say what was not measured.

## Left to the builder

- How each idea maps onto Delegient's code when the upstream target was
  renamed or reshaped, as long as behavior and look stay the same.
- Test names and file placement, following existing patterns.
- Splitting or merging tasks within a PR.
