# Delegient CLI

The `delegient` CLI is a thin Go/Cobra client for the local Delegient daemon.
It opens the desktop app and discovers, inspects, or stops its daemon through the
loopback HTTP surface and the `running.json` handshake. It must not open SQLite
directly or call runtime, workspace, tracker, or agent adapters in-process.
Two offline exceptions work without the daemon: `delegient triage` resolves agent
executables and launches a local agent, and `delegient import` reads a legacy install
into the database while the daemon is stopped. Both are described below.

When using the CLI directly from a shell, make sure the daemon is running first
by opening the desktop app, running `delegient serve`, or running `delegient service install`. Product commands such as
`delegient agent ls` and `delegient spawn` call the loopback daemon and will fail with a
"daemon is not running" error if no `running.json` points at a live process. From
a source checkout, build and run the local binary explicitly, for example:

```bash
cd backend
go build -o ./bin/delegient ./cmd/delegient
./bin/delegient agent ls
```

## Current commands

Product commands use daemon HTTP routes. The offline `delegient triage` and `delegient import` commands are the exceptions. Run `ao <command>
--help` for the authoritative flag shape.

### Daemon control

| Command                       | Purpose                                                                                                                           |
| ----------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `delegient start`                    | Open the desktop application, downloading a release if necessary; the app supervises its daemon.                                                                        |
| `delegient stop`                     | Gracefully stop the daemon via loopback `POST /shutdown` after verifying daemon identity.                                         |
| `delegient serve` / `--json`         | Reuse the daemon serving this data dir, or start the hidden `delegient daemon` detached (headless, no `DELEGIENT_OWNER`) and wait for `/readyz`; `--foreground` runs or watches it in process. |
| `delegient service install/status/uninstall` | Keep `delegient serve --foreground` running as a launchd user agent (macOS) or systemd user unit (Linux); never needs sudo. |
| `delegient setup` / `--json` | One-command setup: the `delegient serve` start path, `POST /api/v1/agents/readiness/ensure` + `POST /api/v1/agents/{id}/probe` (fix from `GET /api/v1/agents/auth-plans`), `GET /api/v1/system/github-auth`, `POST /api/v1/projects` (or reuse; `PUT /api/v1/projects/{id}/config` for a no-remote default branch), and `delegient task start` with `--start`. Exit 0 ready, 10 needs a person, 1 failed, 2 usage, 3 task waiting on the user, 4 task submitted but the wait ended first (queued or interrupted; do not resend). `--check`/`--dry-run` write nothing. |
| `delegient status` / `--json`        | Report daemon state from `running.json`, process liveness, `/healthz`, and `/readyz`.                                             |
| `delegient doctor` / `--json`        | Check config, data directory, DB-file presence, daemon state, `git`, and (on Darwin/Linux) `tmux`; on Windows conpty is built in. |
| `delegient completion <shell>`       | Generate completions for `bash`, `zsh`, `fish`, or `powershell`.                                                                  |
| `delegient version` / `delegient --version` | Print build metadata.                                                                                                             |
| `delegient daemon`                   | Run the daemon in the foreground (normally supervised by the desktop app or an OS service manager).                               |
| `delegient remote-host status/enable/disable` | Inspect or toggle this machine's authenticated remote listener through the local daemon. |
| `delegient remote-host link` | Add this machine to your Delegient account by signing in from another device; it then gets a fixed address. |

For a self-hosted machine, use the [host setup command](../self-hosted-remote.md)
to install the daemon with its Claude Chat runtime and start the OS user
service. With `cloudflared` installed, setup `--tunnel` calls `delegient remote-host
enable --tunnel-only`: its authenticated listener binds only to loopback. At a
terminal it then runs `delegient remote-host link`; otherwise, or when the sign-in
does not finish, it prints the host ID, address, and a one-time pairing code for
**Settings → Remote hosts** on another desktop. Direct
`delegient remote-host enable --tunnel` keeps both LAN and Cloudflare access for users
who deliberately want both. Check `delegient remote-host status` when the HTTPS
address is ready.
Running `enable` again prints the current details and a new pairing code
without rotating the password. `delegient remote-host pair` prints another code,
`delegient remote-host devices` lists and revokes paired devices, and
`delegient remote-host require-device-credentials on` stops accepting the password. The LAN
listener uses plain HTTP; do not publish its port directly to the internet.
Cloudflare terminates tunnel TLS and can see its traffic. Until the machine is
linked to an account, by `delegient remote-host link` or a signed-in desktop adding
it, it uses a quick tunnel whose address changes on restart; once linked, it
moves to a fixed address.

