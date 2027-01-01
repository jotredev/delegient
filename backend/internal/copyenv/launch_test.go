package copyenv

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const launchBody = `{"version":1,"configurations":[
 {"name":"web","runtimeExecutable":"x","port":5173,"url":"http://localhost:5173/","env":{"API_URL":"http://localhost:4000","DB":"postgres://localhost:5432/x","SELF":"http://localhost:${PORT}"}},
 {"name":"other","runtimeExecutable":"x","port":8500}]}`

// held is what the registry says a copy holds.
func held(t *testing.T, f fixture, dir string) (offset int, ports []int) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.manager.RegistryDir, registryFile))
	if err != nil {
		t.Fatal(err)
	}
	var entries []entry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Path == canonical(dir) && e.Offset > 0 {
			return e.Offset, e.Ports
		}
	}
	return 0, nil
}

// Every plan of a copy reads its launch.json, so a terminal, a script and a
// preview hold the same ports whatever order they come in.
func TestLaunchPortsAreHeldByEveryPlan(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	dir, other := f.copyDir(t, "one"), f.copyDir(t, "two")
	write(t, dir, launchPath, launchBody)
	write(t, other, launchPath, launchBody)
	want := []int{3100, 4100, 5273, 8500}

	var first Plan
	for i := range 4 {
		plan := f.plan(t, dir)
		offset, ports := held(t, f, dir)
		if slices.Sort(ports); offset != 100 || !slices.Equal(ports, want) {
			t.Fatalf("plan %d: offset %d ports %v", i, offset, ports)
		}
		if i == 0 {
			first = plan
		}
		// Another copy asking in between gets its own and takes nothing.
		f.plan(t, other)
		if offset, _ := held(t, f, other); offset != 200 {
			t.Fatalf("other copy offset = %d", offset)
		}
	}
	if !maps.Equal(first.Moved, map[int]int{3000: 3100, 4000: 4100, 5173: 5273}) {
		t.Fatalf("moved = %v", first.Moved)
	}
	// What only launch.json names is reserved, never shown to a terminal.
	if !slices.Equal(first.Numbers, []int{3100}) || !maps.Equal(first.Ports, map[string]string{"PORT": "3100"}) {
		t.Fatalf("numbers %v ports %v", first.Numbers, first.Ports)
	}
	f.manager.Free = func(_ context.Context, port int) bool { return port != 5273 }
	if busy := f.plan(t, dir).Busy; len(busy) != 0 {
		t.Fatalf("busy = %v, want no notice for a launch.json port", busy)
	}
}

func TestLaunchPortsGoneFromTheFileAreReleased(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	dir := f.copyDir(t, "one")
	write(t, dir, launchPath, launchBody)
	f.plan(t, dir)
	write(t, dir, launchPath, `{broken`)
	f.plan(t, dir)
	if offset, ports := held(t, f, dir); offset != 100 || !slices.Equal(ports, []int{3100}) {
		t.Fatalf("offset %d ports %v", offset, ports)
	}

	// With nothing left to move the copy still lets them go, and keeps its offset.
	bare := newFixture(t)
	copyRoot := bare.copyDir(t, "one")
	write(t, copyRoot, launchPath, launchBody)
	bare.plan(t, copyRoot)
	if err := os.Remove(filepath.Join(copyRoot, launchPath)); err != nil {
		t.Fatal(err)
	}
	if plan := bare.plan(t, copyRoot); !plan.Copy || len(plan.Moved) != 0 {
		t.Fatalf("plan = %+v", plan)
	}
	if offset, ports := held(t, bare, copyRoot); offset != 100 || len(ports) != 0 {
		t.Fatalf("offset %d ports %v", offset, ports)
	}
}

// A copy with no ports and no registry writes none.
func TestNoPortsLeaveNoRegistry(t *testing.T) {
	f := newFixture(t)
	f.plan(t, f.copyDir(t, "one"))
	if _, err := os.Stat(filepath.Join(f.manager.RegistryDir, registryFile)); !os.IsNotExist(err) {
		t.Fatalf("registry err = %v", err)
	}
}

