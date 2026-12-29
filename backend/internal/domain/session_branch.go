package domain

import (
	"strconv"
	"strings"
)

// SessionBranchPrefix is the first path segment of the branches Orchestrator
// generates for new sessions, for example "orchestrator/<session>/root".
const SessionBranchPrefix = "orchestrator"

// LegacySessionBranchPrefix is the prefix sessions created before the rename
// recorded. Their branches keep working: PR attribution matches both.
const LegacySessionBranchPrefix = "ao"

// SessionBranchPrefixes lists every generated-branch prefix, newest first.
var SessionBranchPrefixes = []string{SessionBranchPrefix, LegacySessionBranchPrefix}

// OrchestratorWorktreeName names one orchestrator session's managed worktree
// folder and branch leaf: "<prefix>-orchestrator-<num>", where <num> is the
// numeric suffix of the session id ("<projectID>-<num>"). An id without a
// numeric suffix is used whole. An empty id yields "<prefix>-orchestrator",
// the name every orchestrator of a project shared before; sessions created
// then keep their stored path and branch.
func OrchestratorWorktreeName(prefix string, id SessionID) string {
	name := prefix + "-orchestrator"
	if id == "" {
		return name
	}
	suffix := string(id)
	if i := strings.LastIndexByte(suffix, '-'); i >= 0 {
		if _, err := strconv.ParseUint(suffix[i+1:], 10, 64); err == nil {
			suffix = suffix[i+1:]
		}
	}
	return name + "-" + suffix
}
