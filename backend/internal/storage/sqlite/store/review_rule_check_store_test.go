package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

func ruleFixture(t *testing.T) (*sqlite.Store, domain.SessionRecord, time.Time) {
	t.Helper()
	s := newTestStore(t)
	ctx := context.Background()
	seedProject(t, s, "mer")
	rec, err := s.CreateSession(ctx, sampleRecord("mer"))
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := s.UpsertReview(ctx, domain.Review{ID: "rev-1", SessionID: rec.ID, ProjectID: rec.ProjectID, Harness: domain.ReviewerCodex, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("upsert review: %v", err)
	}
	return s, rec, now
}

func testRules(prefix string) []domain.ReviewRuleCheck {
	return []domain.ReviewRuleCheck{
		{ID: prefix + "AGENTS.md:3", Kind: domain.ReviewRuleKindProject, Source: "AGENTS.md", SourceLine: 3, Text: "Rule one", Status: domain.ReviewRuleStatusPassed},
		{ID: domain.BuiltinTestsRuleID, Kind: domain.ReviewRuleKindBuiltin, Source: "delegient", Text: "Tests", Status: domain.ReviewRuleStatusFailed},
	}
}

func TestInsertReviewRunPersistsRuleChecksAsPending(t *testing.T) {
	s, rec, now := ruleFixture(t)
	ctx := context.Background()
	run := domain.ReviewRun{ID: "run-1", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, PRURL: "https://example/pr/1", TargetSHA: "sha1", Status: domain.ReviewRunRunning, CreatedAt: now, RuleChecks: testRules("")}
	if err := s.InsertReviewRun(ctx, run); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, ok, err := s.GetReviewRun(ctx, "run-1")
	if err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}
	if len(got.RuleChecks) != 2 {
		t.Fatalf("rule checks = %+v", got.RuleChecks)
	}
	for i, c := range got.RuleChecks {
		if c.Status != domain.ReviewRuleStatusPending {
			t.Errorf("rule %d status = %q, want pending", i, c.Status)
		}
	}
	if got.RuleChecks[0].ID != "AGENTS.md:3" || got.RuleChecks[0].SourceLine != 3 || got.RuleChecks[1].ID != domain.BuiltinTestsRuleID {
		t.Errorf("order or fields wrong: %+v", got.RuleChecks)
	}
}

