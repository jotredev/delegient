# Set up a project from Conductor

Use this when the user asks to bring a repository's Conductor settings into Delegient: its setup and archive scripts, run actions, environment variables, general prompt, or the files Conductor copies into each workspace. Delegient imports Conductor chats by itself, but not these settings. You convert them with `delegient project set-config` and `delegient cue create`.

Conductor's files and database belong to the user. Only read them. Never write, move, or delete anything under `~/Library/Application Support/com.conductor.app` or in the repository's `.conductor/` folder.

## 1. Find the project

Run `delegient project ls --json` and match the repository's root folder: the folder Conductor calls the repository, not a workspace under `~/conductor/workspaces/`. If it is not a project yet, add it with `delegient project add --path <root>`.

Read what the project already has with `delegient project get <id> --json` and `delegient cue list --project <id> --json`. Keep all of it.

## 2. Read Conductor's settings

Each later file overrides the earlier ones, key by key:

| File | Notes |
|---|---|
| `~/.conductor/settings.toml` | The user's defaults. Ignore `models` and `tool_approvals_enabled`. |
| `conductor.json` in the repository | Legacy format. Ignore it when `.conductor/settings.toml` exists. |
| `.conductor/settings.toml` | The repository's settings. |
| `.conductor/settings.local.toml` | The user's uncommitted overrides. |

Conductor also keeps settings typed into its app in the repository's row of its database. Read that row read-only. When Conductor is closed and the database has no `-wal` file, open it as `immutable=1` so SQLite does not create `-wal` or `-shm` files next to it:

```sh
db="$HOME/Library/Application Support/com.conductor.app/conductor.db"
uri="file:$HOME/Library/Application%20Support/com.conductor.app/conductor.db?mode=ro"
[ -e "$db-wal" ] || uri="$uri&immutable=1"
sqlite3 -line "$uri" "SELECT * FROM repos WHERE root_path = '<root>'"
```

In `<root>`, write each `'` as `''`. The useful columns are `setup_script`, `archive_script`, `run_script`, `custom_prompt_general`, and `file_include_globs`. If the files and the database disagree, show the user both and ask which to keep.

## 3. Map each setting

| Conductor | Delegient |
|---|---|
| `scripts.setup`, `setup_script` | a Setup step: `--post-create` |
| `scripts.archive`, `archive_script` | a Cleanup step: `--pre-remove` |
| `scripts.run` as one string, `run_script` | a command Cue named `Run` |
| `[scripts.run.<name>]` actions | a command Cue named `<name>` for each action; see below |
| `environment_variables.<KEY>` and `environment_variables.local.<KEY>` | project environment: `--env KEY=VALUE` |
| `prompts.general`, `custom_prompt_general` | agent rules: `--agent-rules` |
| `.worktreeinclude` | nothing; Delegient copies the ignored files it names, except `.env*`, into each new worktree itself |
| custom `file_include_globs`, when the repository has no `.worktreeinclude` | a `.worktreeinclude` with the patterns for files other than `.env*`, if the user approves; see below |
| the default `.env*` (no `file_include_globs`, no `.worktreeinclude`) | nothing; see below |
| `environment_variables.cloud`, `git.*`, `run_mode`, `run_script_mode`, other `prompts.*` and `custom_prompt_*` | nothing; list them as skipped |

A run action is a table with `command`, optional `args`, `options.cwd`, `hide`, and `available_in`. Append each of `args` to the command, shell-quoted. When `options.cwd` is set and is not `.`, put `cd -- <cwd> &&` before the command, with `<cwd>` shell-quoted. Skip an action with `hide = true`, and one whose `available_in` does not include `"local"`.

Without a `.worktreeinclude`, Delegient copies no files, so a setup script that needs a file from custom `file_include_globs`, such as `config/local-settings.json`, would fail. Show the user the patterns that name other files and, once they approve, write them to `.worktreeinclude` in `<root>`, one per line. It uses `.gitignore` syntax. Delegient reads it from `<root>`, even uncommitted, and copies the matching files that Git ignores before the Setup steps run. Leave out patterns that only name `.env*` files. A broader pattern that also matches one is safe to keep: Delegient still skips the `.env*` files.

Do not copy `!` exclusions as they are. Git ignores a negation when a parent folder of the file is already matched, so `config/**` with `!config/private/token.json` still copies `token.json`. Write a folder pattern such as `config/` as `config/**`, and before the exclusion add a `!` line for each matched parent folder, from the outermost in:

```text
config/**
!config/private/
!config/private/token.json
```

Before asking for approval, put the proposed lines in a temporary file and list what they match. Check that no excluded path is listed, and show the user the list:

```sh
git -C "<root>" ls-files --others --ignored --exclude-from=<temporary file>
```

Do not add a step that copies `.env*` files (any file whose name starts with `.env`, ignoring case, including `.envrc`). Delegient never passes those files, or their values, to a worker, and you must not read them. When `.worktreeinclude` or `symlinks` matched a `.env*` file, its variable names are in `.delegient/env-names.txt` in the worker's copy; otherwise that file does not exist. Tell the user that `.env*` files are not carried over, and that values they want the agent to have must go in project environment (`--env KEY=VALUE`), which the agent can see, so no secrets.

## 4. Replace Conductor variables

Delegient does not set `CONDUCTOR_*` variables. Rewrite every command that uses one. Setup and Cleanup steps run with `sh` in the new worktree. A Cue runs in the session's worktree.

| Conductor | In Setup and Cleanup | In a Cue |
|---|---|---|
| `CONDUCTOR_ROOT_PATH` | `$DELEGIENT_SOURCE_TREE_PATH` | the project folder, written out |
| `CONDUCTOR_WORKSPACE_PATH` | `$DELEGIENT_WORKTREE_PATH` | `$PWD` |
| `CONDUCTOR_WORKSPACE_NAME` | `$(basename "$DELEGIENT_WORKTREE_PATH")` | `$(basename "$PWD")` |
| `CONDUCTOR_DEFAULT_BRANCH` | the project's default branch, written out | the same |
| `CONDUCTOR_IS_LOCAL` | `1` | `1` |
| `CONDUCTOR_PORT` | the port expression below | the same with `$PWD` |

Delegient gives a worktree no port of its own. This expression derives a stable port from the worktree's path, the first of a block of ten as in Conductor. If two worktrees get the same port, the user can set the port in that command.

```sh
$((10000 + $(printf %s "$DELEGIENT_WORKTREE_PATH" | cksum | cut -d' ' -f1) % 2270 * 10))
```

## 5. Confirm, then apply

Show the user the Setup and Cleanup steps, Cues, variables, and agent rules you plan to add, and the keys you skip. Apply them only after the user agrees.

`--post-create`, `--pre-remove`, and `--env` replace the whole list or map, and `--agent-rules` replaces the whole text. Pass the existing steps, variables, and rules together with the new ones, in one `delegient project set-config` call. Do not add a step the project already has.

```bash
delegient project set-config <id> \
  --post-create '<existing step>' --post-create '<copy step>' --post-create '<setup script>' \
  --pre-remove '<existing step>' --pre-remove '<archive script>' \
  --env 'EXISTING_KEY=<existing value>' --env 'API_URL=http://localhost:3000' \
  --agent-rules '<existing rules>

<general prompt>'
delegient cue create --project <id> --name dev --command 'PORT=<port expression> npm run dev'
```

`delegient cue create` cannot replace a Cue. If a Cue with that name exists, keep it and tell the user. When you finish, tell the user to check **Project settings → Scripts**, **Environment**, and **Cues**.
