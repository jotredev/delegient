package domain

import (
	"fmt"
	"strings"
)

// TaskType is the kind of work a worker session does. Empty means the task has
// no type; it is the only value a session created before task types carries.
type TaskType string

// The six task types.
const (
	TaskTypeFeat     TaskType = "feat"
	TaskTypeFix      TaskType = "fix"
	TaskTypeRefactor TaskType = "refactor"
	TaskTypeDocs     TaskType = "docs"
	TaskTypeChore    TaskType = "chore"
	TaskTypeTest     TaskType = "test"
)

// AllTaskTypes lists every task type in display order.
var AllTaskTypes = []TaskType{
	TaskTypeFeat, TaskTypeFix, TaskTypeRefactor, TaskTypeDocs, TaskTypeChore, TaskTypeTest,
}

// Valid reports whether t is a known task type. The empty type is valid.
func (t TaskType) Valid() bool {
	if t == "" {
		return true
	}
	for _, known := range AllTaskTypes {
		if t == known {
			return true
		}
	}
	return false
}

// ParseTaskType reads a task type typed by a person or an agent: it trims
// spaces and ignores case, and rejects anything outside the six types.
func ParseTaskType(s string) (TaskType, error) {
	t := TaskType(strings.ToLower(strings.TrimSpace(s)))
	if t == "" || !t.Valid() {
		names := make([]string, len(AllTaskTypes))
		for i, known := range AllTaskTypes {
			names[i] = string(known)
		}
		return "", fmt.Errorf("unknown task type %q: use one of %s", strings.TrimSpace(s), strings.Join(names, ", "))
	}
	return t, nil
}
