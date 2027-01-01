# No agent reads, copies, or receives `.env*` values

No agent reads, copies, or receives the values in `.env*` files. At most, an agent
sees the variable **names**.

`.env*` means any file whose name starts with `.env`, ignoring case (`.ENV`,
`.Env.Local`), in any folder, including `.envrc`.

- Delegient does not copy or link `.env*` files into a worker's workspace, whether
  through `.worktreeinclude` or `symlinks`.
- When `.worktreeinclude` or `symlinks` matches a `.env*` file, Delegient skips it and
  writes `.delegient/env-names.txt` in the worker's copy. If neither matches one, the
  file does not exist and the worker has no `.env*` names to read; a `.env*` file Git
  ignores is not in the worker's copy anyway. The file has one
  `# <path>` header per source file and one variable name per line, with no values.
  The file is kept out of Git. Names are listed only when every line of the source
  file is a one-line `NAME=value` (optionally with `export`); otherwise that file
  appears with its header and no names.
- A `symlinks` entry is not linked if it is a `.env*` file, a folder that holds one,
  or a link chain that passes through one. A folder Delegient cannot inspect is
  skipped with a warning.
- If the branch already has a `.delegient` file or an `env-names.txt` that Delegient
  did not write, Delegient leaves it alone and workspace preparation fails with a
  conflict. Move that file first.
- Do not open, print, `cat`, `grep`, copy, or link a `.env*` file to learn a value.
  Do not paste one into a prompt, a commit, a PR, or a log. If
  `.delegient/env-names.txt` exists, read it for the names instead.
- Do not add `.env*` paths to setup scripts or Conductor-migration steps that copy
  them into a workspace.

## The person's own terminal

A terminal the person opens in a session copy receives the main folder's
development `.env*` values in memory, without writing them in the copy. Agents
cannot read or type into that terminal. A worker agent receives at most its copy's
port numbers. See [`docs/copy-env-and-ports.md`](../../docs/copy-env-and-ports.md).

## The project `env` field is not protected

The `env` field of the project configuration passes its variables, **with their
values**, to every agent's environment. Anything placed there is visible to the
agent. Do not put secrets in `env`.
