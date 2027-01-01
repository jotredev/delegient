package domain_test

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestPortOverridesValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		overrides map[string]string
		ok        bool
	}{
		"empty":     {nil, true},
		"move keep": {map[string]string{"PORT": "move", "REDIS_URL": "keep"}, true},
		"bad value": {map[string]string{"PORT": "3100"}, false},
		"bad name":  {map[string]string{"A B": "move"}, false},
	} {
		err := domain.ProjectConfig{PortOverrides: tc.overrides}.Validate()
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
