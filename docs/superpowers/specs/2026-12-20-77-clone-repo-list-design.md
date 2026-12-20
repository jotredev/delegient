# Clone one or several repositories from your GitHub account (#77)

## Intent

Today "Clone a Git repository" only takes a pasted URL, one repository at a
time. The person wants to pick repositories from their GitHub account (their
own, their organizations' and the ones they collaborate on) and clone several
at once, without copying URLs.

A picker already exists (`GitHubRepoPicker`): it uses the signed-in `gh`
account and lists the user's repositories, organization repositories and
collaborations, and searches all of GitHub. It is single-select and only shown
on the first run (`CloneRepositoryDialog`: `showRepoPicker = firstRun &&
gh.hasGitHub`). GitHub sign-in also exists only on the first run
(`FirstRunGitHubStep`: installs `gh` if missing and runs `gh auth login` in an
embedded terminal).

## Goals

- The regular clone dialog (not first run) shows a **visible list** of the
  account's repositories with a search box, one checkbox per repository.
- Several repositories can be checked and cloned in one go into the chosen
  destination folder. Each becomes its own project.
- A pasted URL is still possible, for repositories outside GitHub or not
  listed.
- Without `gh` or without a signed-in account, the dialog offers to set it up
  from there, and the URL field keeps working meanwhile.
- A repository that is already a project is shown as such and cannot be
  checked.

## Non-goals

- The first-run onboarding keeps its current single-repository picker and flow.
- Remote hosts: cloning onto a remote host keeps today's URL input. The list
  comes from the local `gh`, and the host may lack credentials for private
  repositories (call made while writing this up).
- The mobile app.
- Grouping the selected repositories into one multi-repo workspace (the
  existing "Workspace" option covers that).
- Per-project configuration after cloning (the setup wizard, #18).
- Cloning in parallel.

## Anti-goals

- Cloning one repository must behave exactly as today: same validation, same
  Git-preparation and blocked steps, same tracker-intake sheet, same errors.
- A failure in one repository must not stop or undo the others.
- No repository is cloned twice into the same project.

## Approaches

- **A. Extend the existing clone dialog and repeat the single-repository flow
  for each selected repository, one after another (chosen).** It reuses the
  clone preparation, validation and project creation in `CreateProjectFlow`
  that already work and are tested.
- **B. A new daemon endpoint that clones a batch.** Rejected: it duplicates
  the per-repository flow on the backend and adds API surface for no user gain.
- **C. Clone the selected repositories in parallel.** Rejected: Git credential
  prompts and progress would interleave, for a small time saving.

UI: the person chose a **list visible in the dialog** over a dropdown with
checkboxes, because the selection is visible at a glance.

```
Clone repositories
[Search repositories…                 ]
 [x] jotredev/delegient          lock
 [ ] jotredev/forge614
 [x] my-org/api
 [ ] my-org/web          Already a project
 ...
Not listed? Paste a URL: [            ]
Destination: ~/delegient/projects  [Choose]
                      [Clone 2 repositories]
```

## Design

### Dialog (`CloneRepositoryDialog`, regular mode)

- When `gh` is installed and signed in: the list replaces the single URL input.
  - The user's own repositories load once (as `preloadGitHubRepos` does today)
    and filter instantly as the user types. From two characters, a GitHub-wide
    search adds results below, debounced, as the current picker does.
  - Each row: owner avatar, `owner/name`, lock icon when private, checkbox. The
    list scrolls; it is not cut to 12 rows.
  - The user's own list is fetched with pagination (`gh api --paginate`) so
    accounts with more than 100 repositories see all of them. A failed load is
    told apart from an empty list: it shows an error with a retry action.
  - While the GitHub state is still being checked, the list shows its loading
    state. The `gh` checks (`useSystemRequirementsGate`,
    `useGitHubAuthRequirement`) run whenever the regular dialog opens.
  - Checked repositories stay checked while the search changes, and the count
    is shown on the main button ("Clone 2 repositories"; one repository keeps
    today's label).
- Below the list: a field to paste a URL. A valid URL is added to the
  selection as its own checked row.
- When `gh` is missing or not signed in: a short notice with the action to set
  up GitHub, reusing what `FirstRunGitHubStep` does (install `gh`, run
  `gh auth login` in the embedded terminal). The action swaps the dialog body
  to that setup view, with a back button; on success it returns to the list.
  The URL field stays usable meanwhile. Once signed in, the list appears
  without reopening the dialog.
- Destination folder: unchanged (default `~/delegient/projects`, remembered
  choice).
- A repository is "already a project" when a local single-repository project
  has the same canonical repository (`canonicalRepo`, `owner/name`, compared
  case-insensitively), or when its target folder is an existing project path
  (today's check). It shows a muted "Already a project" label and its checkbox
  is disabled. Repositories inside workspace projects do not count: cloning
  one as its own project is valid. The dialog receives what it needs from its
  callers (today it only gets `existingProjectPaths`).
- Pasted URLs get today's checks: format and repository name on entry, and the
  destination check (`checkDestination`) when cloning.

### Cloning (`CreateProjectFlow`)

- **One repository selected:** exactly today's flow.
- **Several selected:** clone them one after another. Each one goes through the
  same clone preparation, validation and project creation as a single clone.
  The batch should not drive the single flow's state machine in a loop (which
  closes the dialog on success); extract a per-repository "clone, validate,
  create" step that both paths can use, keeping the single path's behavior.
  - Before starting, two selected repositories that would land in the same
    folder (`a/api` and `b/api`) are flagged: the second one is not cloned and
    is reported. A target folder that already exists and is not a project is
    reported too; the batch does not offer "use existing" (the single flow
    still does).
  - Progress in the dialog: "Cloning 2 of 5: owner/name" plus the current
    clone's progress.
  - A repository that can be created directly is created right away, with the
    same values the single flow uses when no sheet is shown. When tracker
    intake is enabled, batch projects are created without intake (as when the
    setting is off); it can be set later in project settings. Call made while
    writing this up, so the batch also works for people with intake on.
  - A repository whose clone fails, or that needs Git preparation, or is
    blocked, is not created. Its folder is kept if it was cloned, and it is
    listed at the end with the reason.
  - Cancel aborts the clone in progress (as today's Cancel does) and skips the
    rest. Projects already created stay.
  - After the batch, the app behaves as after creating the last project.
  - At the end: a summary listing what was created and what needs attention
    (with the folder path and reason). If everything was created, the dialog
    closes as it does today after a single clone.

### Rules

- All visible text goes through the i18n system, in the 10 locales.
- Follow `DESIGN.md` and use `components/ui` primitives (`Checkbox`, `Input`,
  `Button`, `Pressable`); no raw buttons.
- Light and dark themes.

## Constraints

- Code, branches and commits in English; app UI in English (translations via
  i18n).
- No change to the daemon API unless the existing endpoints cannot express it.

## Notes for the builder

- "Behaves exactly as today" for one repository refers to the clone pipeline
  (preparation, validation, Git-preparation and blocked steps, intake sheet,
  errors). The URL input itself is replaced by the list and the paste field in
  regular mode, so tests that target `#cloneRepositoryUrl` need updating; the
  first-run and remote-host dialogs keep it.

## Left to the builder

- Component split (for example a new list component next to
  `GitHubRepoPicker`, or extending it) and state shape.
- Exact copy and i18n keys.
- How the summary is laid out inside the dialog.
