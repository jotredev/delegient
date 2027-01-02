package sessionmanager

import (
	"strings"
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

func TestWorkerPromptNamesItsOwnOrchestrator(t *testing.T) {
	m, st, _, _ := newManager()
	orch := func(id domain.SessionID, ended bool) {
		st.sessions[id] = domain.SessionRecord{ID: id, ProjectID: "mer", Kind: domain.KindOrchestrator, IsTerminated: ended}
	}
	orch("mer-a", false)
	orch("mer-b", false)
	for worker, owner := range map[domain.SessionID]domain.SessionID{"mer-wa": "mer-a", "mer-wb": "mer-b"} {
		st.sessions[worker] = domain.SessionRecord{ID: worker, ProjectID: "mer", Kind: domain.KindWorker, OrchestratorSessionID: owner}
		prompt, err := m.buildSystemPrompt(ctx, domain.KindWorker, "mer", worker, "", false, taskTypePromptInput{})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(prompt, "delegient send --session "+string(owner)+" ") {
			t.Fatalf("%s prompt does not name %s", worker, owner)
		}
	}
	// An ended owner falls back to a live orchestrator.
	orch("mer-b", true)
	if id, ok, err := m.workerOrchestratorID(ctx, "mer", "mer-wb"); err != nil || !ok || id != "mer-a" {
		t.Fatalf("fallback = %q %v %v", id, ok, err)
	}
}

func TestOrchestratorPromptSaysItIsNotTheOnlyCoordinator(t *testing.T) {
	got := orchestratorSystemPrompt(promptProject{ID: "mer", Repo: "https://github.com/o/r", DefaultBranch: "main"})
	for _, want := range []string{"## Other Orchestrators", "Act only on your own work", "The limit is shared by every orchestrator of the project."} {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt lacks %q", want)
		}
	}
}

// A worker launched from Planning takes no orchestrator of its own project,
// whether one is already live or opens later.
func TestWorkerLaunchedFromAPlanNamesNoOtherOrchestrator(t *testing.T) {
	m, st, _, _ := newManager()
	st.sessions["mer-w"] = domain.SessionRecord{ID: "mer-w", ProjectID: "mer", Kind: domain.KindWorker, ClientRequestID: "planning:mer:r1"}
	st.sessions["mer-a"] = domain.SessionRecord{ID: "mer-a", ProjectID: "mer", Kind: domain.KindOrchestrator}

	prompt, err := m.buildSystemPrompt(ctx, domain.KindWorker, "mer", "mer-w", "", false, taskTypePromptInput{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(prompt, "delegient send --session") {
		t.Fatalf("prompt names an orchestrator:\n%s", prompt)
	}
}
