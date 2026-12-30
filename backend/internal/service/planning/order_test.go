package planning_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
)

// ordered creates one idea per title, each later than the one before.
func ordered(f *fixture, titles ...string) map[string]string {
	f.t.Helper()
	ids := map[string]string{}
	for _, title := range titles {
		f.now = f.now.Add(time.Minute)
		idea, err := f.svc.CreateIdea(context.Background(), "p", planning.IdeaInput{Title: title}, planning.Actor{})
		if err != nil {
			f.t.Fatal(err)
		}
		ids[title] = idea.ID
	}
	return ids
}

func order(f *fixture) string {
	f.t.Helper()
	ideas, err := f.svc.Ideas(context.Background(), "p")
	if err != nil {
		f.t.Fatal(err)
	}
	titles := make([]string, len(ideas))
	for i, idea := range ideas {
		titles[i] = idea.Title
	}
	return strings.Join(titles, " ")
}

func move(f *fixture, id string, in planning.MoveInput) {
	f.t.Helper()
	if err := f.svc.MoveIdea(context.Background(), id, in); err != nil {
		f.t.Fatal(err)
	}
}

func TestIdeaOrderIsSavedAndSurvivesARestart(t *testing.T) {
	f := newFixture(t)
	ids := ordered(f, "A", "B", "C", "D")
	if got := order(f); got != "A B C D" {
		t.Fatalf("new ideas go at the end: %q", got)
	}
	move(f, ids["D"], planning.MoveInput{BeforeIdeaID: ids["A"]})
	move(f, ids["A"], planning.MoveInput{AfterIdeaID: ids["C"]})
	if got := order(f); got != "D B C A" {
		t.Fatalf("order after two moves = %q", got)
	}
	f.restart()
	if got := order(f); got != "D B C A" {
		t.Fatalf("order after a restart = %q", got)
	}
	ordered(f, "E")
	if got := order(f); got != "D B C A E" {
		t.Fatalf("a new idea moved the ordered ones: %q", got)
	}
}

func TestEditingOrFinishingAnIdeaKeepsItsPlace(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ids := ordered(f, "A", "B", "C")
	before, err := f.svc.Idea(ctx, ids["B"])
	if err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Hour)
	move(f, ids["B"], planning.MoveInput{BeforeIdeaID: ids["A"]})
	moved, err := f.svc.Idea(ctx, ids["B"])
	if err != nil {
		t.Fatal(err)
	}
	if !moved.UpdatedAt.Equal(before.UpdatedAt) || moved.Version != before.Version {
		t.Fatalf("moving counted as activity: %v -> %v", before.UpdatedAt, moved.UpdatedAt)
	}
	body := "changed"
	if _, err := f.svc.UpdateIdea(ctx, ids["C"], planning.IdeaPatch{Version: 1, Body: &body}, planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	for _, done := range []bool{true, false} {
		if _, err := f.svc.SetDone(ctx, ids["A"], done); err != nil {
			t.Fatal(err)
		}
	}
	if got := order(f); got != "B A C" {
		t.Fatalf("order after edits = %q", got)
	}
}

// With a filter on, the wall moves an idea next to a visible one; the hidden
// ideas h1 and h2 keep their order among all the rest.
func TestMovingAmongFilteredIdeasKeepsHiddenOnesInPlace(t *testing.T) {
	f := newFixture(t)
	ids := ordered(f, "v1", "h1", "v2", "h2", "v3")
	move(f, ids["v3"], planning.MoveInput{BeforeIdeaID: ids["v1"]})
	if got := order(f); got != "v3 v1 h1 v2 h2" {
		t.Fatalf("moved first = %q", got)
	}
	move(f, ids["v3"], planning.MoveInput{AfterIdeaID: ids["v2"]})
	if got := order(f); got != "v1 h1 v2 v3 h2" {
		t.Fatalf("moved down = %q", got)
	}
}

func TestConcurrentMovesLoseNoIdea(t *testing.T) {
	f := newFixture(t)
	ids := ordered(f, "A", "B", "C", "D", "E")
	var wg sync.WaitGroup
	for _, title := range []string{"B", "C", "D", "E"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := f.svc.MoveIdea(context.Background(), ids[title], planning.MoveInput{BeforeIdeaID: ids["A"]}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	got := strings.Fields(order(f))
	if len(got) != 5 || got[4] != "A" {
		t.Fatalf("order after concurrent moves = %v", got)
	}
}

func TestAMoveThatCannotBeSavedChangesNothing(t *testing.T) {
	f := newFixture(t)
	ids := ordered(f, "A", "B", "C")
	for name, tc := range map[string]struct {
		id, code string
		in       planning.MoveInput
	}{
		"no neighbour":      {ids["A"], "PLANNING_MOVE_INVALID", planning.MoveInput{}},
		"two neighbours":    {ids["A"], "PLANNING_MOVE_INVALID", planning.MoveInput{BeforeIdeaID: ids["B"], AfterIdeaID: ids["C"]}},
		"next to itself":    {ids["A"], "PLANNING_MOVE_INVALID", planning.MoveInput{BeforeIdeaID: ids["A"]}},
		"deleted neighbour": {ids["C"], "PLANNING_IDEA_NOT_FOUND", planning.MoveInput{BeforeIdeaID: "gone"}},
		"deleted idea":      {"gone", "PLANNING_IDEA_NOT_FOUND", planning.MoveInput{BeforeIdeaID: ids["A"]}},
	} {
		err := f.svc.MoveIdea(context.Background(), tc.id, tc.in)
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != tc.code {
			t.Errorf("%s: %v, want %s", name, err, tc.code)
		}
	}
	if got := order(f); got != "A B C" {
		t.Fatalf("order after refused moves = %q", got)
	}
}
