package claudecode

import "testing"

func TestReviewerSubmitCommandAllowed(t *testing.T) {
	post := func(body string) string {
		return `printf '%s' '{"event":"COMMENT","body":"` + body + `"}' | ` +
			`gh api --method POST repos/acme/app/pulls/12/reviews --input - --jq '.id'`
	}
	submit := func(session string) string {
		return `printf '%s' 'ok' | delegient review submit --session ` + session + ` --run run-1 --verdict approved --body -`
	}
	submitWithRules := func(session, rules string) string {
		return `printf '%s' 'ok' | delegient review submit --session ` + session + ` --run run-1 --verdict changes_requested --review-id 7 ` + rules + ` --body -`
	}
	heredocSubmit := func(session, flags string) string {
		return `delegient review submit --session ` + session + ` --run run-1 --verdict approved ` + flags + ` --body - <<'DELEGIENT_REVIEW_EOF'` + "\nLooks good.\nDELEGIENT_REVIEW_EOF"
	}
	tests := []struct {
		name    string
		command string
		worker  string
		want    bool
	}{
		{"review POST", post("looks good"), "w-1", true},
		{"apostrophe escaped as '\\''", post(`it'\''s fine`), "w-1", true},
		{"apostrophe escaped as '\"'\"'", post(`it'"'"'s fine`), "w-1", true},
		{"command substitution between quotes", post(`x'"$(id)"'y`), "w-1", false},
		{"unescaped apostrophe", post(`it's fine`), "w-1", false},
		{"chained command", post("ok") + "; touch pwned", "w-1", false},
		{"submit for the worker", submit("w-1"), "w-1", true},
		{"submit for another worker", submit("w-2"), "w-1", false},
		{"submit for a dotted worker id", submit("acme.dev-2"), "acme.dev-2", true},
		{"submit for a dotted prefix of the worker", submit("acme.dev"), "acme.dev-2", false},
		{"submit with a trailing dot", submit("acme."), "acme.", false},
		{"launch without a worker", post("ok"), "", false},
		{"submit with rules", submitWithRules("w-1", `--rule 'AGENTS.md:57=passed' --rule 'delegient:tests=failed'`), "w-1", true},
		{"submit with a rule from a nested path", submitWithRules("w-1", `--rule '.agents/rules/no-env.md:3=passed'`), "w-1", true},
		{"heredoc submit with rules", heredocSubmit("w-1", `--review-id 42 --rule 'AGENTS.md:57=passed' --rule 'delegient:tests=passed'`), "w-1", true},
		{"heredoc submit with rules without a review id", heredocSubmit("w-1", `--rule 'AGENTS.md:57=failed'`), "w-1", true},
		{"rule with another value", submitWithRules("w-1", `--rule 'AGENTS.md:57=maybe'`), "w-1", false},
		{"rule without quotes", submitWithRules("w-1", `--rule AGENTS.md:57=passed`), "w-1", false},
		{"rule with an unclosed quote", submitWithRules("w-1", `--rule 'AGENTS.md:57=passed`), "w-1", false},
		{"rule with = inside the id", submitWithRules("w-1", `--rule 'AGENTS.md=57=passed'`), "w-1", false},
		{"rule smuggling a command", submitWithRules("w-1", `--rule 'AGENTS.md:57=passed'; touch pwned; echo '`), "w-1", false},
		{"rule with command substitution", submitWithRules("w-1", `--rule '$(id)=passed'`), "w-1", false},
		{"rule after the body flag", `printf '%s' 'ok' | delegient review submit --session w-1 --run run-1 --verdict approved --body - --rule 'AGENTS.md:57=passed'`, "w-1", false},
		{"submit with rules for another worker", submitWithRules("w-2", `--rule 'AGENTS.md:57=passed'`), "w-1", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ReviewerSubmitCommandAllowed(tt.command, tt.worker); got != tt.want {
				t.Fatalf("ReviewerSubmitCommandAllowed(%q) = %v, want %v", tt.command, got, tt.want)
			}
		})
	}
}
