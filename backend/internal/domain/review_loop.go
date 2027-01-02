package domain

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// ReviewFinding is one error a reviewer reported, graded by the reviewer.
type ReviewFinding struct {
	Severe bool
	Text   string
}

// A reviewer lists each error in its submitted body as "- [severe] text" or
// "- [minor] text", one per line.
var reviewFindingLine = regexp.MustCompile(`(?im)^[ \t]*[-*][ \t]*\[(severe|minor)\][ \t]*(\S.*?)[ \t\r]*$`)

// ReviewFindings reads the errors of one run. A run that asks for changes
// without grading anything, or that failed a project rule, counts as severe:
// an ungraded error must never pass as minor.
func ReviewFindings(run ReviewRun) []ReviewFinding {
	if run.Verdict != VerdictChangesRequested {
		return nil
	}
	var out []ReviewFinding
	for _, m := range reviewFindingLine.FindAllStringSubmatch(run.Body, -1) {
		out = append(out, ReviewFinding{Severe: strings.EqualFold(m[1], "severe"), Text: m[2]})
	}
	for _, rule := range run.FailedRules() {
		out = append(out, ReviewFinding{Severe: true, Text: rule.ID + ": " + rule.Text})
	}
	if len(out) == 0 {
		out = append(out, ReviewFinding{Severe: true, Text: strings.TrimSpace(run.Body)})
	}
	return out
}

// ReviewLoop is where a pull request stands in its correction rounds. It is
// derived from the stored runs, so it survives a restart and a repeated
// observation.
type ReviewLoop struct {
	// Round counts the heads an automatic or agent pass asked changes for. A
	// pass a person asked for spends no round.
	Round int
	// Limit is the project's maximum; 0 is unlimited.
	Limit int
}

// LoopFor reads the rounds of prURL from its session's runs.
func LoopFor(runs []ReviewRun, prURL string, limit int) ReviewLoop {
	heads := map[string]bool{}
	for _, run := range runs {
		if run.PRURL == prURL && run.TriggerSource != ReviewTriggerManual && run.Verdict == VerdictChangesRequested {
			heads[run.TargetSHA] = true
		}
	}
	return ReviewLoop{Round: len(heads), Limit: limit}
}

// Exhausted reports that the last verdict has no correction round left: round N
// is the correction after the Nth rejection, so rejection N+1 stops.
func (l ReviewLoop) Exhausted() bool { return l.Limit > 0 && l.Round > l.Limit }

// HeadFindings returns the errors open at headSHA: those of each reviewer's
// latest verdict on that head.
func HeadFindings(runs []ReviewRun, prURL, headSHA string) []ReviewFinding {
	latest := map[ReviewerHarness]ReviewRun{}
	for _, run := range runs {
		if run.PRURL != prURL || run.TargetSHA != headSHA || run.Verdict == VerdictNone {
			continue
		}
		if cur, ok := latest[run.Harness]; !ok || run.CreatedAt.After(cur.CreatedAt) {
			latest[run.Harness] = run
		}
	}
	// Sorted so that the same runs always read the same.
	out := make([]ReviewFinding, 0, len(latest))
	for _, harness := range slices.Sorted(maps.Keys(latest)) {
		out = append(out, ReviewFindings(latest[harness])...)
	}
	return out
}

// HasSevereFinding reports whether any finding is severe.
func HasSevereFinding(findings []ReviewFinding) bool {
	for _, f := range findings {
		if f.Severe {
			return true
		}
	}
	return false
}
