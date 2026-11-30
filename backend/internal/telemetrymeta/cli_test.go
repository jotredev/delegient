package telemetrymeta

import "testing"

func TestNormalizeCommandPath(t *testing.T) {
	if got := NormalizeCommandPath("  DELEGIENT   Hooks  claude-code  post-tool-use "); got != "delegient hooks claude-code post-tool-use" {
		t.Fatalf("NormalizeCommandPath = %q, want normalized lowercase fields", got)
	}
}

func TestIsRoutineInternalCLICommandNormalizesLegacyShapes(t *testing.T) {
	for _, commandPath := range []string{
		"delegient hooks",
		"delegient  hooks",
		"Delegient HOOKS",
		"delegient hooks claude-code post-tool-use",
		"delegient session get sess-123",
		"delegient project ls",
		"delegient pty-host session-1",
		"delegient unreal-provider /tmp/config.json",
	} {
		if !IsRoutineInternalCLICommand(commandPath) {
			t.Errorf("IsRoutineInternalCLICommand(%q) = false, want true", commandPath)
		}
	}
}

func TestCLIActorTypeKeepsKnownLegacyUserCommands(t *testing.T) {
	for _, commandPath := range []string{
		"delegient agent ls",
		"delegient session claim-pr",
		"delegient session interrupt",
		"delegient dev import-projects",
		"delegient project orchestration get",
		"delegient project orchestration set",
		"ao handoff",
		"ao smoke list",
		"ao smoke set",
	} {
		if got := CLIActorType("", commandPath); got != "user" {
			t.Errorf("CLIActorType(%q) = %q, want user", commandPath, got)
		}
	}
}

func TestCLIActorTypeTreatsInternalAgentHandoffAsSystemByDefault(t *testing.T) {
	for _, commandPath := range []string{
		"delegient session handoff",
		"delegient session handoff submit",
	} {
		if got := CLIActorType("", commandPath); got != "system" {
			t.Errorf("CLIActorType(%q) = %q, want system", commandPath, got)
		}
	}
}

func TestCLIActorTypeSystemCommandsOverrideExplicitActor(t *testing.T) {
	for _, tc := range []struct {
		actorType   string
		commandPath string
	}{
		{actorType: "user", commandPath: "delegient daemon"},
		{actorType: "agent", commandPath: "delegient start"},
		{actorType: "user", commandPath: "Delegient  AGENT-PROCESS  SUPERVISE"},
	} {
		if got := CLIActorType(tc.actorType, tc.commandPath); got != "system" {
			t.Errorf("CLIActorType(%q, %q) = %q, want system", tc.actorType, tc.commandPath, got)
		}
	}
}

func TestCLIActorTypeKeepsConservativeFallback(t *testing.T) {
	for _, tc := range []struct {
		actorType   string
		commandPath string
		want        string
	}{
		{actorType: "agent", commandPath: "ao surprise", want: "agent"},
		{actorType: "user", commandPath: "ao surprise", want: "user"},
		{actorType: "system", commandPath: "delegient spawn", want: "system"},
		{commandPath: "delegient daemon", want: "system"},
		{commandPath: "delegient spawn", want: "user"},
		{commandPath: "ao surprise", want: "system"},
	} {
		if got := CLIActorType(tc.actorType, tc.commandPath); got != tc.want {
			t.Errorf("CLIActorType(%q, %q) = %q, want %q", tc.actorType, tc.commandPath, got, tc.want)
		}
	}
}
