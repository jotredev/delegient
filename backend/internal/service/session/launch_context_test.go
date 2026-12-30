package session

import (
	"context"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestSpawnOrchestratorCarriesItsFirstMessageAndRequestID(t *testing.T) {
	fc := &fakeCommander{}
	svc := &Service{manager: fc, store: twoOrchestrators()}

	_, err := svc.SpawnOrchestrator(context.Background(), SpawnOrchestratorInput{
		ProjectID: "mer", New: true, Name: "Idea",
		Prompt: "full document", ClientRequestID: "planning:mer:r1", ClientRequestHash: "h",
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := fc.spawnedCfg
	if cfg.Prompt != "full document" || cfg.ClientRequestID != "planning:mer:r1" || cfg.ClientRequestHash != "h" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestProjectTrackerRepoPrefersTheConfiguredOne(t *testing.T) {
	st := twoOrchestrators()
	st.projects["gh"] = domain.ProjectRecord{ID: "gh", RepoOriginURL: "https://github.com/o/r.git"}
	st.projects["gl"] = domain.ProjectRecord{ID: "gl", Config: domain.ProjectConfig{TrackerIntake: domain.TrackerIntakeConfig{Provider: domain.TrackerProviderGitLab, Repo: "g/p"}}}
	st.projects["none"] = domain.ProjectRecord{ID: "none"}
	svc := &Service{store: st}

	got, err := svc.ProjectTrackerRepo(context.Background(), "gh")
	if err != nil || got.Provider != domain.TrackerProviderGitHub || got.Native != "o/r" {
		t.Fatalf("github origin: %+v %v", got, err)
	}
	got, err = svc.ProjectTrackerRepo(context.Background(), "gl")
	if err != nil || got.Provider != domain.TrackerProviderGitLab || got.Native != "g/p" {
		t.Fatalf("configured: %+v %v", got, err)
	}
	if _, err := svc.ProjectTrackerRepo(context.Background(), "none"); err == nil {
		t.Fatal("want an error without a tracker")
	}
}
