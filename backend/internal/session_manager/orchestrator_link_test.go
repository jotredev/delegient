package sessionmanager

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestSpawn_LinksSessionsToTheirOrchestrator(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kind   domain.SessionKind
		parent domain.SessionID
		want   domain.SessionID
	}{
		{"orchestrator parent", domain.KindWorker, "mer-orch", "mer-orch"},
		// A queued spawn can start after its orchestrator has ended.
		{"ended orchestrator parent", domain.KindWorker, "mer-ended", "mer-ended"},
		{"worker parent passes its orchestrator on", domain.KindWorker, "mer-worker", "mer-orch"},
		{"parent worker without an orchestrator", domain.KindWorker, "mer-manual", ""},
		{"no parent", domain.KindWorker, "", ""},
		{"unknown parent", domain.KindWorker, "mer-gone", ""},
		{"parent in another project", domain.KindWorker, "other-orch", ""},
		{"orchestrator", domain.KindOrchestrator, "mer-orch", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, st, _, _ := newManager()
			st.sessions["mer-orch"] = domain.SessionRecord{ID: "mer-orch", ProjectID: "mer", Kind: domain.KindOrchestrator}
			st.sessions["mer-ended"] = domain.SessionRecord{ID: "mer-ended", ProjectID: "mer", Kind: domain.KindOrchestrator, IsTerminated: true}
			st.sessions["mer-worker"] = domain.SessionRecord{ID: "mer-worker", ProjectID: "mer", Kind: domain.KindWorker, OrchestratorSessionID: "mer-orch"}
			st.sessions["mer-manual"] = domain.SessionRecord{ID: "mer-manual", ProjectID: "mer", Kind: domain.KindWorker}
			st.sessions["other-orch"] = domain.SessionRecord{ID: "other-orch", ProjectID: "other", Kind: domain.KindOrchestrator}

			rec, _, _, err := m.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: tc.kind, ParentSessionID: tc.parent})
			if err != nil {
				t.Fatal(err)
			}
			if got := st.sessions[rec.ID].OrchestratorSessionID; got != tc.want {
				t.Fatalf("orchestrator = %q, want %q", got, tc.want)
			}
		})
	}
}
