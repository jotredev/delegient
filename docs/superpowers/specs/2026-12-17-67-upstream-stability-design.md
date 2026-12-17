# #67 stage 2: stability fixes from AO

Issue: [#67](https://github.com/jotredev/delegient/issues/67), second stage. Stage 1
(performance) shipped as #68 and #69; its design is
`docs/superpowers/specs/2026-12-16-67-upstream-performance-design.md`.

## Intent

Bring the stability fixes AO made after our fork point (merge-base `e5370dab7`,
2026-11-30) that make day-to-day local use of Delegient less fragile: a Send button
that never unsticks, chat agent processes that outlive their daemon, error noise when
the app quits mid-turn, and PR CI that stops updating. A full merge of AO is not viable
(539 conflicting files), so each fix is re-implemented by idea on Delegient's code and
validated here.

## Goals

- **Send never stays stuck** after switching chats while a send is in flight (AO #9488).
- **Orphaned chat hosts stop**: a detached chat host whose daemon is gone exits instead
  of running forever (AO #10881).
- **Clean quit**: quitting the desktop app while turns are running records them as
  interrupted/cancelled, not failed, and the chat shows that calmly (AO #9502).
- **PRs stay current**: PRs whose CI comes from commit statuses (Vercel, CircleCI,
  Buildkite, status bots) keep being re-read after the first poll (AO #9618).

## Non-goals

- **AO #10691** (go-sdk v1.9.1 for `ao-mcp` memory) is dropped: Delegient does not
  depend on `github.com/modelcontextprotocol/go-sdk`; AO added it with its connectors
  feature, which is newer than our fork point. Decided with the person on 2026-12-17.
- AO #9539 already shipped in #68.
- Anything outside these four fixes: prompt cuts (AO #10831, #10890), Cloud, mobile,
  AO telemetry, new features.

## Anti-goals

- No change to agent prompts or instructions.
- No change to Delegient's redesign: UI follows `DESIGN.md` and existing components and
  tokens, not AO's markup.
- No react-query version other than the pinned one below (5.105.2+ regresses tests).

## Approaches

1. **Re-implement each fix by idea on Delegient (picked).** Same method as stage 1:
   read the AO change, apply its idea to our code, keep or adapt its tests. Works with
   our rebrand and redesign, and keeps each change reviewable.
2. Cherry-pick the AO commits. Rejected: #9502 and #10881 already conflict, and AO
   commits carry AO naming and attribution trailers we must not ship.
3. Merge AO main. Rejected: 539 conflicting files.

## Delivery

Two PRs, like stage 1 (the person approved this split):

- **PR 1, daemon** (branch `fix/67-daemon-stability`): AO #10881, AO #9618, and the
  backend part of AO #9502. Also carries this design and the plan.
- **PR 2, interface** (branch `fix/67-interface-stability`): AO #9488 and the UI part of
  AO #9502.

The PRs touch disjoint files and can be built in parallel. Workers implement; the
orchestrating session reviews each task; one independent final review per PR.

## The fixes

### AO #10881: stop chat hosts that lost their daemon (PR 1)

Source: `5e75564c5`, `backend/internal/adapters/chatdriver/persistenthost/host.go`
(applies cleanly to Delegient; only the test file conflicts).

- A host with no controller attached stops when its descriptor (`host.json`) is missing
  or holds another host's token, or after **30 minutes** detached. An attached host
  never stops for this reason. Check interval 5 s (a package var so tests can shorten it).
- The host removes its descriptor and its lock file on exit only when they are still
  its own (descriptor token / lock PID match), so a newer host's files survive.
- Tests: port AO's `host_test.go` cases onto Delegient's test file.

### AO #9618: re-read PRs past unchanged guards once a sync cursor exists (PR 1)

Source: `79fe5b40e`, `backend/internal/observe/scm/observer.go` (applies cleanly).

- The `DefaultPRMaxAge` backstop runs for every open PR except the one case terminal
  reconciliation owns (a GitHub PR missing from a listing that ran), named once in
  `leftToTerminalReconciliation` and used by both the backstop and reconciliation.
- Merged and closed PRs skip the max-age read.
- Tests: AO's `observer_test.go` cases.

### AO #9502: quit-time turn cancellation (PR 1 backend, PR 2 UI)

Source: `f14497655`.

Backend (PR 1):
- ACP driver: a prompt that ends with code `-32800`, or with an SDK-made internal error
  whose data says `context canceled`, is **interrupted**, not failed. Delegient lacks
  the `-32800` half: it came in AO #9468 (`ed403eff5`, 58 lines), which #9502 builds on,
  so it is ported together with this part.
- Chat service: `TerminateAll` (explicit desktop quit) marks each owner controller as
  quitting; a quitting controller settles its owned work with a new store method
  `CleanupOwnedControllerWorkForQuit`: running turns become `interrupted`, queued turns
  never promoted become `cancelled`, both with empty error and `completed_at` set.
  Queued turns held for an in-progress account move (`policy = 'drain'`, phase not
  terminal) are left alone. New sqlc query plus `npm run sqlc`; no migration.
- Ordering mirrors AO exactly (my call): `TerminateAll` marks every owner controller
  as quitting before it tears them down, and the quitting controller runs the quit
  cleanup in place of its normal owned-work cleanup, so a late `-32800` from the driver
  cannot record the turn as failed.
- `CleanupOwnedControllerWorkForQuit` keeps the same generation fencing and ownership
  checks as the existing `CleanupOwnedControllerWork`, with its own sqlc statement, as
  AO did (my call).
- Tests: AO's driver, controller and store tests, adapted.

UI (PR 2), in `frontend/src/renderer/components/chat/ChatTimelineItems.tsx`:
- A turn cancelled at quit, and an ACP `-32603` error whose SDK shape says the context
  was cancelled, show as stopped with the label **"Stopped before finishing"**, not as
  an error.
- Other ACP protocol errors show a short summary: a leading `Internal error:` prefix is
  dropped, and the bare `Internal error` / `Request failed` get a plain summary; the raw
  detail goes in a collapsed **"Technical details"** disclosure.
- Visible text is hardcoded English, like the file's existing labels ("Stopped when the
  session ended"): `ChatTimelineItems.tsx` is in `deferredLocalizationFiles` in
  `i18n/renderer-coverage.test.ts`, so the chat surface is not localized yet and no
  locale JSON changes. The two labels above are the only new copy; any other new
  visible text is shown to the person before it ships.
- The UI keys off turn states that already exist (`interrupted`, `cancelled`) and the
  ACP error shape, not on anything PR 1 adds, so PR 2 does not wait for PR 1. Follow
  AO's diff of this file for the exact conditions, adapted to how Delegient already
  renders those states (my call).
- Styling uses Delegient's existing chat components and tokens per `DESIGN.md`; check
  light and dark.

### AO #9488: Send stuck after switching chats mid-send (PR 2)

Source: `783126a85`. Root cause: `KeepRecentAlive` hides recent chats inside React 19
`<Activity mode="hidden">`; in `@tanstack/query-core` 5.101.0 a `MutationObserver`
detached while hidden never re-attaches, so a send that settles while hidden leaves
`isPending` true forever.

- Pin `@tanstack/react-query` to exactly **`5.105.0`** in `frontend/package.json`
  (update the lockfile with npm). Its `@tanstack/query-core` moves with it to 5.105.0;
  the other TanStack packages (router, virtual, router-plugin) are unrelated and stay.
- `SessionForkControls.tsx`: move the `inFlight` reset from the per-call `mutate`
  callback to the mutation's own `onSettled`, since per-call callbacks are skipped
  while unsubscribed.
- Stop/interrupt: Delegient's `hooks/useConversation.ts` (around line 2017) calls
  `interrupt.mutate(..., { onSuccess, onError })`, the same per-call pattern AO's commit
  fixes in `useConversationCommands`. Switch it to `mutateAsync(...)` with the same
  `releaseStop` handling, so Stop does not stay "stopping" when the interrupt settles
  while the chat is hidden. Required, not optional (my call).
- Tests: AO's `useConversation`, `SessionForkControls` and `AwakeControl` tests, adapted.

## Constraints

- Never any AI attribution in commits, PRs or merge messages; strip AO's
  `Co-authored-by`/`Co-Authored-By` trailers.
- Code, branches and commits in English; replies to the person in Spanish.
- App state only under `~/.delegient`.
- Run `npm run sqlc` after query changes and confirm no drift; `npm run api` if any API
  shape changes (none expected).

## Validation

- PR 1: `go build`, `go vet`, golangci-lint (`GOOS=linux`), `-race` tests for
  `persistenthost`, `observe/scm`, `adapters/chatdriver/acp`, `service/chat`,
  `storage/sqlite/store`.
- PR 2: renderer vitest suite, `npm run typecheck`, `npm run typecheck:e2e`; renderer
  smoke specs touching chat; visual check of the stopped/technical-details states in
  light and dark.

## Left to the builder

How to adapt each AO test to Delegient's fixtures (including the `persistenthost` test
helpers); exact placement of the new store method and query.
