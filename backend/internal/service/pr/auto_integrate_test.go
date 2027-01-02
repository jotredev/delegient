package pr

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type integrateCase struct {
	pr       domain.PullRequest
	scm      *fakeSCMAction
	project  SubPRProject
	verdicts *fakeVerdicts
	checks   ports.SCMHeadChecksReader
	request  AutoIntegrateRequest
}

func newIntegrateCase() *integrateCase {
	pr, scm := subPRFixture("main")
	return &integrateCase{
		pr: pr, scm: scm,
		project:  SubPRProject{ProjectID: "proj", DefaultBranch: "main", AutoIntegrate: true, HasRepo: true},
		verdicts: &fakeVerdicts{approved: true},
		request:  AutoIntegrateRequest{PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA},
	}
}

func (c *integrateCase) run() error {
	return guardedService(c.pr, c.scm, c.project, c.verdicts, c.checks).AutoIntegrate(context.Background(), c.request)
}

func TestAutoIntegrate_SquashMergesWhenEverythingHolds(t *testing.T) {
	c := newIntegrateCase()
	if err := c.run(); err != nil {
		t.Fatal(err)
	}
	if c.scm.mergeCalls != 1 || c.scm.request.Method != ports.SCMMergeSquash || c.scm.request.ExpectedHeadSHA != c.pr.HeadSHA {
		t.Fatalf("calls %d, request %+v", c.scm.mergeCalls, c.scm.request)
	}
}

// Each missing condition alone keeps the work out of the default branch.
func TestAutoIntegrate_NeverMergesWithAConditionMissing(t *testing.T) {
	thread := ports.SCMReviewThreadObservation{ID: "t1", Comments: []ports.SCMReviewCommentObservation{{}}}
	for name, tc := range map[string]struct {
		change func(*integrateCase)
		wait   bool
		reason string
	}{
		"setting off":           {change: func(c *integrateCase) { c.project.AutoIntegrate = false }, reason: "off for this project"},
		"not the default":       {change: func(c *integrateCase) { c.project.DefaultBranch = "trunk" }, reason: "default branch"},
		"no review":             {change: func(c *integrateCase) { c.verdicts.approved = false }, reason: "no review approved"},
		"review asks changes":   {change: func(c *integrateCase) { c.verdicts.approved, c.verdicts.blocked = false, true }, reason: "asks for changes"},
		"review running":        {change: func(c *integrateCase) { c.verdicts.running = true }, wait: true},
		"older head":            {change: func(c *integrateCase) { c.request.ExpectedHeadSHA = strings.Repeat("b", 40) }, wait: true},
		"head moved upstream":   {change: func(c *integrateCase) { c.scm.observation.PR.HeadSHA = strings.Repeat("b", 40) }, wait: true},
		"draft":                 {change: func(c *integrateCase) { c.pr.Draft = true }, wait: true},
		"CI pending":            {change: func(c *integrateCase) { c.scm.observation.CI.Summary = string(domain.CIPending) }, wait: true},
		"CI failing":            {change: func(c *integrateCase) { c.scm.observation.CI.Summary = string(domain.CIFailing) }, reason: "CI is not green"},
		"conflicts":             {change: func(c *integrateCase) { c.scm.observation.Mergeability.State = string(domain.MergeConflicting) }, reason: "conflicts"},
		"blocked":               {change: func(c *integrateCase) { c.scm.observation.Mergeability.State = string(domain.MergeBlocked) }, reason: "blocks the merge"},
		"another approval":      {change: func(c *integrateCase) { c.scm.review.Decision = string(domain.ReviewRequired) }, reason: "another approval"},
		"person asks changes":   {change: func(c *integrateCase) { c.scm.review.Decision = string(domain.ReviewChangesRequest) }, reason: "asks for changes"},
		"merge queue":           {change: func(c *integrateCase) { c.scm.observation.PR.MergeQueueRequired = true }, reason: "merge queue"},
		"unresolved comment":    {change: func(c *integrateCase) { c.scm.review.Threads = []ports.SCMReviewThreadObservation{thread} }, reason: "unresolved"},
		"repository says no":    {change: func(c *integrateCase) { c.scm.mergeErr = ports.ErrSCMNotMergeable }, reason: "refused the merge"},
		"partial review thread": {change: func(c *integrateCase) { c.scm.review.Partial = true }, reason: "review comment"},
		"no CI ran": {change: func(c *integrateCase) {
			c.scm.observation.CI = ports.SCMCIObservation{HeadSHA: c.pr.HeadSHA, Summary: string(domain.CIUnknown)}
			c.checks = settledNoChecks()
		}, reason: "no CI ran"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newIntegrateCase()
			tc.change(c)
			err := c.run()
			var refusal *IntegrationRefused
			switch {
			case tc.wait:
				if !errors.Is(err, ErrAutoIntegrateWait) {
					t.Fatalf("err = %v, want wait", err)
				}
			case !errors.As(err, &refusal) || !strings.Contains(refusal.Reason, tc.reason):
				t.Fatalf("err = %v, want refusal %q", err, tc.reason)
			}
			if name != "repository says no" && c.scm.mergeCalls != 0 {
				t.Fatalf("merge calls = %d", c.scm.mergeCalls)
			}
		})
	}
}

func TestAutoIntegrate_MinorFindingsAndTheirThreadsDoNotBlock(t *testing.T) {
	c := newIntegrateCase()
	c.verdicts.approved, c.verdicts.blocked = false, true
	c.scm.review.Threads = []ports.SCMReviewThreadObservation{{ID: "t1", Comments: []ports.SCMReviewCommentObservation{{ReviewID: "91"}}}}
	c.request.MinorFindingsOnly, c.request.OwnReviewIDs = true, []string{"91"}
	if err := c.run(); err != nil || c.scm.mergeCalls != 1 {
		t.Fatalf("err %v, calls %d", err, c.scm.mergeCalls)
	}
}

// A person answered Delegient's thread after the last poll: the same thread now
// holds feedback nobody has looked at.
func TestAutoIntegrateStopsAtAFreshReplyInItsOwnThread(t *testing.T) {
	c := newIntegrateCase()
	c.verdicts.approved, c.verdicts.blocked = false, true
	c.scm.review.Threads = []ports.SCMReviewThreadObservation{{ID: "t1", Comments: []ports.SCMReviewCommentObservation{{ReviewID: "91"}, {ReviewID: "92"}}}}
	c.request.MinorFindingsOnly, c.request.OwnReviewIDs = true, []string{"91"}
	var refusal *IntegrationRefused
	if err := c.run(); !errors.As(err, &refusal) || c.scm.mergeCalls != 0 {
		t.Fatalf("err %v, calls %d", err, c.scm.mergeCalls)
	}
}
