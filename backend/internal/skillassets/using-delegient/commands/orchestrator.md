# delegient orchestrator

Manage orchestrator sessions.

## Syntax

```
delegient orchestrator <subcommand> [flags]
```

## Subcommands

---

### delegient orchestrator ls

List orchestrator sessions. Aliases: `ls`, `list`.

**Syntax:**
```
delegient orchestrator ls [flags]
```

**Flags:**

| Flag | Meaning | Default / Required |
|---|---|---|
| `--json` | Output as JSON | - |

## Examples

```bash
# List all orchestrator sessions
delegient orchestrator ls
```

```bash
# List orchestrator sessions as JSON
delegient orchestrator ls --json
```
