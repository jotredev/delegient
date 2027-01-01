# `.env` values and ports in session copies

A worker's copy has no `.env*` files. Delegient reads the main folder's development
files and uses them in two places, without writing their values anywhere.

## What each place receives

| Opened in a session copy | `.env` values | Moved ports |
| --- | --- | --- |
| A terminal you open in the app | Yes | Yes |
| A terminal an agent opens, and any terminal opened through the API without `withEnvFiles` | No | Yes |
| A Cue | No | Yes |
| The worker agent, terminal or chat | No | Yes |

The main folder, its terminals, its agents and the orchestrator are unchanged.

"Moved ports" includes a variable whose whole value is a port number (`PORT=3000`),
even when it comes from `.env`. That number is the only thing from a `.env` file an
agent sees. Values live in the memory of the terminal's own process: not in the
copy, the database, logs, API responses or the port registry. A resumed or reopened
terminal reads the files again.

Agents cannot read, type into, run in or interrupt a terminal that holds `.env`
values (`PANE_TERMINAL_PRIVATE`). They can list, focus and close it. A terminal that
received no values behaves as any other.

## Which files are read

`.env`, `.env.development`, `.env.local`, `.env.development.local`, in that order, the
last one winning (the Next.js order; Vite ranks `.env.development` above `.env.local`).
Folders are searched four levels deep; hidden, dependency and build folders are not
entered. A file with the same path in the copy wins over the main folder's.

Only regular files up to 1 MiB are read. A pipe, such as a 1Password mount, a larger
file and a link leaving the project are skipped and listed in the project settings.
Quotes, `export`, multiline values and comments work as in dotenv. `${NAME}` is
replaced only when `NAME` is defined in those files; any other `$` stays as written. A value that passes
64 KiB once resolved, or takes too much work to resolve, is left out and its file is
listed as too large. When all the values together pass 512 KiB, which a process cannot
reliably start with, the terminal opens without any of them, says so, and the
settings list those files as too large. The moved ports are kept.

Names that change how a shell or a tool runs are never set, among them `PATH`,
`HOME`, `BASH_ENV`, `ENV`, `ZDOTDIR`, `PROMPT_COMMAND`, `PS1`, `SHELLOPTS`,
`NODE_OPTIONS`, `PYTHONPATH`, `RUBYOPT`, `GIT_*`, `SSH_*`, `DELEGIENT_*`, `EDITOR`,
`PAGER`, `TERM`, `TMPDIR` and `USER`. Coming from a
`.env` file, such a name does not count for ports or the settings either; one set in the
project's `env` is applied as usual.

## Which ports move

Each copy gets its own offset, a multiple of 100: 3000 becomes 3100, then 3200.
The decision is made per port number, so every variable that uses it changes
together. In a local URL only the port digits change.

- A bare `PORT` or `*_PORT` variable and local addresses (`localhost`, `127.0.0.1`,
  `0.0.0.0`, `[::1]`) move.
- Databases, caches, queues, model servers and other services, known service ports,
  ports below 1024 and addresses on other machines do not move. `PORT` always moves,
  whatever its number.
- A port that is both the project's and a service's, or a variable that differs
  between folders, is left alone and shown in the settings.

The project's `env` setting follows the same rules inside copies. Delegient does not
invent a `PORT`: a project that needs one and has none in `.env` adds it to `env`.

**Project settings → Environment** lists the affected variables by name and lets
each one be set to Automatic, Move or Do not move (`portOverrides`).

Offsets are kept in `~/.delegient/port-offsets/registry.json`
(`DELEGIENT_PORT_REGISTRY_DIR`), which holds folders and numbers only. A deleted
copy frees its offset. Main folders of every project count as taken. If the file is
damaged or locked, the terminal opens without moving ports and says so; delete a
damaged file to start again. If a port is busy when a terminal opens, a notice
names it; the offset does not change.

## Limits

- **Ports written in code** (not read from the environment) do not move.
- **OAuth and similar providers** that require a registered callback port fail on a
  moved one. Set that variable to Do not move and run one copy at a time for it.
- **Databases are shared** between copies and the main folder.
- **Monorepos** where folders give one name different values (`PORT=3000` in `web`,
  `PORT=4000` in `api`): one terminal cannot carry both, so the variable is not set.
  Keep distinct names, or let each app read its own `.env` file in the copy.
- A `.env` file a copy's tool reads by itself is not rewritten by Delegient.
- **Setup and cleanup scripts** (`postCreate`, `preRemove`) and **previews** receive
  the ports unmoved.
- **Other processes of your user** can read a terminal's environment (`ps -E`), and
  the local terminal stream has no per-agent authentication. The agent restriction
  covers Delegient's own commands, not a hostile program.
- An agent **you** start by hand in a terminal with `.env` values inherits them, and
  values a command prints stay in that terminal's saved output.
- With the tmux runtime values cannot stay out of disk, so the terminal opens
  without them and says so.
