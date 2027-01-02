package sqlite

import (
	"encoding/json"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// A project that already exists keeps its settings, gets the default rounds and
// automatic integration off, and the retired opt-in becomes automatic review.
func TestMigrationWorkflowRoundsCarriesProjectSettingsOver(t *testing.T) {
	db := openMigratedDatabaseCopy(t, 20270102033033243)
	cases := []struct {
		id, config     string
		wantAutoReview bool
	}{
		{"on", `{"workersRequestReview":true,"defaultBranch":"trunk"}`, true},
		{"on-over-off", `{"workersRequestReview":true,"autoReview":false,"defaultBranch":"trunk"}`, true},
		{"off", `{"workersRequestReview":false,"defaultBranch":"trunk"}`, false},
		{"absent", `{"defaultBranch":"trunk"}`, false},
		{"already-automatic", `{"autoReview":true,"defaultBranch":"trunk"}`, true},
	}
	for _, tc := range cases {
		mustExec(t, db, `INSERT INTO projects (id, path, registered_at, config) VALUES (?, ?, '2027-01-01T00:00:00Z', ?)`, tc.id, "/repo/"+tc.id, tc.config)
	}
	mustExec(t, db, `INSERT INTO projects (id, path, registered_at) VALUES ('unset', '/repo/unset', '2027-01-01T00:00:00Z')`)

	upTo(t, db, 20270102164532399)

	for _, tc := range cases {
		var raw string
		if err := db.QueryRow(`SELECT config FROM projects WHERE id = ?`, tc.id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var config domain.ProjectConfig
		if err := json.Unmarshal([]byte(raw), &config); err != nil {
			t.Fatalf("%s: %v", tc.id, err)
		}
		if config.AutoReview != tc.wantAutoReview || config.DefaultBranch != "trunk" {
			t.Errorf("%s: config = %s, want autoReview %v and the branch kept", tc.id, raw, tc.wantAutoReview)
		}
		if config.ReviewRoundLimit() != domain.DefaultReviewRounds || config.AutoMerge {
			t.Errorf("%s: rounds %d, auto merge %v", tc.id, config.ReviewRoundLimit(), config.AutoMerge)
		}
	}
	var unset *string
	if err := db.QueryRow(`SELECT config FROM projects WHERE id = 'unset'`).Scan(&unset); err != nil || unset != nil {
		t.Fatalf("unset config = %v, err %v", unset, err)
	}
}
