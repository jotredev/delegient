package domain

import (
	"strings"
	"testing"
)

func workerLimit(n int) *int { return &n }

func TestWorkerLimitDefaultsToFive(t *testing.T) {
	limit, unlimited := ProjectConfig{}.WorkerLimit()
	if limit != 5 || unlimited {
		t.Fatalf("WorkerLimit() = %d, %t; want 5, false", limit, unlimited)
	}
}

func TestWorkerLimitZeroIsUnlimited(t *testing.T) {
	limit, unlimited := ProjectConfig{MaxParallelWorkers: workerLimit(0)}.WorkerLimit()
	if limit != 0 || !unlimited {
		t.Fatalf("WorkerLimit() = %d, %t; want 0, true", limit, unlimited)
	}
}

func TestWorkerLimitKeepsAllowedValues(t *testing.T) {
	for _, n := range []int{1, 3, 5, 10, 20} {
		cfg := ProjectConfig{MaxParallelWorkers: workerLimit(n)}
		if err := cfg.Validate(); err != nil {
			t.Fatalf("Validate(%d) = %v; want nil", n, err)
		}
		limit, unlimited := cfg.WorkerLimit()
		if limit != n || unlimited {
			t.Fatalf("WorkerLimit() = %d, %t; want %d, false", limit, unlimited, n)
		}
	}
	if err := (ProjectConfig{MaxParallelWorkers: workerLimit(0)}).Validate(); err != nil {
		t.Fatalf("Validate(unlimited) = %v; want nil", err)
	}
}

func TestValidateRejectsWorkerLimitOutsideTheList(t *testing.T) {
	for _, n := range []int{2, 7, -1, 21} {
		err := ProjectConfig{MaxParallelWorkers: workerLimit(n)}.Validate()
		if err == nil || !strings.Contains(err.Error(), "maxParallelWorkers") {
			t.Fatalf("Validate(%d) = %v; want an error naming maxParallelWorkers", n, err)
		}
	}
}