`delegient remote-host link` prints a sign-in link and a QR code, then waits up to 5
minutes. Open the link on any device, check that it shows the same code, and
sign in: the machine joins that Delegient account, every device signed in to it lists
the machine within about 30 seconds, and the machine keeps none of the sign-in.
`--label` sets the name devices show (default: the name the account already
has for the machine, else the hostname); `--no-qr` prints only the link. On a
LAN-only listener it adds a Cloudflare tunnel, as `enable --tunnel` does. Run
it again to move the machine to another account. An agent
without a terminal runs it in the background and reads its output; see
[Set up a VM as an agent](../self-hosted-remote.md#set-up-a-vm-as-an-agent).

### Report a problem

`delegient triage` collects bounded, redacted diagnostics and opens Claude Code
or Codex to draft a report. It works with the daemon down and never starts it.
Files go under `$DELEGIENT_DATA_DIR/triage` when set, otherwise `~/.delegient/triage`.
After the agent exits, review the text and answer `[y/N]` before posting.
See the [command reference](../../backend/internal/skillassets/using-ao/commands/triage.md).

### Import from a legacy install

`delegient import` reads the old flat-file store (`~/.agent-orchestrator`, or `--from`)
read-only and copies its projects and per-project settings into the current
database. Stop the daemon first; it refuses to run while one is live. `--dry-run`
reports the plan without writing, `--yes` skips the prompt, and `--json` prints
the report. Re-running skips rows that already exist.

### Product commands

| Command                             | Daemon route                                   |
| ----------------------------------- | ---------------------------------------------- |
| `delegient project add`                    | `POST /api/v1/projects`                        |
| `delegient project ls`                     | `GET /api/v1/projects`                         |
| `delegient project get <id>`               | `GET /api/v1/projects/{id}`                    |
| `delegient project set-config <id>`        | `PUT /api/v1/projects/{id}/config`             |
| `delegient project rm <id>`                | `DELETE /api/v1/projects/{id}`                 |
| `delegient agent ls`                       | `POST /api/v1/agents/readiness/ensure` (`display`) |
| `delegient agent ls --refresh`             | `POST /api/v1/agents/refresh` (forced checks) |
| `delegient account ls`                     | `GET /api/v1/agents/accounts`                  |
| `delegient account default <account-id>`   | `POST /api/v1/agents/accounts/{id}/default`    |
| `delegient account show [<session-id>]`    | `GET /api/v1/agents/accounts/sessions/{id}`    |
| `delegient account switch <session-id> <account-id>` | `PUT /api/v1/agents/accounts/sessions/{id}`; `--wait` polls `GET /api/v1/sessions/{id}/interface-transition` |
| `delegient automation create/list/get/update/delete/runs` | `POST/GET/PATCH/DELETE /api/v1/automations` |
| `delegient cue create/list`                | `POST/GET /api/v1/projects/{id}/cues`         |
| `delegient spawn`                          | Targeted launch ensure, then `POST /api/v1/sessions` |
| `delegient session ls`                     | `GET /api/v1/sessions` plus per-session PR summaries; shows branch, PR, CI, review, unresolved threads, activity, and age. |
| `delegient session get <id>`               | `GET /api/v1/sessions/{id}`. `--transcript N` also reads `GET /api/v1/sessions/{id}/conversation` for chat sessions on the local daemon. |
| `delegient session interrupt <id>`         | `POST /api/v1/sessions/{id}/conversation/interrupt` |
| `delegient session kill <id>`              | `POST /api/v1/sessions/{id}/kill`              |
| `delegient session restore <id>`           | `POST /api/v1/sessions/{id}/restore`           |
| `delegient session exit-agent <id>`        | `POST /api/v1/sessions/{id}/exit-agent`        |
| `delegient session resume-agent <id>`      | `POST /api/v1/sessions/{id}/resume-agent`      |
| `delegient session rename <id> <name>`     | `PATCH /api/v1/sessions/{id}`                  |
| `delegient session cleanup`                | `POST /api/v1/sessions/cleanup`                |
| `delegient session delete <id>`            | `DELETE /api/v1/sessions/{id}?keepArtifacts=true`; artifact files stay, view only, on the Artifacts page. `--delete-artifacts` drops `keepArtifacts` so they are deleted too. |
| `delegient session history [<id>]`        | `GET /api/v1/sessions/{id}/history`; turns newest first, defaulting to the current session. |
| `delegient session top`                    | `GET /api/v1/sessions` and `GET /api/v1/usage/sessions/memory`; memory per live session. |
| `delegient session claim-pr [<id>] <pr-ref>` | `POST /api/v1/sessions/{id}/pr/claim`        |
| `delegient session fork <id> [--check]` | `POST /api/v1/sessions/{id}/fork`             |
| `delegient session switch <id> [agent]` / `--from <agent> [agent]` `[--model <m>] [--effort <e>] [--permission <p>] [--force] [-m <text>]` | `--from` lists via `GET /api/v1/sessions?active=true`; each switch is `POST /api/v1/sessions/{id}/provider-switch`, then `POST /api/v1/sessions/{id}/send` for `-m` |
| `delegient orchestrator ls`                | `GET /api/v1/orchestrators`                    |
| `delegient send`                           | `POST /api/v1/sessions/{id}/send`              |
| `delegient task start "<brief>"`           | `POST /api/v1/agents/{id}/probe`, then `POST /api/v1/orchestrators` and `POST /api/v1/sessions/{id}/conversation/messages` (or `/send` for a TUI orchestrator); `--worker` uses `POST /api/v1/orchestrators/delegate`. Exit 0 started, 1 failed or timed out, 2 usage error, 3 waiting on the user, 4 `--wait` ran out while still queued (do not resend). |
| `delegient task status/wait <task-id>`     | `GET /api/v1/sessions/{id}` and `GET /api/v1/sessions/{id}/conversation` (paged with `beforeSequence`); a sign-in fix comes from `GET /api/v1/agents/auth-plans`. |
| `delegient report ...`                     | `POST /api/v1/reports`                         |
| `delegient preview [url]`                  | `POST /api/v1/sessions/{id}/preview`           |
| `delegient preview clear`                  | `DELETE /api/v1/sessions/{id}/preview`         |
| `delegient preview start/status/stop`      | `POST/GET/DELETE /api/v1/sessions/{id}/preview/server` |
| `delegient artifact add <path>...`         | `POST /api/v1/sessions/{id}/artifact-registrations` |
| `delegient render <file.html>`             | `POST /api/v1/sessions/{id}/renders` (`/renders/check` validates first) |
| `delegient pane ls/split/run/read/send/close/interrupt/remove/ungroup/focus` | `/api/v1/sessions/{id}/panes`, `/panes/input`, `/panes/output` |
| `delegient device setup/status`            | `POST /api/v1/devices/setup`, `GET /api/v1/devices` |
| `delegient device open/install/launch/close` | `/api/v1/sessions/{id}/device` and `/device/{action}`; Developer mode only |
| `delegient search [query]`                 | `GET /api/v1/search/sessions`; `--index-status` and `--reindex` use `/search/index-status` and `/search/reindex` |
| `delegient dev import-projects`            | `POST /api/v1/dev/import-projects`             |
| `delegient browser ...`                    | `GET /api/v1/browser/status`, `POST /api/v1/browser/commands` |
| `delegient browser chrome status\|setup\|remove` | `GET`, `POST`, `DELETE /api/v1/browser/chrome` |
| `delegient hooks <agent> <event>`          | `POST /api/v1/sessions/{id}/activity` (hidden) |

`delegient agent ls` asks the daemon to ensure display readiness, then prints the
existing table or legacy JSON projection. The daemon alone decides whether a
native check is needed. `--refresh` is a deprecated compatibility flag that
forces fresh installation and authentication checks before printing.

`delegient spawn` resolves project context in this order: explicit `--project`,
`DELEGIENT_PROJECT_ID`, `DELEGIENT_SESSION_ID` (by fetching the current session from the
daemon), then the current working directory matched against registered project
paths. If `DELEGIENT_SESSION_ID` is set but the session cannot be fetched, pass
`--project` explicitly. Use `delegient spawn --standalone --agent <agent> --name
<name>` to launch a worker in a Delegient-managed plain directory without resolving
or registering a project. Standalone sessions do not support orchestrator,
branch, issue, or PR-claim options.

A spawned session's permission mode is `--permission` when given, otherwise
the project's setting for the role (`<role>.agentConfig.permissions`, then
`agentConfig.permissions`). A spawn from another session in the same project
may request an equal or stricter mode, but cannot exceed the project setting.
When the project sets none, an orchestrator's own approval mode is its worker's
ceiling and default.
Other spawns without a permission setting default to `auto`. An Unreal Agent
spawn with no permission set at any level defaults to `bypass-permissions`;
an implicit Unreal spawn is refused if the project or parent ceiling is stricter.
A Chat spawn whose harness offers only the `default` mode defaults to `default`
when neither the spawn nor project sets a permission.

