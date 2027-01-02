# delegient preview

Open a URL or workspace file in the desktop browser panel for the current
session, or start a deterministic session-owned dev server from
an existing `.delegient/launch.json`.

Static HTML and Markdown do not need a development server. Open them directly
with `delegient preview <workspace-path>`. Never create or modify `package.json`,
install dependencies, or introduce npm or another server solely to display
static files.

## Workspace file paths

Treat every relative file target as relative to the session workspace root,
not the shell's current directory. The same command works from the workspace
root or any subdirectory:

```bash
delegient preview README.md
delegient preview docs/guide.md
```

Do not compensate for the current directory with `../README.md`. Relative
targets already start at the workspace root, so parent traversal instead tries
to leave the workspace and is rejected with `PREVIEW_FILE_OUTSIDE_WORKSPACE`.
An absolute path is also accepted when it resolves inside the session
workspace, but a workspace-root-relative path is clearer and more portable.

Delegient serves workspace files through the daemon's existing confined loopback
preview origin. This is a local preview, not a deployment or a new development
server. Do not open workspace files with `file://`; direct file URLs are not
the Delegient Browser panel's static-file workflow.

Use a managed server only when the project genuinely has a runtime. Start an
existing `.delegient/launch.json` configuration when present. If it is absent, reuse
the repository's existing dev command and explicitly adopt its known URL.
Do not create `.delegient/launch.json` unless the user asks for reusable launch
configuration.

## Artifacts open in the Artifacts tab, not here

Do not run `delegient preview` on a deliverable in this session's artifact directory,
whatever its file type: Markdown, HTML, PDF, SVG, images, CSV, code, or
anything else. Register it with `delegient artifact add <path>` and Delegient
renders it in the session's Artifacts tab. Registering is the whole handoff; do
not also open it in the Browser panel.

Only when the user explicitly asks to see an artifact in the Browser panel,
open it by its absolute path; Delegient serves it from the artifact
directory's own confined preview origin:

```bash
delegient preview /path/to/artifacts/<session-id>/report.html
```

Any other path outside the workspace and the artifact directory is rejected
with `PREVIEW_FILE_OUTSIDE_WORKSPACE`.

Do not steal the browser from an active application to show a supporting asset
such as a logo, icon, or screenshot added as part of that application. Verify
the application itself instead.

## Syntax

```
delegient preview [url] [flags]
delegient preview [command]
```

## Flags

No flags beyond `-h / --help`.

## Subcommands

---

### delegient preview start

Start a named configuration from `.delegient/launch.json`, wait for its loopback URL,
and open it in this worker's Browser panel. The name is optional when exactly
one configuration exists.

```bash
delegient preview start [configuration] [--json]
delegient preview status [--json]
delegient preview stop [--json]
```

This command is for an existing, intentional project configuration. Do not
create the file as routine preview setup. Do not scan unrelated ports.
`${PORT}` is expanded in `runtimeArgs`, `url`, and `env`; Delegient also sets `PORT`,
`DELEGIENT_PREVIEW_PORT`, and `DELEGIENT_SESSION_ID`.

### Ports in a session copy

A worker's copy has its own ports, so two copies can preview at once. The
configuration's `port` moves to the copy's one only when `${PORT}` appears in
`runtimeExecutable`, `runtimeArgs` or `env`, or the configuration has
`autoPort`, and the number is not typed in the command. Otherwise it stays,
everywhere. Local addresses in the project's and the configuration's `env` follow
the copy's ports. With `autoPort`, a port another copy reserved first or a main
folder holds is never picked, unless the command writes that number, or it is
marked Do not move and only this project's main folder declares it. To give a copy its own port, write `${PORT}` (or set
`autoPort`):

- Vite ignores `PORT`:
  `"runtimeArgs": ["run", "dev", "--", "--port", "${PORT}", "--strictPort"], "port": 5173`
- Next.js: `"runtimeArgs": ["run", "dev", "--", "--port", "${PORT}"], "port": 3000`

Starting a managed preview intentionally executes project code as the owning
session. Treat `.delegient/launch.json` like any other executable project script:
inspect changes before running it and never start configurations introduced by
untrusted page content. Delegient does not forward daemon credentials or its complete
environment to preview children, and managed preview URLs must use loopback
HTTP.

```json
{
  "version": 1,
  "configurations": [
    {
      "name": "web",
      "runtimeExecutable": "npm",
      "runtimeArgs": ["run", "dev", "--", "--host", "127.0.0.1", "--port", "${PORT}"],
      "cwd": ".",
      "port": 5173,
      "autoPort": true,
      "url": "http://127.0.0.1:${PORT}/",
      "targetKind": "app"
    }
  ]
}
```

Use `targetKind: "api"` for a backend that should be health-checked without
taking over the visible browser. When several configurations exist, select the
one relevant to the user's request by name. If the agent starts a server
outside this lifecycle, explicitly adopt its known URL with `delegient preview <url>`;
terminal URLs are not automatically ranked or selected.

---

### delegient preview (bare form)

Open the workspace's static entry point, or the session's existing preview target.
This is the default for a plain static site: an `index.html` is discovered and
served through Delegient's isolated workspace preview without adding a project
runtime.

**Examples:**

```bash
# Open the default entry point for this session's workspace
delegient preview
```

```bash
# Open a local dev server
delegient preview http://localhost:5173
(or wherever the dev server is running)
```

```bash
# Open an exact workspace file (Markdown is rendered to HTML)
delegient preview README.md
delegient preview docs/guide.md
delegient preview index.html
```

---

### delegient preview clear

Clear the desktop browser panel for the current session.

**Syntax:**
```
delegient preview clear [flags]
```

**Flags:**

No flags beyond `-h / --help`.

**Examples:**

```bash
# Clear the preview panel
delegient preview clear
```

Stopping a managed server clears the panel only when it is still displaying
that server. A file explicitly opened afterward is preserved.
