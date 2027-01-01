package copyenv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/datadirlock"
)

// The registry is shared by every Delegient on the machine (installed and dev
// apps), so it lives outside any data dir. It holds paths and numbers only.
const (
	registryFile = "registry.json"
	registryLock = "registry.lock"
	offsetStep   = 100
)

// entry is a copy and its offset, or a project's main folder (offset 0). A copy
// whose only ports are fixed has no offset either.
type entry struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Ports  []int  `json:"ports"`
	// Fixed are the numbers in Ports that a copy only shares: its previews keep
	// them as written.
	Fixed []int `json:"fixed,omitempty"`
}

// Who has a right to a port:
//
//   - A moved port has one owner among the copies, the first that reserved it. A
//     later one sees the clash but does not record it, and takes the port on its
//     next plan once the owner lets it go or is deleted.
//   - The owner never sees a clash for it, whatever another copy asks later. A
//     main folder keeps its own ports all the same.
//   - A fixed preview port is one number in every copy. Copies share it, and it
//     never takes a port from the copy that owns it as a moved one.
//   - A preview that can move does not start on a port that is clashing for its
//     copy, and autoPort never settles on one (previewserver.reserveCopyPort).
//     A command that cannot move starts on its number as it always has.
//   - The exception is the preview's own number, not shifted, that only the main
//     folder of the copy's own project holds. Without autoPort it starts there as
//     it would without copies; with autoPort only when the person marked it Do
//     not move. Another copy's or project's reservation still clashes.
//
// rights applies all but the fourth, seen from one copy.
type rights struct {
	owned  map[int]bool // moved ports this copy already owns
	copies map[int]bool // moved ports another copy owns
	shared map[int]bool // fixed ports of another copy
	mains  map[int]bool // main folders of other projects
	main   map[int]bool // the main folder of this copy's project
}

func rightsOf(entries []entry, copyPath, mainPath string) rights {
	r := rights{owned: map[int]bool{}, copies: map[int]bool{}, shared: map[int]bool{}, mains: map[int]bool{}, main: map[int]bool{}}
	for _, e := range entries {
		copyEntry := e.Offset > 0 || len(e.Fixed) > 0
		for _, port := range e.Ports {
			fixed := slices.Contains(e.Fixed, port)
			switch {
			case e.Path == copyPath:
				r.owned[port] = r.owned[port] || !fixed
			case !copyEntry && e.Path == mainPath:
				r.main[port] = true
			case !copyEntry:
				r.mains[port] = true
			case fixed:
				r.shared[port] = true
			default:
				r.copies[port] = true
			}
		}
	}
	return r
}

// clashes are the ports this copy may not take for itself.
func (r rights) clashes() map[int]bool {
	out := maps.Clone(r.copies)
	maps.Copy(out, r.mains)
	maps.Copy(out, r.main)
	for port := range r.shared {
		if !r.owned[port] {
			out[port] = true
		}
	}
	return out
}

// onlyOwnMain are the ports that clash only because the main folder of the
// copy's own project holds them.
func (r rights) onlyOwnMain() []int {
	var out []int
	for port := range r.main {
		if !r.mains[port] && !r.copies[port] && !r.shared[port] {
			out = append(out, port)
		}
	}
	slices.Sort(out)
	return out
}

// record is what the copy's entry holds for the ports it moved and its fixed
// ones.
func (r rights) record(moved, fixed []int) (ports, shared []int) {
	for _, port := range moved {
		// A port moved onto one of the copy's own that stays is held once.
		if !r.copies[port] && (!r.shared[port] || r.owned[port]) && !slices.Contains(ports, port) {
			ports = append(ports, port)
		}
	}
	shared = slices.DeleteFunc(slices.Clone(fixed), func(port int) bool { return slices.Contains(ports, port) })
	return append(ports, shared...), shared
}

type registry struct {
	dir      string
	lockWait time.Duration
	free     func(ctx context.Context, port int) bool
}

// wanted are the ports one copy asks the registry to hold.
type wanted struct {
	required []int // move with the offset, which has to fit them all
	optional []int // move with the offset when they fit, and stay otherwise
	fixed    []int // held as they are

	main string // the main folder of the copy's project
}

