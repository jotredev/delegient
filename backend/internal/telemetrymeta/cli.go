package telemetrymeta

import "strings"

// NormalizeCommandPath canonicalizes command paths received from current CLIs
// and best-effort legacy loopback callers before cost-control classification.
func NormalizeCommandPath(commandPath string) string {
	return strings.ToLower(strings.Join(strings.Fields(commandPath), " "))
}

// IsRoutineInternalCLICommand reports whether a successful CLI invocation is
// routine desktop/agent plumbing rather than product usage.
func IsRoutineInternalCLICommand(commandPath string) bool {
	normalized := NormalizeCommandPath(commandPath)
	for _, routine := range routineInternalCLICommands {
		legacy := "ao" + strings.TrimPrefix(routine, "delegient")
		if normalized == routine || strings.HasPrefix(normalized, routine+" ") ||
			normalized == legacy || strings.HasPrefix(normalized, legacy+" ") {
			return true
		}
	}
	return false
}

var routineInternalCLICommands = []string{
	"delegient status",
	"delegient session ls",
	"delegient session top",
	"delegient session get",
	"delegient session history",
	"delegient project ls",
	"delegient project get",
	"delegient orchestrator ls",
	"delegient hooks",
	"delegient pty-host",
	"delegient browser-host",
	"delegient unreal-provider",
	"delegient codex-login",
	"delegient claude-login",
}

// CLIActorType infers the actor for legacy loopback CLI telemetry requests that
// predate the explicit actor_type field. Unknown actor-less commands are treated
// as system activity so foreign/local automation cannot inflate DAU by default.
func CLIActorType(actorType, commandPath string) string {
	normalized := NormalizeCommandPath(commandPath)
	currentName, legacyName := normalized, normalized
	if strings.HasPrefix(normalized, "ao ") {
		currentName = "delegient" + strings.TrimPrefix(normalized, "ao")
	} else if strings.HasPrefix(normalized, "delegient ") {
		legacyName = "ao" + strings.TrimPrefix(normalized, "delegient")
	}
	if _, ok := legacyActorlessSystemCLICommands[currentName]; ok {
		return "system"
	}
	if _, ok := legacyActorlessSystemCLICommands[legacyName]; ok {
		return "system"
	}

	switch actorType {
	case "agent", "user":
		return actorType
	case "system":
		return "system"
	}

	if _, ok := legacyActorlessUserCLICommands[currentName]; ok {
		return "user"
	}
	if _, ok := legacyActorlessUserCLICommands[legacyName]; ok {
		return "user"
	}
	switch currentName {
	case "delegient hooks", "delegient report", "delegient artifact", "delegient artifact add":
		return "agent"
	}
	return "system"
}

var legacyActorlessSystemCLICommands = map[string]struct{}{
	"delegient agent-process":           {},
	"delegient agent-process supervise": {},
	"delegient browser-host":            {},
	"delegient chat-host":               {},
	"delegient completion":              {},
	"delegient daemon":                  {},
	"delegient help":                    {},
	"delegient pty-host":                {},
	"delegient start":                   {},
	"delegient unreal-provider":         {},
}

