# Pi

Delegient supports Pi in TUI mode through the `pi` executable and in Chat mode through
the independently installed
[`@victor-software-house/pi-acp`](https://github.com/victor-software-house/pi-acp)
distribution. Current pi-acp releases do not provide a permission boundary, so
Delegient rejects normal Pi Chat admission and offers an explicit per-session
`bypass-permissions` retry. Selecting it means Pi can execute tools without an
approval prompt or sandbox.

## Chat prerequisites and install policy

- Delegient's tested minimum is `@victor-software-house/pi-acp` 0.17.1. That release
  embeds `@earendil-works/pi-coding-agent` 0.75.3 or newer and requires Bun 1.3
  or newer.
- Delegient resolves `pi-acp` from `PATH` and common user-level binary locations. It
  launches `pi-acp` with no arguments over stdio.
- Delegient never invokes `npx`, `npm install`, `bun install`, or another download
  fallback. Install and update pi-acp separately before selecting Chat mode.
- Pi provider credentials and configuration remain in Pi's normal agent
  directory (`PI_CODING_AGENT_DIR`, or `~/.pi/agent`). Delegient passes the project
  environment through unchanged and uses the existing Pi adapter's auth probe.

pi-acp 0.17 runs a background daemon. Delegient assigns each Delegient session a private
socket directory under `DELEGIENT_DATA_DIR`, preventing the daemon started for one
project from retaining another project's provider environment. Pi's durable
conversation files remain in Pi's own session directory.

## Protocol mapping

| Surface | Delegient behavior |
| --- | --- |
| Text and thinking | ACP message/thought chunks stream into Chat events. |
| Tools | ACP tool calls and updates map to tool events; edit/write structured diffs are preserved. |
| Approvals | Unsupported. Pi has no permission popups and pi-acp emits no ACP permission requests, so Delegient reports this capability as false. Default, accept-edits, and auto sessions are refused; an explicit bypass-permissions choice admits the session without pretending approvals exist. |
| Images and attachments | Images are sent as native ACP image blocks. Text resources are sent as embedded context. Audio is not supported by pi-acp. |
| Load/resume | Delegient stores the pi-acp session id and uses ACP `session/load`, including structured history replay. |
| Models | pi-acp's live `model` config option drives Delegient's model selector; `thought_level` carries effort. |
| MCP | pi-acp 0.17.1 accepts MCP fields but does not connect them to Pi. Delegient therefore does not claim MCP support; a session configured with per-session MCP servers is rejected during ACP setup instead of silently ignoring them. |

For project instructions, Delegient uses pi-acp's resource-composition metadata to
append the same generated Delegient standing prompt passed to `pi
--append-system-prompt`, while retaining Pi's ordinary project `AGENTS.md`,
skills, prompts, extensions, provider config, and auth directory.

Pi remains Chat-only after admission. Delegient does not offer TUI/Chat handoff until
the `pi` terminal and pi-acp can prove that their continuation ids refer to the
same durable conversation.
