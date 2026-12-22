# #102 Workflow Changes tab = the session's Files view — Implementation Plan

**Goal:** The workflow panel's Changes tab shows the same files/changes view as the session inspector (toolbar, per-file actions, mark as reviewed), keeps the reviewer's line comments, works from the PR when the worktree is gone, and the comment composer is no longer transparent.

**Spec:** GitHub issue #102.

## Global constraints

- Read `DESIGN.md` before any UI change; build from `components/ui/*`.
- Code, names and commits in English; every new visible string in the 10 locales under `frontend/src/renderer/i18n/`.
- No new behavior beyond #102. Never read `.env` values.
- Tests: `cd frontend && npx vitest run --config vite.renderer.config.ts <files>`; `cd frontend && npm run typecheck`.

## Review focus

1. A worker file opened in the center from the orchestrator's workflow must read the WORKER's workspace, never the orchestrator's same-path file.
2. A comment written from the workflow (panel or center tab) goes to the worker session, never the orchestrator.
3. PR mode (no worktree): no action that needs local files is clickable; each disabled one says why.
4. Reviewer comments on lines outside the shown hunks are still visible.
5. "Mark as reviewed" on a PR file un-marks when its patch changes.

## Tasks

### Task 1 — Composer surface (bug)
Files: `components/WorkspaceDiffView.tsx` (~803), `components/diffs/WorkspaceReviewPane.tsx` (~888).
`bg-group` has no Tailwind mapping, and the file-header popover forces `bg-transparent`. Give the composer an opaque surface per DESIGN.md (flyout/popover surface with its border/shadow). Test: the composer form/popover carries the opaque surface class.

### Task 2 — Center tabs can belong to another session
Files: `components/FileContentPane.tsx` (`FileOpenOptions.sessionId?`), `lib/session-file-tabs.ts` (key includes a foreign session id), `components/SessionView.tsx` (`openCenterFile`, `CenterFileOpenRequest`, render `request.sessionId ?? sessionId`, file menus), the session file workspace component (comments of a foreign tab go to that session).
Tests: a foreign tab and a same-path own tab coexist; the foreign tab reads with the foreign id; its comments post to the foreign session.

### Task 3 — Review pane: reviewer comments and static patches
Files: `components/diffs/WorkspaceReviewPane.tsx`, `components/SessionFileExplorer.tsx` (pass-through only).
- `reviewerComments?: readonly LineComment[]` rendered inline through CodeView annotations (reuse `CommentBox` look from `workflow/panel/FileDiffPane.tsx`); comments outside the hunks listed under the file header; included in the item cache keys.
- `staticPatches?` mode: files and patches given by the caller (GitHub hunks need synthesized headers), no workspace queries; viewed fingerprint = hash of the patch.
Tests for both.

### Task 4 — WorkerChangesTab uses the session view
Files: `components/workflow/panel/WorkerChangesTab.tsx` (+ test), `WorkerPanel.tsx`, `WorkflowDetailPanel.tsx`, `WorkflowTab.tsx`, one line in `SessionView.tsx` to thread `onOpenFile`.
- Worktree present: `SessionFileExplorer` with the worker's session id and branch, `onOpenFile` that opens a center tab with `sessionId: worker`, reviewer comments passed in; full height.
- PR mode: the "from PR #N" note + "View on GitHub", the review pane in static mode, collapse/expand all and split like the session; Files, edit, open-in-editor and open-diff-in-center disabled with the reason.
- Remove `ChangedFileList`/`FileDiffPane`/`CommitPicker` only if nothing else uses them.
