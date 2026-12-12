package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClassifyTool(t *testing.T) {
	cases := []struct {
		tool, input, kind, server, name string
	}{
		{"mcp__github__create_issue", ``, "mcp", "github", "create_issue"},
		{"mcp__a__b__c", ``, "mcp", "a", "b__c"},
		{"Skill", `{"skill":"brainstorming"}`, "skill", "", "brainstorming"},
		{"Skill", `{}`, "skill", "", "Skill"},
		{"Bash", `{"command":"ls"}`, "command", "", "Bash"},
		{"Read", `{"file_path":"/etc/passwd"}`, "", "", "Read"},
		{"mcp__broken", ``, "", "", "mcp__broken"},
	}
	for _, c := range cases {
		kind, server, name := ClassifyTool(c.tool, []byte(c.input))
		if kind != c.kind || server != c.server || name != c.name {
			t.Errorf("%s: got %q %q %q, want %q %q %q", c.tool, kind, server, name, c.kind, c.server, c.name)
		}
	}
}

func TestOutputExcerptKeepsHeadAndTail(t *testing.T) {
	long := "HEAD" + strings.Repeat("x", 40_000) + "TAIL"
	got := ExcerptHeadTail(long, MaxToolCallOutputBytes)
	if len(got) > MaxToolCallOutputBytes || !strings.HasPrefix(got, "HEAD") || !strings.HasSuffix(got, "TAIL") || !strings.Contains(got, "truncated") {
		t.Fatalf("excerpt len=%d head=%q tail=%q", len(got), got[:8], got[len(got)-8:])
	}
	if short := ExcerptHeadTail("short", 100); short != "short" {
		t.Fatalf("short output must pass through, got %q", short)
	}
	multi := strings.Repeat("é", 20_000)
	if out := ExcerptHeadTail(multi, 1001); !utf8.ValidString(out) || len(out) > 1001 {
		t.Fatalf("excerpt must stay valid UTF-8 within the cap (len %d)", len(out))
	}
	if cmd := CapToolCallCommand(strings.Repeat("a", 10_000)); len(cmd) != MaxToolCallCommandBytes {
		t.Fatalf("command cap = %d", len(cmd))
	}
}
