# Clone one or several GitHub repositories (#77) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** In the regular "Clone a Git repository" dialog, pick one or several repositories from the signed-in GitHub account in a visible list and clone them one after another, each into its own project.

**Architecture:** The main process lists the account's repositories with pagination. A new list component replaces the URL input in the regular (local, not first-run) dialog. A small batch runner repeats the existing per-repository pipeline (prepare clone, validate, create project) for each selected repository, sequentially. One selection still goes through today's single flow.

**Tech Stack:** Electron main (Node), React 19 + TypeScript, TanStack Query, i18next, Vitest + Testing Library.

**Spec:** `docs/superpowers/specs/2026-12-20-77-clone-repo-list-design.md`

## Global Constraints

- App UI text in English, through i18next, with keys added to all 10 locale files in `frontend/src/renderer/i18n/` (`de en es fr ja ko …`: every `*.json` there).
- Follow `DESIGN.md`; build from `components/ui` (`Checkbox`, `Input`, `Button`, `Pressable`); never a raw `<button>` outside `components/ui/`. Light and dark themes.
- No daemon API change.
- First-run dialog (`firstRun`) and remote-host dialog (`remote`) keep today's single URL input / single picker and flow.
- One selected repository behaves exactly as today's clone pipeline (validation, Git-preparation and blocked steps, intake sheet, errors).
- Code, branches and commits in English. No AI attribution in commits or PRs.

## Review Focus

- `gh` missing or signed out → the dialog shows the GitHub setup action and the paste-URL field still clones (Task 5 test).
- Selection survives typing a new search (checked repos not in the current results stay selected and counted) (Task 3 test).
- A project whose canonical repo differs only in case from the listed repo is still "Already a project" (Task 2 + Task 3 tests).
- Cancel during a batch: created projects stay, the in-progress clone's folder is released (kept on disk, not owned), the rest are skipped (Task 4 test).
- Listing fails (network, `gh` error) → error with Retry, never "no repositories" (Task 1 + Task 3 tests).

---

### Task 1: Paginated repository listing in the main process

**Files:**
- Create: `frontend/src/main/github-repos.ts`
- Create: `frontend/src/main/github-repos.test.ts`
- Modify: `frontend/src/main.ts:4261-4306` (move `GitHubRepoRow`, `GitHubRepoSummary`, `listGitHubRepos` out; the `app:listGitHubRepos` handler calls the new module)

**Interfaces:**
- Produces: `export type GitHubRepoSummary = { fullName: string; description: string; isPrivate: boolean; url: string; avatarUrl: string }`
- Produces: `export async function listGitHubRepos(query: string, run: (args: string[]) => Promise<string>): Promise<GitHubRepoSummary[]>` — **rejects** when `gh` fails (today it returns `[]`). The IPC contract (`app:listGitHubRepos`, preload type) is unchanged; a rejection reaches the renderer as a rejected `invoke`.

- [ ] **Step 1: Write the failing tests** in `github-repos.test.ts`:
  - `lists every page of the account's repositories`: `run` receives `["api", "--paginate", "user/repos?per_page=100&sort=pushed&affiliation=owner,collaborator,organization_member", "--jq", ".[]"]` and returns 150 JSON lines (one compact object per line: `full_name`, `description`, `private`, `html_url`, `url`, `owner.login`); expect 150 results, `url` = `html_url`, `isPrivate` from `private`, `avatarUrl` = `https://github.com/<owner>.png?size=40`.
  - `searches GitHub when a query is given`: `run` receives `["search", "repos", "--limit", "30", "--json", "fullName,description,isPrivate,url,owner", "--", "acme"]` (query trimmed, cut to 100 chars) and parses the JSON array as today.
  - `rejects when gh fails`: `run` rejects → `listGitHubRepos("")` rejects.
  - `skips rows without a name or URL` and blank lines.
