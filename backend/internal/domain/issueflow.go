package domain

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

const issueBranchMaxLen = 60

// IssueBranchName builds the issue branch name "<type>/<n>-<slug>" for a
// parent issue. Unknown kinds fall back to "chore"; the whole name is capped
// at 60 characters.
func IssueBranchName(kind string, number int, title string) string {
	prefix := fmt.Sprintf("%s/%d", issueBranchType(kind), number)
	slug := issueSlug(title)
	if slug == "" {
		return prefix
	}
	branch := prefix + "-" + slug
	if len(branch) > issueBranchMaxLen {
		branch = strings.TrimRight(branch[:issueBranchMaxLen], "-")
	}
	return branch
}

func issueBranchType(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "feat", "feature":
		return "feat"
	case "fix", "bug":
		return "fix"
	case "refactor":
		return "refactor"
	case "docs":
		return "docs"
	case "test":
		return "test"
	default:
		return "chore"
	}
}

func issueSlug(title string) string {
	folded, _, err := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC), title)
	if err != nil {
		folded = title
	}
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(folded) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			continue
		}
		dash = true
	}
	return b.String()
}

// ClosesLine returns the "Closes #parent, #sub..." line for the final PR:
// parent first, sub-issues sorted and deduplicated.
func ClosesLine(parent int, subs []int) string {
	seen := map[int]bool{parent: true}
	rest := make([]int, 0, len(subs))
	for _, n := range subs {
		if !seen[n] {
			seen[n] = true
			rest = append(rest, n)
		}
	}
	sort.Ints(rest)
	parts := make([]string, 0, 1+len(rest))
	parts = append(parts, fmt.Sprintf("#%d", parent))
	for _, n := range rest {
		parts = append(parts, fmt.Sprintf("#%d", n))
	}
	return "Closes " + strings.Join(parts, ", ")
}
