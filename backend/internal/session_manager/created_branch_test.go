package sessionmanager

import (
	"context"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A spawn records the branch only when its workspace created it.
func TestCreateSessionWorkspaceRecordsTheBranchItCreated(t *testing.T) {
	for _, created := range []bool{true, false} {
		m, st, _, ws := newManager()
		ws.createdBranch = created
		if _, _, err := m.createSessionWorkspace(context.Background(), st.projects["mer"], ports.SpawnConfig{ProjectID: "mer"}, "mer-1", "fix/x", nil); err != nil {
			t.Fatal(err)
		}
		if got := st.createdBranch["mer-1"]; (got == "fix/x") != created {
			t.Errorf("created = %v: recorded %q", created, got)
		}
	}
}
