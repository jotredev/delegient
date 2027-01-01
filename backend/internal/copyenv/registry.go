package copyenv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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

// claim keeps copyPath's offset, choosing one the first time, for the ports in
// base. mains are the ports of the main folders this Delegient knows. collided
// lists moved ports that another copy or a main folder also uses, which can
// only happen when the project's ports change after the offset was chosen.
func (r registry) claim(ctx context.Context, copyPath string, base, reserved []int, mains map[string][]int) (offset int, collided []int, err error) {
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
	used := map[int]bool{}
	own := -1
	for i, e := range entries {
		if e.Path == copyPath && e.Offset > 0 {
			own = i
			continue
		}
		for _, port := range e.Ports {
			used[port] = true
		}
	}

	moved := func(offset int) []int {
		var ports []int
		for _, port := range base {
			if port+offset <= maxPort {
				ports = append(ports, port+offset)
			}
		}
		return ports
	}
	if own >= 0 {
		offset = entries[own].Offset
		for _, port := range moved(offset) {
			if used[port] {
				collided = append(collided, port)
			}
		}
		entries[own].Ports = moved(offset)
	} else {
		for _, port := range reserved {
			used[port] = true
		}
		for candidate := offsetStep; candidate < maxPort; candidate += offsetStep {
			ports := moved(candidate)
			if len(ports) != len(base) {
				break
			}
			if !slices.ContainsFunc(ports, func(port int) bool { return used[port] || !r.free(ctx, port) }) {
				offset = candidate
				entries = append(entries, entry{Path: copyPath, Offset: offset, Ports: ports})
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
	return offset, collided, nil
}

// release empties the ports a copy holds and keeps its offset. Without a
// registry, an entry or a readable file there is nothing to do.
func (r registry) release(ctx context.Context, copyPath string) {
	if r.dir == "" {
		return
	}
	path := filepath.Join(r.dir, registryFile)
	if _, err := os.Stat(path); err != nil {
		return
	}
	lock, err := datadirlock.AcquireNamed(ctx, r.dir, registryLock, r.lockWait)
	if err != nil {
		return
	}
	defer func() { _ = lock.Release() }()
	var entries []entry
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &entries) != nil {
		return
	}
	i := slices.IndexFunc(entries, func(e entry) bool { return e.Path == copyPath && e.Offset > 0 && len(e.Ports) > 0 })
	if i < 0 {
		return
	}
	entries[i].Ports = nil
	_ = writeEntries(path, entries)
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
