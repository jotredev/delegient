package workflow

import (
	"regexp"
	"strings"
)

// briefSections is what the fixed headings of a sub-issue body hold. A section
// the body does not have, or leaves empty, stays at its zero value: nothing is
// ever invented.
type briefSections struct {
	Goal         string
	Context      string
	MayTouch     []string
	MustNotTouch []string
	Criteria     []sectionCriterion
	Delivery     []string
}

// sectionCriterion is one bullet of "## Acceptance criteria".
type sectionCriterion struct {
	Text       string
	HowChecked string
}

type sectionKind int

const (
	sectionNone sectionKind = iota
	sectionGoal
	sectionContext
	sectionMayTouch
	sectionMustNotTouch
	sectionCriteria
	sectionDelivery
)

var sectionByHeading = map[string]sectionKind{
	"goal":                sectionGoal,
	"context":             sectionContext,
	"may touch":           sectionMayTouch,
	"must not touch":      sectionMustNotTouch,
	"acceptance criteria": sectionCriteria,
	"delivery":            sectionDelivery,
}

var (
	headingRe = regexp.MustCompile(`^ {0,3}#{2,3}[ \t]+(.*?)[ \t]*#*[ \t]*$`)
	bulletRe  = regexp.MustCompile(`^([ \t]*)(?:[-*+]|\d+[.)])[ \t]+(.*)$`)
	checkRe   = regexp.MustCompile(`^\[[ xX]\][ \t]+`)
	// checkedByRe is the separator between a criterion and how it is checked:
	// " — checked by: ", " - checked by: " or "—checked by:".
	checkedByRe = regexp.MustCompile(`(?i)(?:[ \t]+[-–—][ \t]*|[ \t]*—[ \t]*)checked by[ \t]*:[ \t]*`)
)

// parseBriefSections reads the fixed sections of a sub-issue body. Headings are
// matched case-insensitively at level 2 or 3, in any order; any other heading
// ends the section before it and is ignored; the first occurrence of a section
// wins. Text inside a code fence never counts as a heading.
func parseBriefSections(body string) briefSections {
	var out briefSections
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n"), "\n")

	seen := map[sectionKind]bool{}
	cur := sectionNone
	var block []string
	flush := func() {
		if cur != sectionNone {
			out.assign(cur, block)
		}
		block = nil
	}
	inFence := false
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") || strings.HasPrefix(strings.TrimSpace(line), "~~~") {
			inFence = !inFence
		}
		if !inFence {
			if m := headingRe.FindStringSubmatch(line); m != nil {
				flush()
				kind := sectionByHeading[strings.ToLower(strings.Join(strings.Fields(m[1]), " "))]
				if kind != sectionNone && seen[kind] {
					kind = sectionNone
				}
				seen[kind] = true
				cur = kind
				continue
			}
		}
		if cur != sectionNone {
			block = append(block, line)
		}
	}
	flush()
	return out
}

func (s *briefSections) assign(kind sectionKind, block []string) {
	switch kind {
	case sectionGoal:
		s.Goal = strings.TrimSpace(strings.Join(block, "\n"))
	case sectionContext:
		s.Context = strings.TrimSpace(strings.Join(block, "\n"))
	case sectionMayTouch:
		s.MayTouch = bulletItems(block)
	case sectionMustNotTouch:
		s.MustNotTouch = bulletItems(block)
	case sectionDelivery:
		s.Delivery = bulletItems(block)
	case sectionCriteria:
		for _, item := range bulletItems(block) {
			c := sectionCriterion{Text: item}
			if loc := checkedByRe.FindStringIndex(item); loc != nil {
				c.Text = strings.TrimSpace(item[:loc[0]])
				c.HowChecked = strings.TrimSpace(item[loc[1]:])
			}
			if c.Text == "" {
				continue
			}
			s.Criteria = append(s.Criteria, c)
		}
	}
}

// bulletItems returns the items of a list block: one per bullet (-, * or 1.),
// an indented line continuing the item above it, and a plain line standing as
// an item of its own. It returns nil when there is no item.
func bulletItems(block []string) []string {
	var items []string
	open := false
	for _, line := range block {
		if strings.TrimSpace(line) == "" {
			open = false
			continue
		}
		if m := bulletRe.FindStringSubmatch(line); len(m) > 2 && len(m[1]) < 4 {
			items = append(items, checkRe.ReplaceAllString(strings.TrimSpace(m[2]), ""))
			open = true
			continue
		}
		text := strings.TrimSpace(line)
		if open && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			items[len(items)-1] += " " + text
			continue
		}
		items = append(items, text)
		open = true
	}
	kept := items[:0]
	for _, it := range items {
		if strings.TrimSpace(it) != "" {
			kept = append(kept, it)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}
