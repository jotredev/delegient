# delegient service

Keep `delegient serve` running across logins and reboots as a user service. It never needs `sudo`. On Linux it keeps running while you are logged out only with lingering (see Notes).

| Platform | Service |
|---|---|
| macOS | launchd user agent `~/Library/LaunchAgents/dev.delegient.serve.plist` |
| Linux | systemd user unit `~/.config/systemd/user/agent-orchestrator-serve.service` |
| Windows | Not supported yet |

With a custom `DELEGIENT_DATA_DIR` or `DELEGIENT_RUN_FILE`, the name gets a short hash suffix (for example `dev.delegient.serve-1a2b3c4d`), so it never replaces the main service.

## Syntax

```
delegient service install [flags]
delegient service status [--json]
delegient service uninstall [--json]
```

## Flags (`install`)

| Flag | Meaning | Default / Required |
|---|---|---|
| `--port int` | Loopback port the service's daemon uses | `DELEGIENT_PORT`, else `3001` |
| `--no-wait` | Return once the service is loaded, without waiting for the daemon | - |
| `--timeout duration` | How long to wait for the daemon to become ready | `2m` |
| `--json` | Output the result as JSON | - |

## Notes

- The service runs `delegient serve --foreground` with this shell's `PATH`, `DELEGIENT_DATA_DIR`, `DELEGIENT_RUN_FILE`, `DELEGIENT_PORT`, `DO_NOT_TRACK` and `DELEGIENT_TELEMETRY_*`. Run `install` again after changing them.
- The service restarts the daemon after a crash, and when the desktop app's own daemon quits with the app. `delegient stop` stops it until the next login.
- If a daemon is already running when you install, the service watches it instead of starting a second one, and `install` says so.
- Exception: when the watched daemon is the desktop app's own, the service cannot tell `delegient stop` from the app quitting, so it starts its own daemon. To keep Orchestrator stopped in that case, run `delegient service uninstall` first.
- If `scripts/setup-self-hosted.sh` already installed its host service (`dev.aoagents.self-hosted` / `ao-self-hosted.service`) for the same data directory, `install` refuses and prints how to remove that service; that service already keeps the daemon running. A different data directory is fine. `status` reports the self-hosted service when there is one.
- `install` and `uninstall` only touch a file that `delegient service install` wrote. `uninstall` stops the service and removes that file.
- On Linux a user service starts when you log in and stops when you log out, unless lingering is on. `install` and `status` report it (`"linger"` in `--json`) with the command to turn it on, `loginctl enable-linger <user>`. On a headless server, turn it on so the service runs from boot.
- On Linux, `journalctl --user -u agent-orchestrator-serve` (or, for a custom data dir, the name `delegient service status` prints) shows early `delegient serve` failures; the daemon's own log is `daemon.log` in the data directory.
- Stopping or uninstalling the service stops the daemon only when the service runs it itself; it leaves running session processes alone, as `delegient stop` does, so the next daemon can adopt them. A daemon the service only watches (the desktop app's, or one started by `delegient serve`) keeps running after `delegient service uninstall`: stop it with `delegient stop`, using the same `DELEGIENT_DATA_DIR`, `DELEGIENT_RUN_FILE` and `DELEGIENT_PORT`.

## Examples

```bash
# Install, then check it
delegient service install
delegient service status --json
```

```bash
# Remove it
delegient service uninstall
```