`delegient session claim-pr <pr-ref>` attaches a PR to the current worker by reading
`DELEGIENT_SESSION_ID`. From an orchestrator or external shell, pass the target
explicitly with `delegient session claim-pr <session-id> <pr-ref>`. The explicit form
remains supported for backward compatibility and cross-session coordination.

To review someone else's PR, claim it as a review:
`delegient session claim-pr <pr-ref> --no-takeover --review`, or
`delegient spawn --claim-pr <pr-ref> --no-takeover --review`. Before the claim, the CLI
turns off the session's automatic CI and review-comment fixing
(`PATCH /api/v1/sessions/{id}/auto-inject-ci` and `.../auto-inject-review`) and
its native auto-review (`PUT /api/v1/sessions/{id}/auto-review`), so the session
gets none of the PR's CI failures, merge conflicts, or review comments. These
switches cover every PR the session owns; if the claim is refused, the CLI puts
them back. `--review` implies `--no-takeover`, so it never takes the PR from a
session that is working on it. To take the PR over, run `delegient session claim-pr <pr-ref> --review=false`,
which turns CI and review-comment fixing back on.

Both `delegient session claim-pr` and `delegient spawn --claim-pr` claim ownership metadata
only. The claim step does not check out a branch or change HEAD, so
`branchChanged: false` renders as `checkout: not performed; workspace unchanged`
without asserting that HEAD matches the provider PR. `delegient session claim-pr --json`
preserves that field; `spawn` has no JSON mode. Verify the branch and HEAD before
editing or pushing. Automatic checkout is deferred until exact-head verification,
takeover, concurrent provider changes, and worktree preservation can be handled
together.

