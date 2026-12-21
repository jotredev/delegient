# No agent reads, copies, or receives `.env*` values

No agent reads, copies, or receives the values in `.env*` files. At most, an agent
sees the variable **names**.

`.env*` means any file whose name starts with `.env`, in any folder, including
`.envrc`.

- Delegient does not copy or link `.env*` files into a worker's workspace, whether
  through `.worktreeinclude` or `symlinks`.
- Delegient writes `.delegient/env-names.txt` in the worker's copy. It has one
  `# <path>` header per source file and one variable name per line, with no values.
  The file is kept out of Git.
- Do not open, print, `cat`, `grep`, copy, or link a `.env*` file to learn a value.
  Do not paste one into a prompt, a commit, a PR, or a log. Read
  `.delegient/env-names.txt` for the names instead.
- Do not add `.env*` paths to setup scripts or Conductor-migration steps that copy
  them into a workspace.

## The project `env` field is not protected

The `env` field of the project configuration passes its variables, **with their
values**, to every agent's environment. Anything placed there is visible to the
agent. Do not put secrets in `env`.
