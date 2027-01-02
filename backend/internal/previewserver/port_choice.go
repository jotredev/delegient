package previewserver

import (
	"slices"

	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
)

// portChoice is what a preview of a copy launches on.
type portChoice struct {
	// want is the server's number as the copy has it.
	want int
	// blocked says the copy may not take want.
	blocked bool
	// another says a different port may be used when want cannot be had;
	// otherwise the preview fails with PREVIEW_PORT_IN_USE.
	another bool
}

// choosePort is the whole decision about a preview's port. follows says the
// server's number can move with the copy, written that the command types it.
// docs/copy-env-and-ports.md has the same rules as a table, and the test every
// combination.
//
// Whatever it decides, a port somebody listens on is not had.
func choosePort(plan copyenv.Plan, configured int, auto, follows, written bool) portChoice {
	c := portChoice{want: configured, another: auto}
	if to := plan.Moved[configured]; follows && to != 0 {
		c.want = to
	}
	reserved := slices.Contains(plan.Reserved, c.want)
	switch {
	case c.want != configured:
		// It moved: anyone else's reservation counts, the server may not be up.
		c.blocked = reserved
	case written:
		// The server listens there whatever Delegient picks.
	case auto:
		// There is another port to take. Do not move over the project's own main
		// folder is the person asking for this one.
		c.blocked = reserved && !slices.Contains(plan.Excepted, c.want)
	case follows:
		// Nothing else to try, so only another copy's moved port stops it: main
		// folders carry the same numbers, and refusing those would never open.
		c.blocked = slices.Contains(plan.CopyOwned, c.want)
	}
	return c
}
