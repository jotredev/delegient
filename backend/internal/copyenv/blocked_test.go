package copyenv

import (
	"context"
	"slices"
	"testing"
)

// A blocked name from a .env file is never set, so it counts for nothing: not
// in the settings, the ports that move, the reservations or the conflicts.
func TestBlockedNamesFromFilesCountForNothing(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\nSSH_DB_URL=postgres://localhost:3000/db\nGIT_URL=http://localhost:4000\n"+
		"DELEGIENT_PORT=3001\nAPI_URL=http://localhost:${DELEGIENT_PORT}\n")
	write(t, f.main, "web/.env", "GIT_URL=http://localhost:4500\n")
	in := Input{MainRoot: f.main, CopyRoot: f.copyDir(t, "one")}

	variables, _ := f.manager.Variables(context.Background(), Input{MainRoot: f.main})
	names := make([]string, 0, len(variables))
	for _, v := range variables {
		if v.Conflict != "" || !v.Moved {
			t.Errorf("%+v, want it moved without conflict", v)
		}
		names = append(names, v.Name)
	}
	if want := []string{"API_URL", "PORT"}; !slices.Equal(names, want) {
		t.Fatalf("settings list %v, want %v", names, want)
	}
	plan := f.manager.Plan(context.Background(), in)
	// A reference to a blocked name still resolves, and its port moves.
	wantValues(t, plan.Files, map[string]string{"PORT": "3100", "API_URL": "http://localhost:3101"})
	if want := []int{3100, 3101}; !slices.Equal(plan.Numbers, want) {
		t.Fatalf("ports = %v, want %v", plan.Numbers, want)
	}
	if got := read(context.Background(), Input{MainRoot: f.main}).decisions; len(got) != 2 {
		t.Fatalf("reserved ports = %v, want 3000 and 3001 only", got)
	}
}

// The project's environment is applied whatever the name.
func TestBlockedNameInTheProjectStillShowsAndMoves(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "GIT_URL=http://localhost:4000\n")
	project := map[string]string{"GIT_URL": "http://localhost:6000"}
	variables, _ := f.manager.Variables(context.Background(), Input{MainRoot: f.main, ProjectEnv: project})
	if len(variables) != 1 || variables[0].Name != "GIT_URL" || !variables[0].Moved {
		t.Fatalf("variables = %+v", variables)
	}
	plan := f.manager.Plan(context.Background(), Input{MainRoot: f.main, CopyRoot: f.copyDir(t, "one"), ProjectEnv: project})
	wantValues(t, plan.ProjectEnv, map[string]string{"GIT_URL": "http://localhost:6100"})
}