// A number the project already decides keeps that decision, and a main
// folder's launch.json ports are not given to a copy.
func TestLaunchPortsDoNotChangeDecisionsAndMainsKeepThem(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "DATABASE_URL=postgres://localhost:6543/db\n")
	write(t, f.main, launchPath, `{"configurations":[{"port":3100}]}`)
	dir := f.copyDir(t, "one")
	write(t, dir, launchPath, `{"configurations":[{"port":3000,"autoPort":true,"env":{"API_URL":"http://localhost:6543"}}]}`)
	plan := f.plan(t, dir)
	if !maps.Equal(plan.Moved, map[int]int{3000: 3200}) {
		t.Fatalf("moved = %v", plan.Moved)
	}
}

func TestRewriteLeavesServiceNumbersThePlanDidNotMove(t *testing.T) {
	p := Plan{Moved: map[int]int{3000: 3100}}
	moved := map[int]int{3000: 5000, 4000: 5001}
	for in, want := range map[string]string{
		"http://localhost:3000":  "http://localhost:5000",
		"redis://localhost:4000": "redis://localhost:4000",
		"http://localhost:4000":  "http://localhost:5001",
	} {
		if got := p.Rewrite("URL", in, moved); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
}

// Two copies can end up holding the same number; each plan says which, launch.json
// ports included, whether or not anything listens there yet.
func TestPlanNamesPortsAnotherCopyReserved(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	one, two := f.copyDir(t, "one"), f.copyDir(t, "two")
	f.plan(t, one)
	f.plan(t, two)
	// The first copy's new launch.json port moves onto the second copy's.
	write(t, one, launchPath, `{"version":1,"configurations":[{"name":"web","runtimeExecutable":"x","port":3100,"autoPort":true}]}`)
	plan := f.plan(t, one)
	if !slices.Contains(plan.Reserved, 3200) || plan.Moved[3100] != 3200 {
		t.Fatalf("reserved %v moved %v", plan.Reserved, plan.Moved)
	}
	if len(plan.Busy) != 0 {
		t.Fatalf("busy = %v, want no notice for a launch.json port", plan.Busy)
	}
	write(t, one, ".env", "OTHER_PORT=3100\n")
	if plan := f.plan(t, one); !slices.Contains(plan.Reserved, 3200) || !slices.Equal(plan.Busy, []int{3200}) {
		t.Fatalf("env port: reserved %v busy %v", plan.Reserved, plan.Busy)
	}
}

// configs is a launch.json with these configurations.
func configs(list ...string) string {
	return `{"version":1,"configurations":[` + strings.Join(list, ",") + `]}`
}

// A preview port that never moves is held where it is, whether the copy is new
// or already had its ports, and does not keep the others from moving.
func TestFixedPreviewPortHoldsOnlyItself(t *testing.T) {
	const fixed = `{"port":65535,"url":"http://localhost:65535","runtimeArgs":["--port=65535"],"env":{"SELF":"http://localhost:65535"}}`
	for name, had := range map[string]bool{"new copy": false, "copy with ports": true} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			write(t, f.main, ".env", "API_PORT=3000\n")
			dir := f.copyDir(t, "one")
			if had {
				f.plan(t, dir)
			}
			write(t, dir, launchPath, configs(fixed))
			plan := f.plan(t, dir)
			if plan.RegistryErr != nil || plan.Ports["API_PORT"] != "3100" || !maps.Equal(plan.Moved, map[int]int{3000: 3100}) {
				t.Fatalf("plan: %v %v %v", plan.RegistryErr, plan.Ports, plan.Moved)
			}
			if offset, ports := held(t, f, dir); offset != 100 || !slices.Equal(ports, []int{3100, 65535}) {
				t.Fatalf("offset %d ports %v", offset, ports)
			}
		})
	}
}

// A port that could move but does not fit stays; the rest of the copy moves.
func TestPreviewPortThatDoesNotFitStays(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "API_PORT=3000\n")
	one, two := f.copyDir(t, "one"), f.copyDir(t, "two")
	for i, dir := range []string{one, two} {
		write(t, dir, launchPath, configs(`{"port":65500,"autoPort":true}`))
		plan := f.plan(t, dir)
		want := 3100 + 100*i
		if plan.RegistryErr != nil || !maps.Equal(plan.Moved, map[int]int{3000: want}) || len(plan.Busy) != 0 {
			t.Fatalf("copy %d: %v %v busy %v", i, plan.RegistryErr, plan.Moved, plan.Busy)
		}
		// The first copy holds 65500; the second sees it and does not claim it too.
		holds := [][]int{{want, 65500}, {want}}[i]
		if _, ports := held(t, f, dir); !slices.Equal(ports, holds) || slices.Contains(plan.Reserved, 65500) != (i == 1) {
			t.Fatalf("copy %d holds %v", i, ports)
		}
	}
}