func TestGetReviewRunReturnsEmptyRuleChecksForLegacyRun(t *testing.T) {
	s, rec, now := ruleFixture(t)
	ctx := context.Background()
	if err := s.InsertReviewRun(ctx, domain.ReviewRun{ID: "run-1", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, PRURL: "https://example/pr/1", TargetSHA: "sha1", Status: domain.ReviewRunRunning, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.GetReviewRun(ctx, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.RuleChecks == nil || len(got.RuleChecks) != 0 {
		t.Fatalf("RuleChecks = %#v, want empty non-nil", got.RuleChecks)
	}
	list, err := s.ListReviewRunsBySession(ctx, rec.ID)
	if err != nil || len(list) != 1 || list[0].RuleChecks == nil {
		t.Fatalf("list RuleChecks nil: %v %+v", err, list)
	}
}

func TestRecordReviewRuleResultsUpdatesOnlyWhileActive(t *testing.T) {
	s, rec, now := ruleFixture(t)
	ctx := context.Background()
	run := domain.ReviewRun{ID: "run-1", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, PRURL: "https://example/pr/1", TargetSHA: "sha1", Status: domain.ReviewRunRunning, CreatedAt: now, RuleChecks: testRules("")}
	if err := s.InsertReviewRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	applied, err := s.RecordReviewRuleResults(ctx, "run-1", []domain.ReviewRuleResult{
		{RuleID: "AGENTS.md:3", Status: domain.ReviewRuleStatusPassed},
		{RuleID: domain.BuiltinTestsRuleID, Status: domain.ReviewRuleStatusFailed},
	})
	if err != nil || !applied {
		t.Fatalf("record: applied=%v err=%v", applied, err)
	}
	got, _, _ := s.GetReviewRun(ctx, "run-1")
	if got.RuleChecks[0].Status != domain.ReviewRuleStatusPassed || got.RuleChecks[1].Status != domain.ReviewRuleStatusFailed {
		t.Fatalf("statuses = %+v", got.RuleChecks)
	}

	if ok, err := finishReviewRun(ctx, s, "run-1", domain.ReviewRunCompleted, domain.VerdictChangesRequested, "b", "", false); err != nil || !ok {
		t.Fatalf("finish: ok=%v err=%v", ok, err)
	}
	applied, err = s.RecordReviewRuleResults(ctx, "run-1", []domain.ReviewRuleResult{{RuleID: domain.BuiltinTestsRuleID, Status: domain.ReviewRuleStatusPassed}})
	if err != nil || applied {
		t.Fatalf("record after completion: applied=%v err=%v", applied, err)
	}
	got, _, _ = s.GetReviewRun(ctx, "run-1")
	if got.RuleChecks[1].Status != domain.ReviewRuleStatusFailed {
		t.Fatalf("status changed after completion: %+v", got.RuleChecks)
	}
}

func TestRecordReviewRuleResultsRejectsUnknownRuleID(t *testing.T) {
	s, rec, now := ruleFixture(t)
	ctx := context.Background()
	run := domain.ReviewRun{ID: "run-1", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, PRURL: "https://example/pr/1", TargetSHA: "sha1", Status: domain.ReviewRunRunning, CreatedAt: now, RuleChecks: testRules("")}
	if err := s.InsertReviewRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	applied, err := s.RecordReviewRuleResults(ctx, "run-1", []domain.ReviewRuleResult{
		{RuleID: "AGENTS.md:3", Status: domain.ReviewRuleStatusPassed},
		{RuleID: "nope", Status: domain.ReviewRuleStatusPassed},
	})
	if !errors.Is(err, domain.ErrInvalidReviewRule) || applied {
		t.Fatalf("applied=%v err=%v, want ErrInvalidReviewRule", applied, err)
	}
	got, _, _ := s.GetReviewRun(ctx, "run-1")
	if got.RuleChecks[0].Status != domain.ReviewRuleStatusPending {
		t.Fatalf("partial write leaked: %+v", got.RuleChecks)
	}
}

func TestListReviewRunsBySessionAttachesRulesPerRun(t *testing.T) {
	s, rec, now := ruleFixture(t)
	ctx := context.Background()
	for i, id := range []string{"run-1", "run-2"} {
		run := domain.ReviewRun{ID: id, ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, PRURL: "https://example/pr/1", TargetSHA: "sha" + id, Status: domain.ReviewRunRunning, CreatedAt: now.Add(time.Duration(i) * time.Second), RuleChecks: testRules(id + "/")}
		if err := s.InsertReviewRun(ctx, run); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.ListReviewRunsBySession(ctx, rec.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %v %d", err, len(list))
	}
	for _, r := range list {
		if len(r.RuleChecks) != 2 || r.RuleChecks[0].ID != r.ID+"/AGENTS.md:3" {
			t.Errorf("run %s rules = %+v", r.ID, r.RuleChecks)
		}
	}
	active, err := s.ListActiveReviewRuns(ctx)
	if err != nil || len(active) != 2 || len(active[0].RuleChecks) != 2 {
		t.Fatalf("active: %v %+v", err, active)
	}
}

func TestRuleChecksDeletedWithRun(t *testing.T) {
	dir := t.TempDir()
	s := sqlitetest.MustOpenAt(t, dir)
	ctx := context.Background()
	seedProject(t, s, "mer")
	rec, err := s.CreateSession(ctx, sampleRecord("mer"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := s.UpsertReview(ctx, domain.Review{ID: "rev-1", SessionID: rec.ID, ProjectID: rec.ProjectID, Harness: domain.ReviewerCodex, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	run := domain.ReviewRun{ID: "run-1", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, PRURL: "https://example/pr/1", TargetSHA: "sha1", Status: domain.ReviewRunRunning, CreatedAt: now, RuleChecks: testRules("")}
	if err := s.InsertReviewRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "delegient.db"))+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(ctx, "DELETE FROM review_run WHERE id = 'run-1'"); err != nil {
		t.Fatalf("delete run: %v", err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM review_rule_check").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rule rows after delete = %d err=%v", n, err)
	}
}