- [ ] **Step 2:** Run `npx vitest run --config vite.renderer.config.ts src/main/github-repos.test.ts` — FAIL (module missing).
- [ ] **Step 3:** Implement `listGitHubRepos` in `github-repos.ts` (move today's mapping; for the empty query parse one JSON object per non-empty line). In `main.ts` the handler passes a `run` that calls `execFileAsync("gh", args, { env: daemonEnv(), timeout: 30000, maxBuffer: 16 * 1024 * 1024 })` after `ensureShellEnv()` and returns `stdout`.
- [ ] **Step 4:** Run the test file — PASS. Run `npm run typecheck` — clean.
- [ ] **Step 5:** Commit `feat(clone): list every GitHub repository the account can reach`.

### Task 2: Repositories that are already projects

**Files:**
- Create: `frontend/src/renderer/hooks/useClonedRepositories.ts`
- Create: `frontend/src/renderer/hooks/useClonedRepositories.test.tsx`

**Interfaces:**
- Produces: `export function useClonedRepositories(enabled: boolean): ReadonlySet<string>` — lowercase `owner/name` of every **local** `single_repo` project, from the project detail's `canonicalRepo`, else its `repo` (both `owner/name`). Lists projects with `GET /api/v1/projects`, then reads details with `useQueries` using the same query key and staleTime as `useProjectAvatars` (`["project", id]`, `30_000`) so the cache is shared. Workspace and scratch projects are ignored. Errors yield an empty set.
- Produces: `export function repositoryKey(fullNameOrUrl: string): string | null` — `owner/name` lowercased from `owner/name`, `https://github.com/owner/name(.git)` or `git@github.com:owner/name(.git)`; `null` otherwise.

- [ ] **Step 1: Write the failing tests:**
  - `repositoryKey`: `"Acme/App"` → `"acme/app"`; `"https://github.com/Acme/App.git"` → `"acme/app"`; `"git@github.com:acme/app.git"` → `"acme/app"`; `"https://gitlab.com/a/b"` → `null`.
  - hook: projects `[single_repo p1 (canonicalRepo "Acme/App"), single_repo p2 (repo "me/tool", no canonicalRepo), workspace p3 (repo "x/y")]` → set `{"acme/app", "me/tool"}`; `enabled=false` → empty set and no request.
- [ ] **Step 2:** Run `npx vitest run --config vite.renderer.config.ts src/renderer/hooks/useClonedRepositories.test.tsx` — FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run — PASS.
- [ ] **Step 5:** Commit `feat(clone): know which GitHub repositories are already projects`.

### Task 3: Repository list with checkboxes

**Files:**
- Create: `frontend/src/renderer/components/GitHubRepoList.tsx`
- Create: `frontend/src/renderer/components/GitHubRepoList.test.tsx`
- Modify: `frontend/src/renderer/components/GitHubRepoPicker.tsx` (export a shared loader)
- Modify: all `frontend/src/renderer/i18n/*.json` (new `createProject.repoList.*` keys)

**Interfaces:**
- Consumes: `repositoryKey` (Task 2). The `listGitHubRepos` bridge (rejects on failure after Task 1).
- Produces (in `GitHubRepoPicker.tsx`): `export function loadGitHubRepos(): Promise<Repo[]>` — same module cache as `preloadGitHubRepos`, but **rejects** on failure and clears the cache so a retry refetches. `preloadGitHubRepos` keeps its current never-rejecting behavior for the first-run picker.
- Produces: `export type SelectedRepo = { url: string; fullName: string | null }` (fullName `null` for a pasted non-GitHub URL).
- Produces: `export function GitHubRepoList(props: { disabled?: boolean; selected: readonly SelectedRepo[]; onChange: (next: SelectedRepo[]) => void; clonedRepos: ReadonlySet<string> }): JSX.Element`

Behavior: search box filters the own list instantly (name or description); from 2 characters a debounced (400 ms) GitHub search appends results not already shown (as the picker does). Scrollable rows: avatar, `owner/name`, lock when private, `Checkbox`. Rows whose `repositoryKey` is in `clonedRepos` show a muted "Already a project" and a disabled checkbox. Selected repos not in the current results stay selected. Below the list, a paste field: a valid `https?://`, `git@` or `ssh://` URL plus Enter/"Add" appends it checked (no duplicates by `repositoryKey` or exact URL). Loading state while loading; on rejection an error line and a "Retry" `Button` that calls `loadGitHubRepos()` again.

- [ ] **Step 1: Write the failing tests** (mock `aoBridge.app.listGitHubRepos`):
  - `checks several repositories` → `onChange` called with both `SelectedRepo`s in click order.
  - `keeps the selection while searching`: select `acme/app`, type `tool`, `acme/app` row hidden, a later check of `me/tool` yields `[acme/app, me/tool]`.
  - `marks repositories that are already projects`: `clonedRepos = new Set(["acme/app"])`, listed as `Acme/App` → text "Already a project", checkbox disabled.
  - `adds a pasted URL`: type `https://gitlab.com/a/b.git` + Enter → `onChange([{ url: "https://gitlab.com/a/b.git", fullName: null }])`; pasting it again adds nothing.
  - `shows an error with retry when listing fails`: bridge rejects → error text and "Retry"; bridge then resolves → rows shown; never shows the empty-list text on failure.
- [ ] **Step 2:** Run `npx vitest run --config vite.renderer.config.ts src/renderer/components/GitHubRepoList.test.tsx src/renderer/components/GitHubRepoPicker.test.tsx` — new tests FAIL, picker tests PASS.
- [ ] **Step 3:** Implement; add i18n keys to all 10 locales.
- [ ] **Step 4:** Run the same command — PASS. Run `npx vitest run --config vite.renderer.config.ts src/renderer/i18n` — PASS.
- [ ] **Step 5:** Commit `feat(clone): pick several repositories from a visible list`.

### Task 4: Batch clone runner

**Files:**
- Create: `frontend/src/renderer/lib/clone-batch.ts`
- Create: `frontend/src/renderer/lib/clone-batch.test.ts`

**Interfaces:**
- Consumes: `SelectedRepo` (Task 3), `repositoryNameFromGitUrl` (`CloneRepositoryDialog.tsx`).
- Produces:
  ```ts
  export type CloneBatchOutcome =
    | { repo: SelectedRepo; status: "created" }
    | { repo: SelectedRepo; status: "skipped"; reason: "same_folder" | "cancelled" }
    | { repo: SelectedRepo; status: "needs_attention"; path: string | null; message: string };
  export type CloneBatchStepResult = { status: "created" } | { status: "needs_attention"; path: string | null; message: string };
  export function sameFolderConflicts(repos: readonly SelectedRepo[]): Set<string>; // URLs whose target folder name repeats an earlier repo's (case-insensitive)
  export async function runCloneBatch(
    repos: readonly SelectedRepo[],
    step: (repo: SelectedRepo, signal: AbortSignal) => Promise<CloneBatchStepResult>,
    options: { signal: AbortSignal; onProgress: (index: number, total: number, repo: SelectedRepo) => void },
  ): Promise<CloneBatchOutcome[]>;
  ```
  Sequential. Conflicting repos get `skipped/same_folder` without calling `step`. A `step` that throws becomes `needs_attention` with the error message and `path: null`. Once `signal` aborts, the current `step` receives the aborted signal and every remaining repo is `skipped/cancelled`. Outcomes keep the input order. `onProgress` index is 1-based among repos actually attempted.

- [ ] **Step 1: Write the failing tests:**
  - `clones each repository in order` (3 repos, all `created`, `onProgress` calls `(1,3,…)`, `(2,3,…)`, `(3,3,…)`).
  - `keeps going after a failure` (2nd step throws `"auth failed"` → `needs_attention`, 3rd still `created`).
  - `skips a repository that lands in the same folder` (`a/api`, `b/api` → second `skipped/same_folder`, `step` called once).
  - `stops after cancel`: abort during the 2nd step → 1st `created`, 2nd whatever its step returned, 3rd `skipped/cancelled`.
- [ ] **Step 2:** Run `npx vitest run --config vite.renderer.config.ts src/renderer/lib/clone-batch.test.ts` — FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run — PASS.
- [ ] **Step 5:** Commit `feat(clone): run a batch of clones one after another`.

### Task 5: Clone dialog in regular mode

**Files:**
- Modify: `frontend/src/renderer/components/CloneRepositoryDialog.tsx`
- Modify: `frontend/src/renderer/components/CloneRepositoryDialog` tests (create `CloneRepositoryDialog.test.tsx` if none) and update tests that target `#cloneRepositoryUrl` in regular mode (`CreateProjectFlow.test.tsx`, `Sidebar.test.tsx`)
- Modify: all `frontend/src/renderer/i18n/*.json`

**Interfaces:**
- Consumes: `GitHubRepoList`, `SelectedRepo` (Task 3); `CloneBatchOutcome` (Task 4); `WithGitHubState`, `GitHubSetupPanel` (`FirstRunSteps.tsx`).
- Produces new optional props on `CloneRepositoryDialog`:
  - `clonedRepos?: ReadonlySet<string>`
  - `onContinueBatch?: (repos: SelectedRepo[], destinationParent: string) => void`
  - `batch?: { index: number; total: number; repo: SelectedRepo } | null` (progress while a batch runs)
  - `batchOutcomes?: CloneBatchOutcome[] | null` (summary when it finished with anything not created)
  - `onCancelBatch?: () => void`, `onCloseSummary?: () => void`

Behavior, only when `!firstRun && !remote && onContinueBatch`: the body is wrapped in `WithGitHubState`. `hasGitHub` → `GitHubRepoList` replaces the URL input. `needsSetup` → a short notice with a "Set up GitHub" `Button` that swaps the body to `GitHubSetupPanel` (back button returns; `onReady` returns to the list), plus the `GitHubRepoList`'s paste field alone so a URL still clones. `!known` → the list's loading state. Destination field unchanged. Main button: one selected → today's `onContinue({ remoteUrl, destinationParent, targetPath })` path (same label); several → `onContinueBatch` with label "Clone N repositories". While `batch` is set: "Cloning {{index}} of {{total}}: {{name}}" plus today's progress line and a Cancel calling `onCancelBatch`. With `batchOutcomes`: a summary listing created repos and, for each other outcome, the repo, reason and folder path; a Close button calls `onCloseSummary`.

- [ ] **Step 1: Write the failing tests:**
  - `shows the repository list when GitHub is ready` (mock gh state ready) — no `#cloneRepositoryUrl` input; list rows visible.
  - `clones several repositories` — check two → button "Clone 2 repositories" → `onContinueBatch([a, b], "~/delegient/projects")`.
  - `one repository uses the single flow` — check one → `onContinue` called with its URL and target path; `onContinueBatch` not called.
  - `offers GitHub setup when gh is missing` — "Set up GitHub" visible; paste a URL → button enabled → `onContinue` with that URL.
  - `shows batch progress` (`batch={{index:2,total:5,repo}}`) → "Cloning 2 of 5: acme/app"; Cancel → `onCancelBatch`.
  - `shows the summary` with one `needs_attention` (path `/x/api`, message `auth failed`) → both visible.
  - `first run and remote keep the URL input` — `firstRun` and `remote` render `#cloneRepositoryUrl` as today.
- [ ] **Step 2:** Run `npx vitest run --config vite.renderer.config.ts src/renderer/components/CloneRepositoryDialog.test.tsx` — FAIL.
- [ ] **Step 3:** Implement; i18n keys in all 10 locales.
- [ ] **Step 4:** Run the dialog, `CreateProjectFlow`, `Sidebar`, `GitHubRepoPicker` and i18n tests — PASS. `npm run typecheck` — clean.
- [ ] **Step 5:** Commit `feat(clone): choose repositories from your GitHub account when cloning`.

### Task 6: Run the batch from the project flow

**Files:**
- Modify: `frontend/src/renderer/components/CreateProjectFlow.tsx`
- Modify: `frontend/src/renderer/components/CreateProjectFlow.test.tsx`

**Interfaces:**
- Consumes: `runCloneBatch`, `CloneBatchOutcome`, `CloneBatchStepResult` (Task 4); `useClonedRepositories` (Task 2); dialog props (Task 5); existing `usePreparedClone` (`prepare`, `cleanup`, `complete`, `current`, `cancel`), `validateImportFolder`, `loadAgentDefaults`, `onCreateProject`.
- Produces: `cloneRepositoryStep(repo, destinationParent, signal): Promise<CloneBatchStepResult>` inside the flow: `prepare(url, destinationParent, setCloneProgress)` → `validateImportFolder(path, "project", hostId)` → if `isValid` and `nextStep` is not `prepare_git`/`error`: `onCreateProject({ path, clonePreparationId, ...(await loadAgentDefaults()) })` (no tracker intake) then `complete()` → `created`. Otherwise `cleanup()` (keeps the checkout, releases ownership) → `needs_attention` with `importValidationMessage(validation)` and the path. Errors after `prepare` succeeded also `cleanup()`. Abort maps to today's cancelled message.

Behavior: pass `clonedRepos={useClonedRepositories(cloneDialogOpen && !hostId)}` and `onContinueBatch` only when `!firstRunClone && !hostId`. `onContinueBatch` stores the destination as `LAST_CLONE_DESTINATION_KEY` like today, runs `runCloneBatch` with an `AbortController` (Cancel aborts it and calls `preparedClone.cancel()`), feeds `batch` progress, then: all created → close the dialog as after a single clone; otherwise show `batchOutcomes` and keep created projects. The single `prepareClone` path is untouched.

- [ ] **Step 1: Write the failing tests** (existing flow test harness):
  - `clones several repositories into separate projects` — two repos, both validate as ready → `onCreateProject` called twice with each path and `clonePreparationId`, dialog closes.
  - `reports a repository that needs Git preparation and keeps going` — first validates `prepare_git` → cleanup called with `keepCheckout: true`, not created; second created; summary shows the first with its path.
  - `cancel keeps created projects and skips the rest`.
  - `batch creates projects without tracker intake when intake is enabled` — settings `trackerIntakeEnabled: true` → `onCreateProject` input has no `trackerIntake`, no sheet shown.
  - `a single repository still uses today's flow` — existing single-clone tests stay green.
- [ ] **Step 2:** Run `npx vitest run --config vite.renderer.config.ts src/renderer/components/CreateProjectFlow.test.tsx` — new tests FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run the full renderer suite `npx vitest run --config vite.renderer.config.ts` — PASS; `npm run typecheck` and `npm run typecheck:e2e` — clean.
- [ ] **Step 5:** Commit `feat(clone): clone several repositories into separate projects`.

### Task 7: Final checks

- [ ] Renderer smoke: `CI=true npx playwright test --grep "@T0|@P0"` — PASS (known local flakes rerun alone).
- [ ] Visual check of the regular clone dialog in light and dark (list, selection, already-a-project row, setup notice, progress, summary) against `DESIGN.md`; temporary screenshots deleted afterwards.