// One number, fixed for one preview and movable for another, is held both ways.
func TestSamePreviewNumberFixedAndMovable(t *testing.T) {
	f := newFixture(t)
	dir := f.copyDir(t, "one")
	write(t, dir, launchPath, configs(`{"port":5173}`, `{"port":5173,"runtimeArgs":["${PORT}"]}`))
	plan := f.plan(t, dir)
	if !maps.Equal(plan.Moved, map[int]int{5173: 5273}) {
		t.Fatalf("moved = %v", plan.Moved)
	}
	if _, ports := held(t, f, dir); !slices.Equal(ports, []int{5273, 5173}) {
		t.Fatalf("holds %v", ports)
	}
}

// A number the .env files name reaches the terminal moved, as it always has,
// even though a preview keeps it.
func TestFixedPreviewNumberInEnvMovesForTerminals(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	dir := f.copyDir(t, "one")
	write(t, dir, launchPath, configs(`{"port":3000}`))
	plan := f.plan(t, dir)
	if plan.Ports["PORT"] != "3100" || !slices.Equal(plan.Numbers, []int{3100}) || len(plan.Busy) != 0 {
		t.Fatalf("ports %v numbers %v busy %v", plan.Ports, plan.Numbers, plan.Busy)
	}
}

func TestTwoCopiesWithTheSameFixedPreview(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "API_PORT=3000\n")
	one, two := f.copyDir(t, "one"), f.copyDir(t, "two")
	write(t, one, launchPath, configs(`{"port":8500}`))
	write(t, two, launchPath, configs(`{"port":8500}`))
	for range 2 {
		for i, dir := range []string{one, two} {
			plan := f.plan(t, dir)
			offset, _ := held(t, f, dir)
			if offset != 100*(i+1) || len(plan.Busy) != 0 || slices.Contains(plan.Reserved, 3000+offset) {
				t.Fatalf("copy %d: offset %d busy %v reserved %v", i, offset, plan.Busy, plan.Reserved)
			}
		}
	}
}

// Ports added to, changed in and removed from launch.json while the copy is in
// use keep its offset, and say when another copy holds where they go; those stay
// that copy's.
func TestLaunchPortEditsKeepTheOffset(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "API_PORT=3000\n")
	one, two := f.copyDir(t, "one"), f.copyDir(t, "two")
	f.plan(t, one)
	write(t, two, launchPath, configs(`{"port":5100}`, `{"port":6100}`))
	f.plan(t, two)
	for _, step := range []struct {
		name  string
		body  string
		moved map[int]int
		holds []int
	}{
		{"added", configs(`{"port":5000,"autoPort":true}`), map[int]int{3000: 3100, 5000: 5100}, []int{3100}},
		{"changed", configs(`{"port":6000,"autoPort":true}`), map[int]int{3000: 3100, 6000: 6100}, []int{3100}},
		{"changed to a free one", configs(`{"port":7000,"autoPort":true}`), map[int]int{3000: 3100, 7000: 7100}, []int{3100, 7100}},
		{"removed", configs(), map[int]int{3000: 3100}, []int{3100}},
	} {
		write(t, one, launchPath, step.body)
		plan := f.plan(t, one)
		offset, ports := held(t, f, one)
		if offset != 100 || !maps.Equal(plan.Moved, step.moved) || !slices.Equal(ports, step.holds) {
			t.Fatalf("%s: offset %d moved %v holds %v", step.name, offset, plan.Moved, ports)
		}
		for from, to := range step.moved {
			if from != 3000 && from != 7000 && !slices.Contains(plan.Reserved, to) {
				t.Fatalf("%s: reserved %v lacks %d", step.name, plan.Reserved, to)
			}
		}
		if len(plan.Busy) != 0 {
			t.Fatalf("%s: busy %v", step.name, plan.Busy)
		}
	}
}
