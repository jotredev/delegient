package skillassets

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallWritesBugTriageBesideUsingAO(t *testing.T) {
	dataDir := t.TempDir()
	stale := filepath.Join(BugTriageDir(dataDir), "stale.md")
	if err := os.MkdirAll(filepath.Dir(stale), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Install(dataDir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dataDir, "skills", "bug-triage", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, BugTriageSkill()) {
		t.Fatal("installed bug-triage skill differs from the embedded one")
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale file survived install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(Dir(dataDir), "SKILL.md")); err != nil {
		t.Fatalf("using-delegient missing: %v", err)
	}
}

func TestBugTriageEmbeddedCopyMatchesCanonicalToPreventDrift(t *testing.T) {
	canonical, err := os.ReadFile("../../../.agents/skills/bug-triage/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	// The canonical skill remains outside the backend-only rename scope. Apply
	// the CLI executable rename to its copy before checking the embedded asset.
	canonical = bytes.ReplaceAll(canonical, []byte("whichever `ao` is on PATH"), []byte("whichever `delegient` is on PATH"))
	canonical = bytes.ReplaceAll(canonical, []byte("ao_bin=/path/to/affected/ao"), []byte("delegient_bin=/path/to/affected/delegient"))
	canonical = bytes.ReplaceAll(canonical, []byte("$ao_bin"), []byte("$delegient_bin"))
	if !bytes.Equal(canonical, BugTriageSkill()) {
		t.Fatal("embedded bug-triage skill differs from canonical skill")
	}
}