`delegient report` persists a worker-originated coordination claim before reporting
success. `--note` and free-form text are each limited to 1000 characters.
Checkpoints, free-form messages, and output-only reports batch until
another flush or the first report's one-hour fallback. The first `--done`
report opens a five-minute settlement window. Delegient tries to deliver the batch about 15
seconds after no other worker of the project is still working, and at the
latest when the window closes. `--needs-input` delivers
immediately without interrupting current orchestrator work. `--stuck` requests
an interrupt at most once per worker every three minutes and coalesces equal
repeats. Reports route to the active project orchestrator at each attempt and
remain pending when none is active. Delegient never spawns an orchestrator to deliver
a report.

Scheduled delivery and exact same-turn user-message piggyback use Chat's
durable semantic message boundary. Supported TUIs acknowledge delivery only
after their native prompt hook reports acceptance of the exact durable batch
identity. A successful terminal write is never acknowledgement. Reports remain
pending for TUI adapters that cannot expose this semantic boundary.

`GET /api/v1/reports?projectId=<id>` is the read-only persisted report
projection. Consumers such as Project Summary can read ordered report facts
and outputs through it without claiming, acknowledging, waking, or interrupting
delivery.

If `--agent` / `--harness` is omitted, `delegient spawn` uses the resolved project's
`worker.agent` config. Before spawning, the CLI performs one targeted launch
ensure. It fails early for unsupported or definitely missing harnesses and
warns-but-continues for unauthorized or unknown observations; daemon session
creation repeats launch validation and native launch remains authoritative.
`--skip-agent-check` suppresses only the CLI warnings and early check, never the
daemon validation.

