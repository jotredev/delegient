package domain

import (
	"strings"
	"testing"
)

func TestParseTaskType(t *testing.T) {
	for _, want := range AllTaskTypes {
		got, err := ParseTaskType(string(want))
		if err != nil || got != want {
			t.Fatalf("ParseTaskType(%q) = %q, %v", want, got, err)
		}
	}
	if got, err := ParseTaskType(" FIX "); err != nil || got != TaskTypeFix {
		t.Fatalf("ParseTaskType(\" FIX \") = %q, %v", got, err)
	}
	_, err := ParseTaskType("bug")
	if err == nil {
		t.Fatal("ParseTaskType(\"bug\") accepted an unknown type")
	}
	for _, name := range []string{"feat", "fix", "refactor", "docs", "chore", "test"} {
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("error %q does not list %q", err, name)
		}
	}
}

func TestTaskTypeValid(t *testing.T) {
	if !TaskType("").Valid() {
		t.Fatal("the empty task type must be valid")
	}
	for _, tt := range AllTaskTypes {
		if !tt.Valid() {
			t.Fatalf("%q must be valid", tt)
		}
	}
	if TaskType("bug").Valid() {
		t.Fatal("an unknown task type must be invalid")
	}
}
