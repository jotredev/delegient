package toolevents

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestEveryHarnessDeclaresItsToolCapabilities(t *testing.T) {
	seen := map[domain.AgentHarness]bool{}
	for _, c := range declared {
		if seen[c.Harness] {
			t.Errorf("%s is declared twice", c.Harness)
		}
		seen[c.Harness] = true
	}
	for _, h := range domain.AllHarnesses {
		if !seen[h] {
			t.Errorf("%s has no tool capability declaration", h)
		}
	}
	if got := len(All()); got != len(domain.AllHarnesses) {
		t.Fatalf("All() = %d declarations for %d harnesses", got, len(domain.AllHarnesses))
	}
}

func TestCapabilitiesAreTruthfulAboutTheRegistry(t *testing.T) {
	registry := Default()
	for _, c := range All() {
		_, terminal := registry.Lookup(c.Harness)
		_, chat := registry.LookupChat(c.Harness)
		registered := terminal || chat
		for _, s := range c.Sources {
			if s.Source == domain.ToolSourceChat && (s.Status == SupportProvided) != chat {
				t.Errorf("%s: chat adapter registered = %v but chat source = %s", c.Harness, chat, s.Status)
			}
		}
		if registered != (c.Status == SupportProvided) {
			t.Errorf("%s: adapter registered = %v but status = %s", c.Harness, registered, c.Status)
		}
		if len(c.Fields) != len(allFields) {
			t.Errorf("%s declares %d fields, want %d", c.Harness, len(c.Fields), len(allFields))
		}
		for _, f := range c.Fields {
			switch f.Status {
			case SupportProvided:
				if f.Source == "" {
					t.Errorf("%s.%s is provided from no source", c.Harness, f.Field)
				}
			case SupportNotYet, SupportNotAvailable:
				if f.Reason == "" {
					t.Errorf("%s.%s is %s without a reason", c.Harness, f.Field, f.Status)
				}
			default:
				t.Errorf("%s.%s has status %q", c.Harness, f.Field, f.Status)
			}
		}
	}
}

func TestClaudeCodeProvidesEveryField(t *testing.T) {
	for _, c := range All() {
		if c.Harness != domain.HarnessClaudeCode {
			continue
		}
		for _, f := range c.Fields {
			if f.Status != SupportProvided || f.Source != domain.ToolSourceHook {
				t.Errorf("claude-code.%s = %+v", f.Field, f)
			}
		}
		return
	}
	t.Fatal("claude-code not declared")
}

func TestKindsFollowTheDeclaredStatus(t *testing.T) {
	valid := map[string]bool{}
	for _, k := range allKinds {
		valid[k] = true
	}
	registry := Default()
	for _, c := range All() {
		for _, s := range c.Sources {
			if s.Status != SupportProvided && len(s.Kinds) != 0 {
				t.Errorf("%s: %s source is %s but lists kinds %v", c.Harness, s.Source, s.Status, s.Kinds)
			}
			if s.Status == SupportProvided && len(s.Kinds) == 0 {
				t.Errorf("%s: %s source is provided but lists no kind", c.Harness, s.Source)
			}
			for _, k := range s.Kinds {
				if !valid[k] {
					t.Errorf("%s: unknown kind %q", c.Harness, k)
				}
			}
		}
		kinds := c.Kinds()
		if c.Status == SupportProvided && len(kinds) == 0 {
			t.Errorf("%s is provided but lists no kind", c.Harness)
		}
		if c.Status != SupportProvided && len(kinds) != 0 {
			t.Errorf("%s is %s but lists kinds %v", c.Harness, c.Status, kinds)
		}
		// An adapter that is registered but unverified lists no kind of its own
		// terminal source.
		if _, registered := registry.adapters[c.Harness]; registered {
			if _, verified := registry.Lookup(c.Harness); !verified {
				for _, s := range c.Sources {
					if s.Source != domain.ToolSourceChat && len(s.Kinds) != 0 {
						t.Errorf("%s: unverified adapter lists %s kinds %v", c.Harness, s.Source, s.Kinds)
					}
				}
			}
		}
	}
}