Standalone spawns require `--agent` because there is no project configuration
from which to resolve a default harness.

`delegient spawn --output artifact` marks a worker whose deliverable is a file rather
than a pull request. The daemon persists the kind with the session and adds an
artifact-delivery section to the worker's system prompt, including after
restore and agent switching. It does not change derived status or the Kanban
column: the session shows artifact output once a file exists in its artifact
directory. Any other value exits 2; the API rejects unknown `requestedOutput` values
with `400 INVALID_REQUESTED_OUTPUT`.

`delegient preview` resolves its session from the `DELEGIENT_SESSION_ID` environment variable
(it is meant to run inside a session), not a flag. With no argument it
autodetects an `index.html` in the session workspace. Relative file targets are
resolved from the session workspace root, regardless of the shell's current
directory, and served through Delegient's confined loopback preview origin. Absolute
paths and `file://` URLs must resolve inside that workspace; explicit HTTP and
HTTPS targets remain regular browser URLs.

`delegient preview start [configuration]` loads `.delegient/launch.json` from the session
workspace, starts that exact command under a session-owned supervisor, selects
or records its loopback port, waits for readiness, and opens application
targets in the Browser panel. `status` reports bounded recent logs and `stop`
terminates the managed process tree. Multiple configurations must be selected
by name; Delegient does not assign confidence scores to arbitrary localhost servers.
This is an optional, reusable project configuration, not a prerequisite for
preview. Agents must not create it automatically. Static HTML and Markdown use
the direct file preview and must not cause package-manager scaffolding,
dependency installation, or a development server to be introduced.

Agents do not open artifacts with `delegient preview`. A deliverable registered with
`delegient artifact add` appears in the session's Artifacts tab whatever its file type.
The tab previews supported formats; an unsupported binary file shows that it
can't be previewed. When it is registered while you are viewing a running
session, the desktop also opens that tab on it, unless you are watching a live
page in Browser or reviewing Files, where it badges the Artifacts tab and shows
a notice with an Open button instead; an artifact registered before you opened
the session, or in a terminated session, waits in the Artifacts tab. `delegient
preview` is for workspace pages and running apps, or an artifact the user
explicitly asks to see in the Browser panel. Supporting assets must not replace
an active application preview.

`delegient browser` also resolves its target from `DELEGIENT_SESSION_ID`, but controls the
session-owned live Electron browser rather than only setting its preview URL.
The target-isolated command set includes `status`, `open`, `snapshot`, `click`,
`dblclick`, `focus`, `fill`, `type`, `press`, `hover`, `scroll`,
`scrollintoview`, `drag`, `select`, `check`, `uncheck`, `get`, `highlight`,
`unhighlight`, `tabs`, `tab new`, `tab select`, `tab close`, `frame`, `dialog`,
`wait`, `screenshot`, `network start/status/list/stop/clear`, `console`, and
`errors`. The native engine is bound internally; there is no second command or
connection setup. Logical tab IDs remain stable for the session, and allowed popups
become Delegient browser tabs rather than separate OS-browser windows. The Delegient desktop
app must be open because Electron owns the `WebContentsView`.
References from a snapshot are invalidated after navigation or DOM replacement;
they are also invalidated when changing tabs. Take another snapshot when a
command reports `STALE_REFERENCE`.
Browser waits cover load completion, text or selector appearance and
disappearance, URL matching, fixed delays, and a configurable DOM-stability
window for HMR-driven verification.
Temporary browser profiles are isolated per worker. Named profiles persist and
can be reused across sessions, intentionally sharing cookies and storage.
Profile selection does not broaden the session authorization on browser commands.
Network capture is disabled by default and must be started explicitly. It is
scoped to the active tab at start time, expires after 60 seconds by default
(maximum 300), retains at most 200 in-memory entries, and is cleared with the
tab/session. Captured data is metadata-only: request and response bodies are
never read, sensitive headers are omitted, and URL credentials, fragments, and
query values are redacted.

`go run .` in `backend/` remains a compatibility wrapper around the daemon.

Merge a tracked PR with its full URL and the head SHA you reviewed:

```bash
delegient pr merge 42 --url https://github.com/acme/widgets/pull/42 --expected-head-sha <sha>
```

