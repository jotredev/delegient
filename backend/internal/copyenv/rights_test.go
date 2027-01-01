package copyenv

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func registryEntries(t *testing.T, f fixture) []entry {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.manager.RegistryDir, registryFile))
	if os.IsNotExist(err) {
		return nil
	}
	var entries []entry
	if err == nil {
		err = json.Unmarshal(data, &entries)
	}
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

// owned are the numbers an entry has as its own, fixed ones aside.
func owned(e entry) []int {
	return slices.DeleteFunc(slices.Clone(e.Ports), func(p int) bool { return slices.Contains(e.Fixed, p) })
}

// Numbers close enough that moved ports, fixed ones and the main folder's keep
// landing on each other.
func randomEnv(r *rand.Rand) string {
	var b strings.Builder
	for i, port := range []int{3000, 3100, 3200, 3300, 8000} {
		if r.IntN(3) == 0 {
			fmt.Fprintf(&b, "P%d_PORT=%d\n", i, port)
		}
	}
	return b.String()
}

func randomLaunch(r *rand.Rand) (body string, fixed, movable []int) {
	var list []string
	for _, port := range []int{3100, 3200, 3300, 3400, 8100, 65400, 65500} {
		switch r.IntN(8) {
		case 0:
			fixed = append(fixed, port)
			list = append(list, fmt.Sprintf(`{"port":%d}`, port))
		case 1:
			movable = append(movable, port)
			list = append(list, fmt.Sprintf(`{"port":%d,"autoPort":true}`, port))
		}
	}
	return configs(list...), fixed, movable
}