var legacyActorlessUserCLICommands = map[string]struct{}{
	"delegient account":                                {},
	"delegient account default":                        {},
	"delegient account ls":                             {},
	"delegient account show":                           {},
	"delegient account switch":                         {},
	"delegient agent":                                  {},
	"delegient agent ls":                               {},
	"delegient automation":                             {},
	"delegient automation create":                      {},
	"delegient automation delete":                      {},
	"delegient automation get":                         {},
	"delegient automation list":                        {},
	"delegient automation runs":                        {},
	"delegient automation update":                      {},
	"delegient browser":                                {},
	"delegient browser act":                            {},
	"delegient browser check":                          {},
	"delegient browser click":                          {},
	"delegient browser console":                        {},
	"delegient browser dblclick":                       {},
	"delegient browser devtools":                       {},
	"delegient browser devtools close":                 {},
	"delegient browser devtools open":                  {},
	"delegient browser dialog":                         {},
	"delegient browser dialog accept":                  {},
	"delegient browser dialog dismiss":                 {},
	"delegient browser dialog status":                  {},
	"delegient browser drag":                           {},
	"delegient browser errors":                         {},
	"delegient browser fill":                           {},
	"delegient browser fill-secret":                    {},
	"delegient browser login":                          {},
	"delegient browser focus":                          {},
	"delegient browser frame":                          {},
	"delegient browser get":                            {},
	"delegient browser highlight":                      {},
	"delegient browser hover":                          {},
	"delegient browser network":                        {},
	"delegient browser network clear":                  {},
	"delegient browser network list":                   {},
	"delegient browser network start":                  {},
	"delegient browser network status":                 {},
	"delegient browser network stop":                   {},
	"delegient browser open":                           {},
	"delegient browser press":                          {},
	"delegient browser screenshot":                     {},
	"delegient browser scroll":                         {},
	"delegient browser scrollintoview":                 {},
	"delegient browser select":                         {},
	"delegient browser snapshot":                       {},
	"delegient browser tab":                            {},
	"delegient browser tab close":                      {},
	"delegient browser tab new":                        {},
	"delegient browser tab select":                     {},
	"delegient browser status":                         {},
	"delegient browser tabs":                           {},
	"delegient browser target":                         {},
	"delegient browser batch":                          {},
	"delegient browser chrome":                         {},
	"delegient browser chrome remove":                  {},
	"delegient browser chrome setup":                   {},
	"delegient browser chrome status":                  {},
	"delegient browser type":                           {},
	"delegient browser uncheck":                        {},
	"delegient browser unhighlight":                    {},
	"delegient browser wait":                           {},
	"delegient device":                                 {},
	"delegient device close":                           {},
	"delegient device install":                         {},
	"delegient device launch":                          {},
	"delegient device open":                            {},
	"delegient device setup":                           {},
	"delegient device status":                          {},
	"delegient cue":                                    {},
	"delegient cue create":                             {},
	"delegient cue list":                               {},
	"delegient dev":                                    {},
	"delegient dev import-projects":                    {},
	"delegient doctor":                                 {},
	"delegient triage":                                 {},
	"delegient import":                                 {},
	"delegient launch":                                 {},
	"delegient orchestrator":                           {},
	"delegient orchestrator done":                      {},
	"delegient pr":                                     {},
	"delegient pr merge":                               {},
	"delegient pr merge-sub":                           {},
	"delegient pr sync":                                {},
	"delegient pr resolve-comments":                    {},
	"delegient workflow":                               {},
	"delegient workflow plan":                          {},
	"delegient workflow plan put":                      {},
	"delegient pane":                                   {},
	"delegient pane close":                             {},
	"delegient pane focus":                             {},
	"delegient pane interrupt":                         {},
	"delegient pane ls":                                {},
	"delegient pane read":                              {},
	"delegient pane remove":                            {},
	"delegient pane run":                               {},
	"delegient pane send":                              {},
	"delegient pane split":                             {},
	"delegient pane ungroup":                           {},
	"delegient preview":                                {},
	"delegient preview clear":                          {},
	"delegient preview start":                          {},
	"delegient preview status":                         {},
	"delegient preview stop":                           {},
	"delegient project":                                {},
	"delegient project add":                            {},
	"delegient project rm":                             {},
	"delegient project set-config":                     {},
	"delegient remote-host":                            {},
	"delegient remote-host status":                     {},
	"delegient remote-host enable":                     {},
	"delegient remote-host disable":                    {},
	"delegient remote-host link":                       {},
	"delegient remote-host pair":                       {},
	"delegient remote-host devices":                    {},
	"delegient remote-host devices revoke":             {},
	"delegient remote-host require-device-credentials": {},
	"delegient render":                                 {},
	"delegient review":                                 {},
	"delegient review cancel":                          {},
	"delegient review ls":                              {},
	"delegient review post-github":                     {},
	"delegient review submit":                          {},
	"delegient review trigger":                         {},
	// delegient search is a person searching their own history, or an agent searching
	// its own past sessions through --json. It is not daemon-internal work.
	"delegient search":               {},
	"delegient send":                 {},
	"delegient session":              {},
	"delegient session claim-pr":     {},
	"delegient session cleanup":      {},
	"delegient session delete":       {},
	"delegient session exit-agent":   {},
	"delegient session fork":         {},
	"delegient session interrupt":    {},
	"delegient session kill":         {},
	"delegient session rename":       {},
	"delegient session resume-agent": {},
	"delegient session restore":      {},
	"delegient session switch":       {},
	"delegient setup":                {},
	"delegient serve":                {},
	"delegient service":              {},
	"delegient service install":      {},
	"delegient service status":       {},
	"delegient service uninstall":    {},
	"delegient spawn":                {},
	"delegient spawn queue":          {},
	"delegient spawn queue list":     {},
	"delegient spawn queue remove":   {},
	"delegient stop":                 {},
	"delegient task":                 {},
	"delegient task start":           {},
	"delegient task status":          {},
	"delegient task wait":            {},
	"delegient version":              {},

	// Legacy commands observed in PostHog's current billing-period data.
	"ao handoff":                          {},
	"delegient project orchestration get": {},
	"delegient project orchestration set": {},
	"ao smoke list":                       {},
	"ao smoke set":                        {},
}
