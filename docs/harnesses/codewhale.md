# Codewhale Adapter

Delegient supports Codewhale v0.10.0 and newer as an interactive Terminal UI worker
and orchestrator. Install the user-owned `codewhale` (or `codew`) executable
from [Hmbown/Codewhale](https://github.com/Hmbown/Codewhale) and keep it on
`PATH`; Delegient does not run a remote-shell installer.

Fresh sessions use an explicit workspace, skip the onboarding screen, and disable
implicit resume. Delegient sends the initial task to the interactive TUI after startup;
Codewhale's `--prompt` mode exits after one response. Delegient maps its
default and accept-edits modes to Codewhale's `on-request` approval policy,
auto to `auto`, and bypass-permissions to Codewhale's explicit `--yolo` mode.
Model overrides are passed through `--model`, and the picker is populated from
`codewhale models --json`. The default selection shown in the picker is
Codewhale's own runtime-effective model, resolved from the same provider and
model configuration a launched session would use via `codewhale model
resolve`; a configured model missing from the catalog is appended as the
default rather than reporting no model.

Auth readiness reads `codewhale auth status` for the active provider's
credential source and reports a present credential as `configured`. It then
runs `codewhale doctor --probe-api`, Codewhale's own live authenticated
connectivity check, and reports `authorized` only when that check passes; an
offline, rejected, or errored probe keeps the `configured` result.

Delegient places its private standing instructions in the ignored, Delegient-owned workspace
rule `.codewhale/rules/ao-agent-orchestrator.md`. It refuses to overwrite a
foreign file at that path. The instructions are never sent as a user message.

For lifecycle tracking, Delegient creates a per-session managed overlay under
`DELEGIENT_DATA_DIR/agent-runtime/codewhale/sessions/<session>/`. The overlay contains
only Codewhale's `[lifecycle_outbox]` configuration, so the user's ordinary
configuration and hooks remain active. It writes to a per-session JSONL outbox
and posts the same events to the loopback daemon with Delegient's current runtime
generation in the URL. Delegient ignores Codewhale's internal subagent events and does
not claim permission-blocked detection.

Delegient refuses the launch when Codewhale already has a managed configuration source
because replacing it would violate administrator or user policy. Delegient does not
set `CODEWHALE_HOME`; authentication, configuration, trust, and native sessions
remain in the user's normal Codewhale profile.

The lifecycle stream persists Codewhale's `sess_*` native ID. Restore uses only
that exact identity:

```bash
codewhale --workspace <workspace> --skip-onboarding --resume <sess_id>
```

Codewhale Chat, reviewer support, TUI/Chat handoff, and first-class nested-agent
sessions are not part of this integration.
