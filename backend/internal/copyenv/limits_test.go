package copyenv

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMainFolderPortsAreReservedAsTheMainFolderHasThem(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3100\nOTHER_PORT=3000\n")
	dir := f.copyDir(t, "one")
	// The copy's own file replaces the main one and no longer mentions 3100.
	write(t, dir, ".env", "OTHER_PORT=3000\n")
	plan := f.plan(t, dir)
	if plan.Files["OTHER_PORT"] == "3100" || plan.Files["OTHER_PORT"] == "3000" {
		t.Fatalf("the copy took a port of the main folder: %v", plan.Files)
	}
}

func TestCancelledRequestKeepsNoOffset(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	dir := f.copyDir(t, "one")
	ctx, cancel := context.WithCancel(context.Background())
	// The request goes away while ports are being probed.
	f.manager.Free = func(context.Context, int) bool {
		cancel()
		return true
	}
	plan := f.manager.Plan(ctx, Input{MainRoot: f.main, CopyRoot: dir})
	if plan.RegistryErr == nil {
		t.Fatalf("a cancelled request chose ports: %v", plan.Numbers)
	}
	if _, err := os.Stat(filepath.Join(f.manager.RegistryDir, registryFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the registry was written: %v", err)
	}
}

// A value with nothing to expand is held to the same limit.
func TestLongValuesWithoutReferencesAreLeftOut(t *testing.T) {
	long := strings.Repeat("x", maxExpandedValue+1)
	for name, line := range map[string]string{"quoted literal": "BIG='" + long + "'", "no dollar": "BIG=" + long} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			write(t, f.main, ".env", line+"\nPLAIN=kept\n")
			plan := f.plan(t, f.copyDir(t, "one"))
			if _, ok := plan.Files["BIG"]; ok || plan.Files["PLAIN"] != "kept" {
				t.Fatalf("BIG kept = %t, PLAIN = %q", ok, plan.Files["PLAIN"])
			}
			_, problems := f.manager.Variables(context.Background(), Input{MainRoot: f.main})
			if len(problems) != 1 || problems[0] != (Problem{Path: ".env", Reason: ReasonTooBig}) {
				t.Fatalf("problems = %v", problems)
			}
		})
	}
}

// Values that are fine one by one can be too much together for a process to
// start with. The copy keeps its ports and none of the values.
func TestValuesThatDoNotFitAProcessAreLeftOut(t *testing.T) {
	f := newFixture(t)
	var body strings.Builder
	body.WriteString("PORT=3000\n")
	for i := range 10 {
		fmt.Fprintf(&body, "V%d=%s\n", i, strings.Repeat("y", 60<<10))
	}
	write(t, f.main, ".env", body.String())
	plan := f.plan(t, f.copyDir(t, "one"))
	if !plan.TooLarge || len(plan.Files) != 0 || plan.Ports["PORT"] != "3100" {
		t.Fatalf("too large = %t, values = %d, ports = %v", plan.TooLarge, len(plan.Files), plan.Ports)
	}
	_, problems := f.manager.Variables(context.Background(), Input{MainRoot: f.main})
	if len(problems) != 1 || problems[0] != (Problem{Path: ".env", Reason: ReasonTooBig}) {
		t.Fatalf("problems = %v", problems)
	}
}

func TestExpansionIsBounded(t *testing.T) {
	f := newFixture(t)
	var body strings.Builder
	body.WriteString("A0=xxxxxxxx\nE0=\n")
	for i := 1; i <= 60; i++ {
		// One chain doubles its size, the other only its work.
		fmt.Fprintf(&body, "A%d=${A%d}${A%d}\nE%d=${E%d}${E%d}\n", i, i-1, i-1, i, i-1, i-1)
	}
	body.WriteString("PLAIN=kept\n")
	write(t, f.main, ".env", body.String())
	plan := f.plan(t, f.copyDir(t, "one"))
	if plan.Files["PLAIN"] != "kept" || plan.Files["A3"] != strings.Repeat("x", 64) {
		t.Fatalf("ordinary values were lost: PLAIN=%q", plan.Files["PLAIN"])
	}
	for name, value := range plan.Files {
		if len(value) > maxExpandedValue {
			t.Fatalf("%s grew to %d bytes", name, len(value))
		}
	}
	if _, ok := plan.Files["A60"]; ok {
		t.Fatal("an unbounded value was kept")
	}
	_, problems := f.manager.Variables(context.Background(), Input{MainRoot: f.main})
	if len(problems) != 1 || problems[0] != (Problem{Path: ".env", Reason: ReasonTooBig}) {
		t.Fatalf("problems = %v", problems)
	}
}

func TestCancelledRequestStopsTheScan(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, reason := readEnvFile(ctx, f.main, ".env"); reason == "" {
		t.Fatal("read a file for a cancelled request")
	}
	if _, ok := (&expander{ctx: ctx}).expand(value{text: "${A}"}, nil, map[string]bool{}); ok {
		t.Fatal("expanded for a cancelled request")
	}
}
