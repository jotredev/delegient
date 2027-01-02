package previewserver

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
)

// Every combination of how a preview is configured, what the copy does with its
// number and who else has the number it would take. "N" starts on the
// configured number, "M" on the moved one, "other" on a port nobody reserved,
// "in use" fails.
func TestPreviewPortDecisionTable(t *testing.T) {
	// The columns, in order.
	states := []string{
		"free", "somebody listening", "another copy's moved port", "shared as fixed with a copy",
		"own main folder", "another project's main folder",
	}
	type row struct {
		auto    bool
		command string // "written", "${PORT}" or "neither"
		number  string // "moves", "does not fit" or "Do not move"
		want    string // one result per state
	}
	rows := []row{
		// autoPort, number written in the command: as without copies.
		{true, "written", "moves", "N, other, N, N, N, N"},
		{true, "written", "does not fit", "N, other, N, N, N, N"},
		{true, "written", "Do not move", "N, other, N, N, N, N"},
		// autoPort takes another over any reservation, Do not move over the
		// project's own main folder aside.
		{true, "${PORT}", "moves", "M, other, other, other, other, other"},
		{true, "${PORT}", "does not fit", "N, other, other, other, other, other"},
		{true, "${PORT}", "Do not move", "N, other, other, other, N, other"},
		{true, "neither", "moves", "M, other, other, other, other, other"},
		{true, "neither", "does not fit", "N, other, other, other, other, other"},
		{true, "neither", "Do not move", "N, other, other, other, N, other"},
		// Without autoPort, number written: as without copies.
		{false, "written", "moves", "N, in use, N, N, N, N"},
		{false, "written", "does not fit", "N, in use, N, N, N, N"},
		{false, "written", "Do not move", "N, in use, N, N, N, N"},
		// A moved number gives way to any reservation; one that stayed only to
		// another copy's moved port.
		{false, "${PORT}", "moves", "M, in use, in use, in use, in use, in use"},
		{false, "${PORT}", "does not fit", "N, in use, in use, N, N, N"},
		{false, "${PORT}", "Do not move", "N, in use, in use, N, N, N"},
		// Nothing says the server can move: as without copies.
		{false, "neither", "moves", "N, in use, N, N, N, N"},
		{false, "neither", "does not fit", "N, in use, N, N, N, N"},
		{false, "neither", "Do not move", "N, in use, N, N, N, N"},
	}
	if len(rows) != 2*3*3 {
		t.Fatalf("rows = %d", len(rows))
	}
	configured, _ := freePorts(t)
	moved := configured + 100
	for _, r := range rows {
		written := r.command == "written"
		follows := !written && (r.auto || r.command == "${PORT}")
		for i, want := range strings.Split(r.want, ", ") {
			state := states[i]
			plan := copyenv.Plan{Moved: map[int]int{}}
			if r.number == "moves" {
				plan.Moved[configured] = moved
			}
			// The number the preview would take, which the state is about.
			number := configured
			if follows && r.number == "moves" {
				number = moved
			}
			switch state {
			case "another copy's moved port":
				plan.Reserved, plan.CopyOwned = []int{number}, []int{number}
			case "shared as fixed with a copy", "another project's main folder":
				plan.Reserved = []int{number}
			case "own main folder":
				plan.Reserved = []int{number}
				if r.number == "Do not move" {
					plan.Excepted = []int{number}
				}
			}
			var holder net.Listener
			if state == "somebody listening" {
				var err error
				if holder, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", itoa(number))); err != nil {
					t.Fatal(err)
				}
			}
			port, listener, err := reserveCopyPort(t.Context(), choosePort(plan, configured, r.auto, follows, written), configured,
				func(p int) bool { return p == number && len(plan.Reserved) > 0 })
			got := "other"
			var previewErr Error
			switch {
			case errors.As(err, &previewErr) && previewErr.Code == "PREVIEW_PORT_IN_USE":
				got = "in use"
			case err != nil:
				t.Fatal(err)
			case port == configured:
				got = "N"
			case port == moved:
				got = "M"
			}
			if listener != nil {
				_ = listener.Close()
			}
			if holder != nil {
				_ = holder.Close()
			}
			if got != want {
				t.Errorf("autoPort=%v, %s, %s, %s: %s, want %s", r.auto, r.command, r.number, state, got, want)
			}
		}
	}
}