Both flags are required. The URL identifies the repository, and the daemon
rejects the request if the tracked or provider head has changed. A rejected
head must be reviewed again before retrying with a new SHA.

### Orchestrator issue flow

An issue normally takes one worker and one PR to the default branch, which
closes it. Only when it splits into at most 3 independent parts does the
orchestrator open sub-issues, an issue branch and a draft final PR with `gh`;
there is no separate command to create them. Two commands, used in that case,
are guarded by the daemon and only an orchestrator session may run them (the CLI
sends `DELEGIENT_SESSION_ID` as the caller):

```bash
# Merge a worker's sub-PR into its issue branch with a merge commit.
delegient pr merge-sub 51 --url https://github.com/acme/widgets/pull/51 --expected-head-sha <sha>

# Merge the default branch into the issue branch of the final PR (never a rebase).
delegient pr sync 50 --url https://github.com/acme/widgets/pull/50 --expected-head-sha <sha>
```

`merge-sub` merges only when CI ran and passed at that exact head, the PR has no
conflicts, and no AO review of it is running or asked for changes on that head.
A part of a workflow plan needs no review (any other sub-PR also needs an
approval): a split issue is reviewed once, on its final PR, which the
orchestrator requests with `delegient review trigger`. It never merges into the
default branch (an orchestrator calling `delegient pr merge` on a PR that
targets it gets `ORCHESTRATOR_DEFAULT_BRANCH_FORBIDDEN` too). Error codes:

| Code | Status | Meaning |
|---|---|---|
| `ORCHESTRATOR_DEFAULT_BRANCH_FORBIDDEN` | 403 | The PR targets the project's default branch. |
| `SUB_PR_NOT_ORCHESTRATOR` | 403 | The caller is not the orchestrator of the PR's project. |
| `SUB_PR_AUTO_MERGE_OFF` | 409 | The project merges sub-PRs by hand. |
| `SUB_PR_NO_CHECKS` | 409 | No check ran on the sub-PR; a person merges it. |
| `SUB_PR_NOT_READY` | 409 | CI not passed, conflicts, unresolved human comments, a review running or requesting changes, or a missing approval outside a workflow plan. |
| `SUB_PR_BASE_NOT_ISSUE_BRANCH` | 400 | The PR does not go from a branch into an issue branch. |
| `SYNC_CONFLICTS` | 409 | The sync hit conflicts; a sync worker resolves them. |
| `SYNC_SUBPRS_PENDING` | 409 | Ready sub-PRs still target the issue branch; merge them first. |
| `SYNC_NOT_FINAL_PR` | 400 | The PR does not target the default branch. |

PR actions are available through `delegient pr merge`, `delegient pr merge-sub`,
`delegient pr sync` and `delegient pr resolve-comments`. Review actions are available through `delegient review ls`,
`delegient review trigger` (also `execute` and `restart`), `delegient review cancel` (also
`stop`), and `delegient review submit`.

## Configuration

The CLI and daemon share the same environment-driven config:

| Var                   | Default              | Purpose                                                                                        |
| --------------------- | -------------------- | ---------------------------------------------------------------------------------------------- |
| `DELEGIENT_PORT`             | `3001`               | Loopback daemon port.                                                                          |
| `DELEGIENT_RUN_FILE`         | `~/.delegient/running.json` | PID/port handshake.                                                                            |
| `DELEGIENT_DATA_DIR`         | `~/.delegient/data`         | SQLite data directory.                                                                         |
| `DELEGIENT_REQUEST_TIMEOUT`  | `60s`                | REST request timeout.                                                                          |
| `DELEGIENT_SHUTDOWN_TIMEOUT` | `10s`                | Graceful shutdown cap. Also scales how long a new daemon waits for the data dir (8x + 18s, plus the installer wait). |
| `DELEGIENT_INSTALLER_SHUTDOWN_TIMEOUT` | about `285s` | How long the daemon waits at shutdown for an agent CLI install or update it started to stop and clean up. Never less than `DELEGIENT_SHUTDOWN_TIMEOUT`. A new daemon on the same data directory waits for this too. Tests set it low. |
| `DELEGIENT_KEEP_DAEMON`      | unset (off)          | Keep the desktop app's daemon running after the window closes; stop only via `delegient stop`. (fork) |
| `DELEGIENT_DISABLE_GPU`      | unset (off)          | Skip Chromium hardware acceleration; escape hatch for broken Linux GPU drivers.                |

