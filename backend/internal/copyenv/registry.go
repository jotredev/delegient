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

// entry is a copy and its offset, or a project's main folder (offset 0).
type entry struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Ports  []int  `json:"ports"`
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
}

// claim keeps copyPath's offset, choosing one the first time, and holds want
// for it. mains are the ports of the main folders this Delegient knows. others
// are the ports every other copy and main folder holds: a moved port can be one
// of them when the project's ports change after the offset was chosen.
func (r registry) claim(ctx context.Context, copyPath string, want wanted, reserved []int, mains map[string][]int) (offset int, others map[int]bool, err error) {
	if r.dir == "" {
		return 0, nil, errors.New("port registry: no directory")
	}
	lock, err := datadirlock.AcquireNamed(ctx, r.dir, registryLock, r.lockWait)
	if err != nil {
		return 0, nil, fmt.Errorf("port registry: %w", err)
	}
	defer func() { _ = lock.Release() }()

	path := filepath.Join(r.dir, registryFile)
	var entries []entry
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &entries); err != nil {
			return 0, nil, fmt.Errorf("port registry: %s is damaged: %w", path, err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return 0, nil, fmt.Errorf("port registry: %w", err)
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
	others = map[int]bool{}
	own := -1
	for i, e := range entries {
		if e.Path == copyPath {
			if e.Offset > 0 {
				own = i
			}
			continue
		}
		for _, port := range e.Ports {
			others[port] = true
		}
	}

	// A number belongs to whoever held it first. This copy still sees it in
	// others; recording it too would make the holder see it as taken.
	unheld := func(ports ...[]int) []int {
		return slices.DeleteFunc(slices.Concat(ports...), func(port int) bool { return others[port] })
	}

	// shifted are the ports that move by offset, kept those held as they are.
	shifted := func(offset int) (moved, kept []int, fits bool) {
		kept = slices.Clone(want.fixed)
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
	switch {
	case len(want.required)+len(want.optional) == 0:
		// Nothing to move: ports no longer named are let go, the offset stays.
		if own >= 0 {
			offset = entries[own].Offset
			entries[own].Ports = unheld(want.fixed)
		} else if len(want.fixed) > 0 {
			entries = append(entries, entry{Path: copyPath, Ports: unheld(want.fixed)})
		} else if stale == 0 {
			return 0, others, nil
		}
	case own >= 0:
		offset = entries[own].Offset
		moved, kept, _ := shifted(offset)
		entries[own].Ports = unheld(moved, kept)
	default:
		taken := maps.Clone(others)
		for _, port := range slices.Concat(reserved, want.fixed) {
			taken[port] = true
		}
		for candidate := offsetStep; candidate < maxPort; candidate += offsetStep {
			moved, kept, fits := shifted(candidate)
			if !fits {
				break
			}
			if !slices.ContainsFunc(moved, func(port int) bool { return taken[port] || !r.free(ctx, port) }) {
				offset = candidate
				entries = append(entries, entry{Path: copyPath, Offset: offset, Ports: unheld(moved, kept)})
				break
			}
		}
		if offset == 0 {
			return 0, nil, errors.New("port registry: no free ports for this copy")
		}
	}

	// A probe cannot tell once the request is gone, so nothing it chose is kept.
	if err := ctx.Err(); err != nil {
		return 0, nil, fmt.Errorf("port registry: %w", err)
	}
	if err := writeEntries(path, entries); err != nil {
		return 0, nil, err
	}
	return offset, others, nil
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
