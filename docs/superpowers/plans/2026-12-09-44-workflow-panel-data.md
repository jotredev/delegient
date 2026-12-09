# Workflow Panel Data (daemon) Implementation Plan

**Goal:** Give the workflow detail panels (#34) the daemon data they lack today (gaps G1-G9 of issue #44, part of #19). Every new field is optional and additive; the API returns facts and enums, empty when unknown, never invented text. The frozen #32 contract (`/workflow-plans*`, `/sessions/{id}/tool-calls`, `/servers`) is unchanged.

**Hard rules:** all state under `~/.delegient`; migrations only through `npm run migration:create`, registered in `shippedMigrations`; sqlc and OpenAPI regenerated with `npm run sqlc` and `npm run api`; no change under `frontend/src/renderer/**`; TDD for every field.

## Work order and design

| Gap | Design | Where |
|---|---|---|
| G1 | New side table `workflow_node_briefs` (node_id, body, criteria_json, planned_files_json). `PUT /workflow-plans` nodes accept an optional `brief`; omitted keeps the stored brief. Read model adds `nodes[].brief` (null when none). Per-criterion `status` is what the orchestrator reported (`pending\|met\|unmet`), never inferred. | domain/workflow.go, store, service/workflow/reader.go, controllers/workflow_dto.go |
| G2 | New table `session_delivered_prompts` (session_id, role `system\|task\|correction`, origin `delegient\|orchestrator\|reviewer\|person`, text, created_at). Written when a session is spawned (composed system prompt and task prompt) and when a later message is delivered with a known origin. New `GET /sessions/{sessionId}/delivered-prompts`. No secret redaction exists for prompts in the repo (the only redactor is the private `triage` one for diagnostics); only Delegient-composed text and the person's own prompt are stored, never environment values. | session_manager, store, controllers |
| G7 | Per-worker `git` object on a node (`unpushedCommits`, `remoteBranch`, `lastPushedAt` from the branch facts the daemon already persists plus the time the remote tip last moved); plan `issue.sync` (`behindDefault`, `lastSyncedAt`); final PR gains `openedAt`, `checks[]`, `changes {files,additions,deletions}` when known. | domain, service/workflow, reader |
| G6 | Round gains `harness`, `model`, `githubReviewId`; thread-to-round link through the GitHub review id. Reviewer token usage is not recorded anywhere (usage rows FK to sessions); reported as unavailable, not invented. | reader.go |
| G4 | `GET /sessions/{sessionId}/events` merged timeline (tool calls, file reads/edits recorded from tool-use hooks, CI runs, review rounds, PR state changes). File events are stored in `session_tool_calls` (kind `tool`) with a new `file_path` column. `currentFile` = latest open edit. | migration, hooks, controllers |
| G9 | Node `turns`, `durationSeconds` per worker (from the persisted conversation facts); reviewer lane for `e2e` nodes; `reviewer.plannedAgent` before the first review (project review harness setting). | reader.go |
| G3 | Deterministic only: no classifier is added. A command's explanation is the agent's own `summary`; empty otherwise. Documented as not done. | docs |
| G8 | Only real sources: an MCP server's own description if the agent reports one; no catalog text is invented. Documented. | docs |
| G5 | Not needed unless the client cannot resolve a worktree-relative path; `GET /sessions/{id}/workspace/resolve` exists. Not done. | n/a |

## Tests

One test per new field next to the code it changes (store round trip, reader view, controller JSON, hook parsing, spawn recording). Verification: `go build ./...`, `go vet ./...`, tests of touched packages and `./internal/storage/...`, `npm run frontend:typecheck`.

The final status of each item, with exact JSON paths, is in the PR description («Contract for #34»).
