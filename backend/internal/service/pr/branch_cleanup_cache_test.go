package pr_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// recordingCaches records what a pass asks of the build caches.
type recordingCaches struct {
	reclaimed []domain.SessionID
	sweeps    int
}

func (c *recordingCaches) ReclaimBuildCache(_ context.Context, id domain.SessionID) {
	c.reclaimed = append(c.reclaimed, id)
}
func (c *recordingCaches) SweepBuildCaches(context.Context) { c.sweeps++ }

// passes runs the same cleaner n times, as the daemon does.
func passes(w *cleanupWorld, n int) *recordingCaches {
	caches := &recordingCaches{}
	cleaner := w.cleaner()
	cleaner.BuildCaches = caches
	for range n {
		cleaner.Run(context.Background())
	}
	return caches
}

func TestBranchCleanup_ReclaimsTheBuildCacheOfTheMergedWorksOrchestrator(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(w *cleanupWorld)
		want   []domain.SessionID
	}{
		"final PR": {want: []domain.SessionID{"mer-1"}},
		"direct PR": {want: []domain.SessionID{"mer-1"}, change: func(w *cleanupWorld) {
			w.direct("fix/part")
			w.reportCreated()
			w.session("mer-2").OrchestratorSessionID = "mer-1"
		}},
		"direct PR without an orchestrator": {change: func(w *cleanupWorld) {
			w.direct("fix/part")
			w.reportCreated()
		}},
		"not merged into the default branch": {change: func(w *cleanupWorld) {
			w.prs["mer-1"][0].TargetBranch = "release"
		}},
		"GitHub cannot confirm the merge": {change: func(w *cleanupWorld) {
			w.githubErr = errors.New("unavailable")
		}},
		// The cache itself waits for them; asking once is enough.
		"a worker still working": {want: []domain.SessionID{"mer-1"}, change: func(w *cleanupWorld) {
			w.session("mer-2").Activity.State = domain.ActivityActive
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newCleanupWorld(t)
			if tc.change != nil {
				tc.change(w)
			}
			caches := passes(w, 2)
			if !slices.Equal(caches.reclaimed, tc.want) {
				t.Errorf("reclaimed = %v, want %v", caches.reclaimed, tc.want)
			}
			if caches.sweeps != 2 {
				t.Errorf("sweeps = %d, want one per pass", caches.sweeps)
			}
		})
	}
}
