package domain

import (
	"reflect"
	"testing"
)

func TestRulesAllPassed(t *testing.T) {
	mk := func(s ...ReviewRuleStatus) ReviewRun {
		var r ReviewRun
		for _, st := range s {
			r.RuleChecks = append(r.RuleChecks, ReviewRuleCheck{Status: st})
		}
		return r
	}
	tests := []struct {
		name string
		run  ReviewRun
		want bool
	}{
		{"none", mk(), false},
		{"all passed", mk(ReviewRuleStatusPassed, ReviewRuleStatusPassed), true},
		{"one pending", mk(ReviewRuleStatusPassed, ReviewRuleStatusPending), false},
		{"one failed", mk(ReviewRuleStatusPassed, ReviewRuleStatusFailed), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.run.RulesAllPassed(); got != tc.want {
				t.Fatalf("RulesAllPassed() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFailedRulesReturnsOnlyFailedInOrder(t *testing.T) {
	run := ReviewRun{RuleChecks: []ReviewRuleCheck{
		{ID: "a", Status: ReviewRuleStatusFailed},
		{ID: "b", Status: ReviewRuleStatusPassed},
		{ID: "c", Status: ReviewRuleStatusPending},
		{ID: "d", Status: ReviewRuleStatusFailed},
	}}
	var ids []string
	for _, r := range run.FailedRules() {
		ids = append(ids, r.ID)
	}
	if want := []string{"a", "d"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("FailedRules ids = %v, want %v", ids, want)
	}
}

func TestReviewRuleStatusValidRejectsPending(t *testing.T) {
	if ReviewRuleStatusPending.Valid() {
		t.Fatal("pending must not be reportable")
	}
	if !ReviewRuleStatusPassed.Valid() || !ReviewRuleStatusFailed.Valid() {
		t.Fatal("passed and failed must be valid")
	}
	if ReviewRuleStatus("bogus").Valid() {
		t.Fatal("unknown status must be invalid")
	}
}
