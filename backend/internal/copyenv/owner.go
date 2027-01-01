package copyenv

import (
	"bufio"
	"context"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	aoprocess "github.com/aoagents/agent-orchestrator/backend/internal/process"
)

// listenedFromInside reports whether every process listening on port runs from
// inside dir: the copy's own dev server. Where that cannot be told (Windows, no
// lsof) it is false, so the person is warned.
func listenedFromInside(ctx context.Context, port int, dir string) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := aoprocess.CommandContext(ctx, "lsof", "-nP", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-t").Output()
	if err != nil {
		return false
	}
	pids := strings.Fields(string(out))
	if len(pids) == 0 {
		return false
	}
	cwds, err := aoprocess.CommandContext(ctx, "lsof", "-a", "-p", strings.Join(pids, ","), "-d", "cwd", "-Fn").Output()
	if err != nil {
		return false
	}
	seen := 0
	scanner := bufio.NewScanner(strings.NewReader(string(cwds)))
	for scanner.Scan() {
		cwd, ok := strings.CutPrefix(scanner.Text(), "n")
		if !ok {
			continue
		}
		rel, err := filepath.Rel(dir, cwd)
		if err != nil || !filepath.IsLocal(rel) {
			return false
		}
		seen++
	}
	return seen == len(pids)
}
