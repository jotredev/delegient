package domain

import "testing"

func TestReviewDeniedLabel(t *testing.T) {
	const secret = "s3cr3t-token"
	cases := []struct{ tool, command, want string }{
		{"Bash", "git push origin " + secret, "git push"},
		{"Bash", "rtk git diff " + secret, "git diff"},
		{"Bash", "rtk proxy git log --grep=" + secret, "git log"},
		{"Bash", "git -C /tmp/" + secret + " diff", "git"},
		{"Bash", "gh api repos/o/r/pulls/1/reviews -f body=" + secret, "gh api"},
		{"Bash", "gh pr merge 1 --body " + secret, "gh pr merge"},
		{"Bash", "gh pr " + secret, "gh pr"},
		{"Bash", "curl -H 'Authorization: " + secret + "' https://x", "curl"},
		{"Bash", secret + " --flag", "other"},
		{"Bash", "TOKEN=" + secret + " git push", "other"},
		{"Bash", "rtk " + secret, "other"},
		{"Bash", "'git' push " + secret, "other"},
		{"Bash", "", "other"},
		{"Write", "", "Write"},
		{"WebFetch", "", "WebFetch"},
		{"mcp__vendor__" + secret, "", "other"},
		{secret, "git diff", "other"},
		{"", "", "other"},
	}
	for _, tc := range cases {
		if got := ReviewDeniedLabel(tc.tool, tc.command); got != tc.want {
			t.Errorf("ReviewDeniedLabel(%q, %q) = %q, want %q", tc.tool, tc.command, got, tc.want)
		}
		got := ReviewDeniedLabel(tc.tool, tc.command)
		if again := NormalizeReviewDeniedLabel(got); again != got {
			t.Errorf("NormalizeReviewDeniedLabel(%q) = %q, want unchanged", got, again)
		}
	}
	if got := NormalizeReviewDeniedLabel("git push " + secret); got != "other" {
		t.Errorf("unknown stored label = %q, want other", got)
	}
}
