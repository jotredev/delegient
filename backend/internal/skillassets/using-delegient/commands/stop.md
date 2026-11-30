# delegient stop

Stop the Orchestrator daemon.

## Syntax

```
delegient stop [flags]
```

## Flags

| Flag | Meaning | Default / Required |
|---|---|---|
| `--json` | Output stop result as JSON | - |
| `--timeout duration` | How long to wait for daemon shutdown | `10s` |

## Examples

```bash
# Stop the daemon
delegient stop
```

```bash
# Stop with a longer timeout
delegient stop --timeout 30s
```
