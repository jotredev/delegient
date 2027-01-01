package copyenv

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

var urlPort = regexp.MustCompile(`:(\d+)`)

// A URL that refers to a variable ends on the port that variable gets, whoever
// sets it: the project's value wins over the files', for references too.
func TestReferencesFollowTheProjectValue(t *testing.T) {
	cases := []struct {
		name      string
		main      map[string]string // .env path to body in the main folder
		copied    map[string]string // and in the copy
		project   map[string]string
		overrides map[string]string
		url       string // the variable holding the URL
		target    string // the project variable it refers to
		port      string
		moved     bool
	}{
		{name: "braces", main: map[string]string{".env": "PORT=3000\nAPI_URL=http://localhost:${PORT}"},
			project: map[string]string{"PORT": "5000"}, url: "API_URL", target: "PORT", port: "5100", moved: true},
		{name: "no braces", main: map[string]string{".env": "PORT=3000\nAPI_URL=http://localhost:$PORT"},
			project: map[string]string{"PORT": "5000"}, url: "API_URL", target: "PORT", port: "5100", moved: true},
		{name: "chain", main: map[string]string{".env": "PORT=3000\nBASE=http://localhost:${PORT}\nAPI_URL=${BASE}/api"},
			project: map[string]string{"PORT": "5000"}, url: "API_URL", target: "PORT", port: "5100", moved: true},
		{name: "another folder", main: map[string]string{"api/.env": "PORT=3000", "web/.env": "API_URL=http://localhost:${PORT}"},
			project: map[string]string{"PORT": "5000"}, url: "API_URL", target: "PORT", port: "5100", moved: true},
		{name: "the copy's own file", main: map[string]string{".env": "PORT=3000"},
			copied:  map[string]string{".env": "PORT=4000\nAPI_URL=http://localhost:${PORT}"},
			project: map[string]string{"PORT": "5000"}, url: "API_URL", target: "PORT", port: "5100", moved: true},
		{name: "do not move", main: map[string]string{".env": "PORT=3000\nAPI_URL=http://localhost:${PORT}"},
			project: map[string]string{"PORT": "5000"}, overrides: map[string]string{"API_URL": OverrideKeep},
			url: "API_URL", target: "PORT", port: "5000"},
		{name: "move", main: map[string]string{".env": "DB_PORT=5432\nDB_URL=postgres://localhost:${DB_PORT}/app"},
			project: map[string]string{"DB_PORT": "5433"}, overrides: map[string]string{"DB_URL": OverrideMove},
			url: "DB_URL", target: "DB_PORT", port: "5533", moved: true},
		{name: "a variable that is not a port", main: map[string]string{".env": "HOST=db.example.com\nAPI_URL=http://${HOST}:3000"},
			project: map[string]string{"HOST": "localhost"}, url: "API_URL", target: "HOST", port: "3100", moved: true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			for path, body := range tt.main {
				write(t, f.main, path, body+"\n")
			}
			dir := f.copyDir(t, "one")
			for path, body := range tt.copied {
				write(t, dir, path, body+"\n")
			}
			in := Input{MainRoot: f.main, CopyRoot: dir, ProjectEnv: tt.project, Overrides: tt.overrides}
			plan := f.manager.Plan(context.Background(), in)
			found := urlPort.FindStringSubmatch(plan.Files[tt.url])
			if found == nil || found[1] != tt.port {
				t.Fatalf("%s = %q, want port %s", tt.url, plan.Files[tt.url], tt.port)
			}
			if tt.target != "HOST" && plan.ProjectEnv[tt.target] != tt.port {
				t.Fatalf("%s = %q, want %s", tt.target, plan.ProjectEnv[tt.target], tt.port)
			}
			// The settings say what is applied. They read the main folder.
			if tt.copied != nil {
				return
			}
			variables, _ := f.manager.Variables(context.Background(), Input{MainRoot: f.main, ProjectEnv: tt.project, Overrides: tt.overrides})
			listed := false
			for _, v := range variables {
				if v.Name == tt.url {
					listed = true
					if v.Moved != tt.moved {
						t.Fatalf("settings say %s moved = %t, want %t", v.Name, v.Moved, tt.moved)
					}
				}
			}
			if !listed {
				t.Fatalf("settings do not list %s: %+v", tt.url, variables)
			}
		})
	}
}

// A name only the project sets is not something the files can refer to.
func TestReferenceToAProjectOnlyNameStaysAsWritten(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "NOTE=${ONLY_PROJECT}\n")
	plan := f.manager.Plan(context.Background(), Input{
		MainRoot: f.main, CopyRoot: f.copyDir(t, "one"), ProjectEnv: map[string]string{"ONLY_PROJECT": "x"},
	})
	if plan.Files["NOTE"] != "${ONLY_PROJECT}" {
		t.Fatalf("NOTE = %q", plan.Files["NOTE"])
	}
}

// The project's value is literal, and held to the same limit as any other.
func TestReferencedProjectValueIsLiteralAndBounded(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "A=file\nB=file\nOTHER=expanded\nUSES_A=${A}\nUSES_B=${B}\n")
	plan := f.manager.Plan(context.Background(), Input{
		MainRoot: f.main, CopyRoot: f.copyDir(t, "one"),
		ProjectEnv: map[string]string{"A": "pa$OTHER", "B": strings.Repeat("x", maxExpandedValue+1)},
	})
	if plan.Files["USES_A"] != "pa$OTHER" {
		t.Fatalf("USES_A = %q", plan.Files["USES_A"])
	}
	if _, ok := plan.Files["USES_B"]; ok {
		t.Fatal("a reference grew past the limit")
	}
}