// claim keeps copyPath's offset, choosing one the first time, and holds want
// for it. mains are the ports of the main folders this Delegient knows. clashes
// are the ports the copy may not take: a moved one can be among them when a
// project's ports change after the offset was chosen.
func (r registry) claim(ctx context.Context, copyPath string, want wanted, reserved []int, mains map[string][]int) (offset int, clashes map[int]bool, onlyMain []int, err error) {
	if r.dir == "" {
		return 0, nil, nil, errors.New("port registry: no directory")
	}
	lock, err := datadirlock.AcquireNamed(ctx, r.dir, registryLock, r.lockWait)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("port registry: %w", err)
	}
	defer func() { _ = lock.Release() }()

	path := filepath.Join(r.dir, registryFile)
	var entries []entry
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &entries); err != nil {
			return 0, nil, nil, fmt.Errorf("port registry: %s is damaged: %w", path, err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return 0, nil, nil, fmt.Errorf("port registry: %w", err)
	}

	// A folder that no longer exists frees what it held.
	entries = slices.DeleteFunc(entries, func(e entry) bool {
		_, statErr := os.Stat(e.Path)
		_, isMain := mains[e.Path]
		return errors.Is(statErr, fs.ErrNotExist) || (isMain && e.Offset == 0)
	})
	for main, ports := range mains {
		entries = append(entries, entry{Path: main, Ports: ports})
	}
	// A copy that holds only fixed ports has no offset yet; it is written anew.
	stale := len(entries)
	entries = slices.DeleteFunc(entries, func(e entry) bool {
		_, isMain := mains[e.Path]
		return e.Path == copyPath && e.Offset == 0 && !isMain
	})
	stale -= len(entries)
	own := slices.IndexFunc(entries, func(e entry) bool { return e.Path == copyPath && e.Offset > 0 })
	held := rightsOf(entries, copyPath, want.main)
	clashes, onlyMain = held.clashes(), held.onlyOwnMain()

	// shifted are the ports that move by offset, kept those that stay because
	// they would not fit.
	shifted := func(offset int) (moved, kept []int, fits bool) {
		for _, port := range want.required {
			if port+offset <= maxPort {
				moved = append(moved, port+offset)
			}
		}
		fits = len(moved) == len(want.required)
		for _, port := range want.optional {
			if port+offset <= maxPort {
				moved = append(moved, port+offset)
			} else {
				kept = append(kept, port)
			}
		}
		return moved, kept, fits
	}
	hold := func(e *entry, moved []int) { e.Ports, e.Fixed = held.record(moved, want.fixed) }
	switch {
	case len(want.required)+len(want.optional) == 0:
		// Nothing to move: ports no longer named are let go, the offset stays.
		switch {
		case own >= 0:
			offset = entries[own].Offset
			hold(&entries[own], nil)
		case len(want.fixed) > 0:
			added := entry{Path: copyPath}
			hold(&added, nil)
			entries = append(entries, added)
		case stale == 0:
			return 0, clashes, onlyMain, nil
		}
	case own >= 0:
		offset = entries[own].Offset
		moved, kept, _ := shifted(offset)
		hold(&entries[own], append(moved, kept...))
	default:
		// A new offset moves onto numbers nobody holds at all.
		taken := map[int]bool{}
		for _, e := range entries {
			if e.Path != copyPath {
				for _, port := range e.Ports {
					taken[port] = true
				}
			}
		}
		for _, port := range slices.Concat(reserved, want.fixed) {
			taken[port] = true
		}
		for candidate := offsetStep; candidate < maxPort; candidate += offsetStep {
			moved, kept, fits := shifted(candidate)
			if !fits {
				break
			}
			if !slices.ContainsFunc(moved, func(port int) bool { return taken[port] || slices.Contains(kept, port) || !r.free(ctx, port) }) {
				offset = candidate
				added := entry{Path: copyPath, Offset: offset}
				hold(&added, append(moved, kept...))
				entries = append(entries, added)
				break
			}
		}
		if offset == 0 {
			return 0, nil, nil, errors.New("port registry: no free ports for this copy")
		}
	}

	// A probe cannot tell once the request is gone, so nothing it chose is kept.
	if err := ctx.Err(); err != nil {
		return 0, nil, nil, fmt.Errorf("port registry: %w", err)
	}
	if err := writeEntries(path, entries); err != nil {
		return 0, nil, nil, err
	}
	return offset, clashes, onlyMain, nil
}

func writeEntries(path string, entries []entry) error {
	data, err := json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("port registry: %w", err)
	}
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return fmt.Errorf("port registry: %w", err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return fmt.Errorf("port registry: %w", err)
	}
	return nil
}

// PortFree reports whether nothing on this machine listens on port.
func PortFree(ctx context.Context, port int) bool { return portFree(ctx, port) }

// portFree reports whether nothing listens on port on this machine. It only
// ever touches loopback: connecting finds a server listening on every
// interface, and binding finds one that does not accept.
func portFree(ctx context.Context, port int) bool {
	for _, host := range []string{"127.0.0.1", "::1"} {
		address := net.JoinHostPort(host, strconv.Itoa(port))
		dialer := net.Dialer{Timeout: 200 * time.Millisecond}
		if conn, err := dialer.DialContext(ctx, "tcp", address); err == nil {
			_ = conn.Close()
			return false
		}
		var config net.ListenConfig
		listener, err := config.Listen(ctx, "tcp", address)
		if err != nil {
			if errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.EACCES) {
				return false
			}
			// A machine without this family is not busy.
			continue
		}
		_ = listener.Close()
	}
	return true
}
