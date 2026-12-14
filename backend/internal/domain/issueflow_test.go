package domain

import (
	"strings"
	"testing"
)

func TestIssueBranchName(t *testing.T) {
	cases := []struct {
		kind  string
		n     int
		title string
		want  string
	}{
		{"feat", 40, "Login social", "feat/40-login-social"},
		{"fix", 41, "Token caducado!", "fix/41-token-caducado"},
		{"feature", 7, "A  B", "feat/7-a-b"},
		{"bug", 9, "Crash", "fix/9-crash"},
		{"", 5, "Misc", "chore/5-misc"},
		{"feat", 3, "Ñandú rápido", "feat/3-nandu-rapido"},
		{"docs", 2, "  --Hello, World--  ", "docs/2-hello-world"},
	}
	for _, tc := range cases {
		if got := IssueBranchName(tc.kind, tc.n, tc.title); got != tc.want {
			t.Errorf("IssueBranchName(%q,%d,%q) = %q, want %q", tc.kind, tc.n, tc.title, got, tc.want)
		}
	}
	long := IssueBranchName("feat", 8, strings.Repeat("x", 200))
	if !strings.HasPrefix(long, "feat/8-") || len(long) > 60 {
		t.Errorf("long branch %q: want prefix feat/8- and len <= 60, got len %d", long, len(long))
	}
	if got := IssueBranchName("feat", 8, "!!!"); got != "feat/8" {
		t.Errorf("empty slug = %q, want feat/8", got)
	}
}

func TestClosesLine(t *testing.T) {
	cases := []struct {
		parent int
		subs   []int
		want   string
	}{
		{19, []int{30, 29}, "Closes #19, #29, #30"},
		{19, nil, "Closes #19"},
		{19, []int{29, 29, 19}, "Closes #19, #29"},
	}
	for _, tc := range cases {
		if got := ClosesLine(tc.parent, tc.subs); got != tc.want {
			t.Errorf("ClosesLine(%d,%v) = %q, want %q", tc.parent, tc.subs, got, tc.want)
		}
	}
}