// Whatever order copies are created, edited, planned and deleted in: a moved
// port has one owner, the owner keeps it without a clash unless the main folder
// holds it, and fixed preview ports are shared without taking anything.
func TestRegistryRightsUnderRandomSequences(t *testing.T) {
	for seed := range uint64(12) {
		r := rand.New(rand.NewPCG(seed, 208)) //nolint:gosec // a reproducible sequence
		f := newFixture(t)
		copies := map[string]string{}
		fixed, movable := map[string][]int{}, map[string][]int{}
		write(t, f.main, ".env", "PORT=3000\n")
		for step := range 100 {
			name := fmt.Sprintf("copy%d", r.IntN(4))
			dir, exists := copies[name]
			if !exists {
				dir = f.copyDir(t, name)
				copies[name], fixed[name], movable[name] = dir, nil, nil
			}
			what := "plan"
			switch r.IntN(8) {
			case 0:
				what = "edit .env"
				write(t, dir, ".env", randomEnv(r))
			case 1, 2:
				what = "edit launch.json"
				var body string
				body, fixed[name], movable[name] = randomLaunch(r)
				write(t, dir, launchPath, body)
			case 3:
				what = "delete"
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				delete(copies, name)
				continue
			case 4:
				what = "edit main"
				write(t, f.main, ".env", "PORT=3000\n"+randomEnv(r))
				body, _, _ := randomLaunch(r)
				write(t, f.main, launchPath, body)
			}
			// Now and then the person marks every PORT number Do not move.
			overrides := map[string]string{}
			if r.IntN(3) == 0 {
				overrides["PORT"] = OverrideKeep
			}
			before := registryEntries(t, f)
			plan := f.manager.Plan(t.Context(), Input{MainRoot: f.main, CopyRoot: dir, Overrides: overrides})
			after := registryEntries(t, f)
			fail := func(format string, args ...any) {
				t.Helper()
				t.Fatalf("seed %d step %d (%s, %s): %s\nbefore %+v\nafter %+v\nmoved %v reserved %v busy %v",
					seed, step, what, name, fmt.Sprintf(format, args...), before, after, plan.Moved, plan.Reserved, plan.Busy)
			}
			if plan.RegistryErr != nil {
				fail("registry: %v", plan.RegistryErr)
			}

			byPath := func(list []entry, path string) entry {
				for _, e := range list {
					if e.Path == path {
						return e
					}
				}
				return entry{}
			}
			own := canonical(dir)
			mine, had := byPath(after, own), byPath(before, own)
			mainHolds := map[int]bool{}
			others, othersShared := map[int]string{}, map[int]bool{}
			for _, e := range after {
				switch {
				case e.Path == own:
				case e.Offset == 0 && len(e.Fixed) == 0:
					for _, p := range e.Ports {
						mainHolds[p] = true
					}
				default:
					for _, p := range owned(e) {
						if previous, ok := others[p]; ok {
							fail("%d is owned by %s and %s", p, previous, e.Path)
						}
						others[p] = e.Path
					}
					for _, p := range e.Fixed {
						othersShared[p] = true
					}
				}
			}
			// Planning one copy leaves every other one's entry as it was.
			for _, path := range copies {
				if path = canonical(path); path != own && !slices.Equal(byPath(before, path).Ports, byPath(after, path).Ports) {
					fail("%s changed", path)
				}
			}
			moved := slices.Collect(maps.Values(plan.Moved))
			// A preview port that would not fit stays, and is shared.
			for _, p := range movable[name] {
				if mine.Offset > 0 && p+mine.Offset > maxPort && overrides["PORT"] == "" && !slices.Contains(mine.Ports, p) {
					fail("%d does not fit and is not held", p)
				}
			}
			for _, p := range moved {
				mineNow := slices.Contains(owned(mine), p)
				clash := slices.Contains(plan.Reserved, p)
				wasMine := slices.Contains(owned(had), p)
				switch {
				case mineNow && others[p] != "":
					fail("%d is owned twice", p)
				case wasMine && (!mineNow || clash != mainHolds[p]):
					fail("%d was this copy's", p)
				case !wasMine && others[p] == "" && !othersShared[p] && !mineNow:
					fail("%d is free and was not taken", p)
				case !wasMine && (others[p] != "" || othersShared[p]) && (mineNow || !clash):
					fail("%d is another's", p)
				}
			}
			// A copy with nothing to hold leaves the registry, main entries
			// included, as it was.
			written := mine.Path != ""
			for _, p := range plan.CopyOwned {
				if written && others[p] == "" {
					fail("%d is no other copy's", p)
				}
			}
			for p := range others {
				if written && !slices.Contains(plan.CopyOwned, p) {
					fail("%d is another copy's and is not named", p)
				}
			}
			for _, p := range plan.Excepted {
				if !written {
					break
				}
				if !mainHolds[p] || others[p] != "" || othersShared[p] || overrides["PORT"] == "" {
					fail("%d should clash", p)
				}
			}
			if overrides["PORT"] != "" && written {
				for _, p := range movable[name] {
					// A number a .env file names keeps that decision, and moves.
					if plan.Moved[p] == 0 && mainHolds[p] && others[p] == "" && !othersShared[p] && !slices.Contains(plan.Excepted, p) {
						fail("%d is held by the main folder alone", p)
					}
				}
			}
			for _, p := range plan.Busy {
				if !slices.Contains(plan.Reserved, p) {
					fail("busy %d without a clash", p)
				}
			}
			for _, p := range plan.Numbers {
				if slices.Contains(plan.Reserved, p) && !slices.Contains(plan.Busy, p) {
					fail("clash on %d with no notice", p)
				}
			}
			for _, p := range fixed[name] {
				if !slices.Contains(mine.Ports, p) {
					fail("fixed %d is not held", p)
				}
			}
		}
	}
}

// A new offset does not move a port onto one of the copy's own that stays.
func TestNewOffsetAvoidsTheCopysOwnStayingPort(t *testing.T) {
	f := newFixture(t)
	dir := f.copyDir(t, "one")
	write(t, dir, launchPath, configs(`{"port":65400,"autoPort":true}`, `{"port":65500,"autoPort":true}`))
	plan := f.plan(t, dir)
	if plan.RegistryErr != nil || plan.Moved[65400] == 65500 {
		t.Fatalf("plan: %v %v", plan.RegistryErr, plan.Moved)
	}
}

// The Do not move exception is only for the project's own main folder.
func TestExceptedIsOnlyTheProjectsOwnMainFolder(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	other := f.copyDir(t, "other-project")
	write(t, other, ".env", "PORT=3000\n")
	dir := f.copyDir(t, "one")
	in := Input{MainRoot: f.main, CopyRoot: dir, Overrides: map[string]string{"PORT": OverrideKeep}}
	plan := f.manager.Plan(t.Context(), in)
	if !slices.Equal(plan.Excepted, []int{3000}) || !slices.Contains(plan.Reserved, 3000) {
		t.Fatalf("excepted %v reserved %v", plan.Excepted, plan.Reserved)
	}
	f.manager.Mains = func(context.Context) ([]Input, error) { return []Input{{MainRoot: other}}, nil }
	if plan := f.manager.Plan(t.Context(), in); len(plan.Excepted) != 0 {
		t.Fatalf("excepted = %v with another project's main folder on it", plan.Excepted)
	}
}
