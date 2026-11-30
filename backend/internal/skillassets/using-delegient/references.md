# Quick Reference

Natural-language-to-command mappings for common Orchestrator tasks.

| You want to... | Command |
|---|---|
| Show me this webpage / open this page | `delegient preview "<url>"` |
| Start an existing configured dev app | `delegient preview start [configuration]` |
| Check or stop the worker's managed dev app | `delegient preview status` / `delegient preview stop` |
| Show this Markdown or HTML file without a server | `delegient preview "<workspace-path>"` |
| Hand off a newly created artifact (any file type) | `delegient artifact add "<path>"`; it renders in the Artifacts tab, so do not `delegient preview` it |
| Inspect and verify this webpage as the agent | `delegient browser open "<url>"`, then `delegient browser snapshot` |
| Drive the shared remote browser on a self-hosted host (`DELEGIENT_AGENT_BROWSER_URL` set) | Read [commands/browser-remote.md](commands/browser-remote.md); `delegient browser get url`, `delegient browser snapshot` |
| Click or fill a page element | `delegient browser snapshot`, then `delegient browser click <ref>` or `delegient browser fill <ref> "<text>"` |
| Check frontend runtime failures | `delegient browser errors` and `delegient browser console` |
| Diagnose a request/API/CORS/auth/redirect failure when normal page evidence is insufficient | `delegient browser network start`, reproduce once, then `delegient browser network stop` |
| Check network capture without enabling it | `delegient browser network status` or `delegient browser network list` |
| Open the user's real Chromium debugging surface | `delegient browser devtools open` |
| Close the shared DevTools window when explicitly requested | `delegient browser devtools close` |
| Capture the page | `delegient browser screenshot [path]` |
| Spawn a worker on issue N | `delegient spawn --project <p> --issue N --name "<=100 chars>" --prompt "..."` |
| Message a running agent | `delegient send --session <id> --message "..."` |
| Kill a session | `delegient session kill <id>` |
| List sessions | `delegient session ls` |
| Set up Orchestrator for a new user | Choose the repository, then run `delegient setup --path <repo> --json`; see [commands/setup.md](commands/setup.md) |
| Register a repo as a project | `delegient project add --path <abs-path> --name <name>` |
| List projects | `delegient project ls` |
| Check installed agent harnesses and readiness | `delegient agent ls --refresh` |
| Start on, or move a session to, another Claude Code or Codex account | `delegient account ls`, then `delegient spawn --account <id>` or `delegient account switch <session> <id>`; see [commands/account.md](commands/account.md) |
| Save a repetitive agent task or exact command as a Cue | `delegient cue list --json`, then `delegient cue create --name "..." --prompt "..."` or `--command "..."` |
| Rename a worker session (not the orchestrator) | `delegient session rename <id> "<name>"` |
| Restore a killed session | `delegient session restore <id>` |
| Clean up terminated sessions | `delegient session cleanup` |
| Make a Docker container this session starts survive Orchestrator cleanup | `docker run --label ao.session=$DELEGIENT_SESSION_ID --label ao.spare=true ...` |
| See a session's details | `delegient session get <id>` |
| Set up a VM or headless machine so it shows up on the user's devices | Read [commands/remote-host.md](commands/remote-host.md); install over SSH, then `delegient remote-host link` |
| Open the desktop app | `delegient start` |
| Check the daemon is up | `delegient status` |
| Run health checks | `delegient doctor` |
| Clear the preview panel | `delegient preview clear` |
| List orchestrator sessions | `delegient orchestrator ls` |
| Attach a PR you just opened | `delegient session claim-pr "$DELEGIENT_SESSION_ID" <pr-url> --no-takeover` right after `gh pr create`, unless it already shows on your session |
| Claim an existing PR for the current session | `delegient session claim-pr <pr-ref>` (`DELEGIENT_SESSION_ID`) |
| Claim an existing PR for another session | `delegient session claim-pr <id> <pr-ref>` |
| Merge a pull request | `delegient pr merge <pr-number> --url <pr-url> --expected-head-sha <sha>` |
| Resolve pull-request review threads | `delegient pr resolve-comments <pr-number> [comment-id...]` |
| Submit a code review verdict | `delegient review submit <session-id> --run <run-id> --verdict approved` |
| Get an independent / adversarial review of a worker's implementation PR | `delegient review trigger` (inside the owning worker), or `delegient review trigger <worker-session-id>` |
| Review someone else's PR | Spawn or use a normal review-only worker without claiming the target PR; submit the requested provider review directly |
| Inspect, cancel, or rerun a review | `delegient review ls [session-id]`, `delegient review cancel [session-id]`, or `delegient review trigger [session-id] --rerun` |
| Configure a project's default branch or model | `delegient project set-config <id> --default-branch <branch> --model <model>` |
| Bring a repository's Conductor scripts, run actions, env, or prompt over | Read [commands/conductor.md](commands/conductor.md); then `delegient project set-config` and `delegient cue create` |
| Import or continue an existing Claude Code, Codex, or other supported agent session from a terminal | Read [commands/import.md](commands/import.md). Use **Settings → Harness → agent → Import** |
| Import projects from a legacy Orchestrator install | `delegient import --dry-run` (preview), then `delegient import -y` |