The primary daemon always binds `127.0.0.1`. Connect Mobile is a separate,
opt-in authenticated listener; see [network boundaries](../architecture.md#multi-listener-architecture-loopback--lan).

## Manual smoke test

```bash
cd backend
go build -o /tmp/delegient ./cmd/delegient

tmp=$(mktemp -d)
export DELEGIENT_RUN_FILE="$tmp/running.json"
export DELEGIENT_DATA_DIR="$tmp/data"
export DELEGIENT_PORT=3037

/tmp/delegient status --json
/tmp/delegient doctor
/tmp/delegient daemon &
# In another shell with the same DELEGIENT_* values, after /readyz succeeds:
/tmp/delegient status --json
/tmp/delegient stop
/tmp/delegient status --json
rm -rf "$tmp"
```

## Adding new commands

Add a product command only when a daemon HTTP route owns the corresponding
mutation/read; the CLI must call that route rather than reimplementing daemon
behavior. `delegient events ...` (over the CDC/SSE endpoint) is not exposed yet even
though its backend route exists.

Do not port old in-process TypeScript CLI behavior that mixed command handling
with storage and runtime implementation details.

### Claiming workspace PRs

Workspace projects can claim a PR/MR on their root origin or any registered
child repository origin. Use the child's full PR/MR URL: numbers still resolve
against the root's canonical repository or origin, and a root without a remote
cannot resolve numbers. Check registered children with `delegient project get <id> --json`.
Unregistered repositories are rejected even if a checkout has an additional Git
remote for them. `canonicalRepoURL` requires a valid root origin; it is not a
workspace child allowlist. Scratch projects cannot claim PRs.

For automatic attribution, workspace sessions recorded on a bare branch such as
`orchestrator/ws-1` or `orchestrator/ws-1-2` can use hyphen siblings
(`orchestrator/ws-1-fix` or `orchestrator/ws-1-2-fix`) in registered
repositories. Sessions created before the `orchestrator/` prefix keep their
`ao/` branches, and the same rule applies to them. Keep the entire recorded branch,
including collision suffixes. Exact and stacked branches and `/root` slash
siblings remain supported. Matching prefers the most specific owner and leaves
ambiguous ownership for explicit claiming. Custom branches and single-repository
projects do not gain hyphen-sibling ownership.

### Claiming upstream PRs from a fork

The registered origin remains the checkout and push repository. An optional
`canonicalRepoURL` in project config explicitly authorizes one upstream repository
for PR claims. Git remotes, including a remote named `upstream`, never grant claim
permission automatically. Both identities must have the same provider and host;
claims match the entire namespace and repository, including GitLab subgroups.

For a project with no other config:

```bash
delegient project set-config my-project \
  --canonical-repo-url https://github.com/my-org/my-repo
```

`set-config` flags change only the fields they name, so this also works for an
existing configured project. `--config-json` replaces the whole config; to use it,
read `delegient project get my-project --json`, preserve its `project.config` fields, add
`canonicalRepoURL`, and submit the complete object. The same object is accepted
by `PUT /api/v1/projects/{id}/config` as `{"config": {...}}`.
Use an HTTPS repository URL, without a PR/MR suffix, credentials, query, or fragment.
Self-managed GitLab URLs and nested namespaces are supported. Explicit ports
are preserved and must match too; `gitlab.example.com:8443` is a different
authority from `gitlab.example.com`.

Both `delegient session claim-pr 42` and `delegient spawn --claim-pr 42` resolve numbers against
canonical when configured, otherwise origin. A full PR/MR URL may name either
identity. Unrelated repositories and different hosts/providers remain rejected.
Removing `canonicalRepoURL` restores origin-only claims. This does not unlink PRs
already claimed or move existing worktrees. Repository identity is read at claim
time, so existing sessions need no restart or duplicate project.

Migration 0126 adds an empty canonical identity to existing non-NULL config JSON
where absent, preserving all other settings and any explicit canonical value.
NULL configs retain their defaults. No Git discovery runs during migration, and
no earlier migration is modified. Downgrading preserves config data; older
versions do not support canonical claims and may drop this field when saving
project settings.
