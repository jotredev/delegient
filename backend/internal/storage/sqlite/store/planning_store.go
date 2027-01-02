package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// Project planning: the idea registry. Writes that change what a person sees of
// an idea also move its updated_at, which is its last activity.

// CreatePlanningChat records the language a planning chat was started in.
func (s *Store) CreatePlanningChat(ctx context.Context, session domain.SessionID, project domain.ProjectID, locale string, now time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.InsertPlanningChat(ctx, gen.InsertPlanningChatParams{
		SessionID: string(session), ProjectID: string(project), Locale: locale, CreatedAt: now,
	})
}

// PlanningChatLocale is the chat's language, or "" when unknown.
func (s *Store) PlanningChatLocale(ctx context.Context, session domain.SessionID) (string, error) {
	locale, err := s.qr.GetPlanningChatLocale(ctx, string(session))
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return locale, err
}

// PlanningChatState reads what a chat remembers; an unknown chat has nothing.
func (s *Store) PlanningChatState(ctx context.Context, session domain.SessionID) (domain.PlanningChatState, error) {
	row, err := s.qr.GetPlanningChatState(ctx, string(session))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PlanningChatState{}, nil
	}
	return domain.PlanningChatState{NameFixed: row.NameFixed, ClosedImplemented: row.ClosedImplemented, QueueHeld: row.QueueHeld}, err
}

// SetPlanningChatNameFixed records that a chat's name no longer changes by
// itself.
func (s *Store) SetPlanningChatNameFixed(ctx context.Context, session domain.SessionID, project domain.ProjectID, now time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.SetPlanningChatNameFixed(ctx, gen.SetPlanningChatNameFixedParams{
		SessionID: string(session), ProjectID: string(project), CreatedAt: now,
	})
}

// SetPlanningChatClosedImplemented records whether a chat was closed because its
// plans are implemented.
func (s *Store) SetPlanningChatClosedImplemented(ctx context.Context, session domain.SessionID, project domain.ProjectID, closed bool, now time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.SetPlanningChatClosedImplemented(ctx, gen.SetPlanningChatClosedImplementedParams{
		SessionID: string(session), ProjectID: string(project), CreatedAt: now, ClosedImplemented: closed,
	})
}

// CreatePlanningIdea stores a new idea and its first version.
func (s *Store) CreatePlanningIdea(ctx context.Context, idea domain.PlanningIdea) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.inTx(ctx, "create planning idea", func(q *gen.Queries) error {
		if err := q.InsertPlanningIdea(ctx, gen.InsertPlanningIdeaParams{
			ID: idea.ID, ProjectID: string(idea.ProjectID), ChatSessionID: nullString(string(idea.ChatSessionID)),
			Title: idea.Title, Summary: idea.Summary, Body: idea.Body, Locale: idea.Locale,
			Version: int64(idea.Version), Author: string(idea.Author), Complete: idea.Complete,
			CreatedAt: idea.CreatedAt, UpdatedAt: idea.UpdatedAt,
		}); err != nil {
			return err
		}
		return q.InsertPlanningIdeaVersion(ctx, gen.InsertPlanningIdeaVersionParams{
			IdeaID: idea.ID, Version: int64(idea.Version), Title: idea.Title, Summary: idea.Summary,
			Body: idea.Body, Author: string(idea.Author), CreatedAt: idea.UpdatedAt,
		})
	})
}

// GetPlanningIdea reads one idea.
func (s *Store) GetPlanningIdea(ctx context.Context, id string) (domain.PlanningIdea, error) {
	row, err := s.qr.GetPlanningIdea(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PlanningIdea{}, domain.ErrPlanningIdeaNotFound
	}
	if err != nil {
		return domain.PlanningIdea{}, fmt.Errorf("get planning idea %s: %w", id, err)
	}
	return planningIdeaFromRow(row), nil
}

// ListPlanningIdeas lists a project's ideas in the person's priority order.
func (s *Store) ListPlanningIdeas(ctx context.Context, project domain.ProjectID) ([]domain.PlanningIdea, error) {
	rows, err := s.qr.ListPlanningIdeas(ctx, string(project))
	if err != nil {
		return nil, fmt.Errorf("list planning ideas of %s: %w", project, err)
	}
	out := make([]domain.PlanningIdea, 0, len(rows))
	for _, row := range rows {
		out = append(out, planningIdeaFromRow(row))
	}
	return out, nil
}

// SavePlanningIdea writes a new version over the one the writer read. When the
// idea moved on it changes nothing and returns ErrPlanningIdeaConflict.
func (s *Store) SavePlanningIdea(ctx context.Context, next domain.PlanningIdea, readVersion int) (domain.PlanningIdea, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	var saved domain.PlanningIdea
	err := s.inTx(ctx, "save planning idea", func(q *gen.Queries) error {
		n, err := q.UpdatePlanningIdeaDocument(ctx, gen.UpdatePlanningIdeaDocumentParams{
			ID: next.ID, Version: int64(readVersion), Title: next.Title, Summary: next.Summary, Body: next.Body,
			Author: string(next.Author), Complete: next.Complete, UpdatedAt: next.UpdatedAt,
		})
		if err != nil {
			return err
		}
		row, err := q.GetPlanningIdea(ctx, next.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrPlanningIdeaNotFound
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrPlanningIdeaConflict
		}
		saved = planningIdeaFromRow(row)
		return q.InsertPlanningIdeaVersion(ctx, gen.InsertPlanningIdeaVersionParams{
			IdeaID: row.ID, Version: row.Version, Title: row.Title, Summary: row.Summary,
			Body: row.Body, Author: row.Author, CreatedAt: row.UpdatedAt,
		})
	})
	return saved, err
}

// MovePlanningIdea puts an idea right before, or right after, another idea of
// its project. The others keep their order among themselves. The positions in
// use are handed out again, so only the ideas between the two places change.
func (s *Store) MovePlanningIdea(ctx context.Context, project domain.ProjectID, id, anchorID string, after bool) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.inTx(ctx, "move planning idea", func(q *gen.Queries) error {
		rows, err := q.ListPlanningIdeaPositions(ctx, string(project))
		if err != nil {
			return err
		}
		order := make([]string, 0, len(rows))
		current := make(map[string]int64, len(rows))
		for _, row := range rows {
			current[row.ID] = row.Position
			if row.ID != id {
				order = append(order, row.ID)
			}
		}
		to := slices.Index(order, anchorID)
		if _, ok := current[id]; !ok || to < 0 {
			return domain.ErrPlanningIdeaNotFound
		}
		if after {
			to++
		}
		order = slices.Insert(order, to, id)
		for i, moved := range order {
			if position := rows[i].Position; current[moved] != position {
				if err := q.SetPlanningIdeaPosition(ctx, gen.SetPlanningIdeaPositionParams{ID: moved, Position: position}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// ListPlanningIdeaVersions lists an idea's versions, newest first.
func (s *Store) ListPlanningIdeaVersions(ctx context.Context, id string) ([]domain.PlanningIdeaVersion, error) {
	rows, err := s.qr.ListPlanningIdeaVersions(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list versions of idea %s: %w", id, err)
	}
	out := make([]domain.PlanningIdeaVersion, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.PlanningIdeaVersion{
			Version: int(r.Version), Title: r.Title, Summary: r.Summary, Body: r.Body,
			Author: domain.PlanningAuthor(r.Author), CreatedAt: r.CreatedAt,
		})
	}
	return out, nil
}

// SetPlanningIdeaDone marks an idea done by the person, or clears the mark.
func (s *Store) SetPlanningIdeaDone(ctx context.Context, id string, doneAt *time.Time, now time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.qw.SetPlanningIdeaDone(ctx, gen.SetPlanningIdeaDoneParams{ID: id, DoneAt: planningNullTime(doneAt), UpdatedAt: now})
	return planningIdeaWritten(n, err)
}

// SetPlanningIdeaIssue ties an idea to its tracker issue and settles any
// pending creation request.
func (s *Store) SetPlanningIdeaIssue(ctx context.Context, id string, issue domain.PlanningIssue, now time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.qw.SetPlanningIdeaIssue(ctx, gen.SetPlanningIdeaIssueParams{
		ID: id, IssueProvider: issue.Provider, IssueRepo: issue.Repo, IssueNumber: int64(issue.Number),
		IssueURL: issue.URL, IssueClosedAt: planningNullTime(issue.ClosedAt), UpdatedAt: now,
	})
	return planningIdeaWritten(n, err)
}

// SetPlanningIdeaIssueClosed records that the idea's issue was seen closed as
// completed (nil when it was reopened). It is not activity on the idea.
func (s *Store) SetPlanningIdeaIssueClosed(ctx context.Context, id string, closedAt *time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.qw.SetPlanningIdeaIssueClosed(ctx, gen.SetPlanningIdeaIssueClosedParams{ID: id, IssueClosedAt: planningNullTime(closedAt)})
	return planningIdeaWritten(n, err)
}

// ClaimPlanningIdeaIssueRequest marks that an issue is being created for the
// idea. False means it already has one, or an earlier request is unconfirmed.
func (s *Store) ClaimPlanningIdeaIssueRequest(ctx context.Context, id string, now time.Time) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.qw.ClaimPlanningIdeaIssueRequest(ctx, gen.ClaimPlanningIdeaIssueRequestParams{
		ID: id, IssueRequestedAt: sql.NullTime{Time: now, Valid: true},
	})
	return n > 0, err
}

// ReleasePlanningIdeaIssueRequest clears a request known to have created nothing.
func (s *Store) ReleasePlanningIdeaIssueRequest(ctx context.Context, id string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.ReleasePlanningIdeaIssueRequest(ctx, id)
}

// DeletePlanningIdea removes an idea with its versions, questions and launch history.
func (s *Store) DeletePlanningIdea(ctx context.Context, id string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.qw.DeletePlanningIdea(ctx, id)
	return planningIdeaWritten(n, err)
}

// DeletePlanningProjectIdeas removes every idea of a removed project.
func (s *Store) DeletePlanningProjectIdeas(ctx context.Context, project domain.ProjectID) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.DeletePlanningProjectIdeas(ctx, string(project))
}

// AddPlanningQuestion stores a question and counts as activity on its idea.
func (s *Store) AddPlanningQuestion(ctx context.Context, question domain.PlanningQuestion) error {
	options, err := json.Marshal(append([]string{}, question.Options...))
	if err != nil {
		return fmt.Errorf("encode question options: %w", err)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.inTx(ctx, "add planning question", func(q *gen.Queries) error {
		if err := q.InsertPlanningQuestion(ctx, gen.InsertPlanningQuestionParams{
			ID: question.ID, IdeaID: question.IdeaID, Text: question.Text,
			Options: string(options), AskedAt: question.AskedAt,
		}); err != nil {
			return err
		}
		return q.TouchPlanningIdea(ctx, gen.TouchPlanningIdeaParams{ID: question.IdeaID, UpdatedAt: question.AskedAt})
	})
}

// GetPlanningQuestion reads one question of an idea.
func (s *Store) GetPlanningQuestion(ctx context.Context, ideaID, id string) (domain.PlanningQuestion, error) {
	row, err := s.qr.GetPlanningQuestion(ctx, gen.GetPlanningQuestionParams{ID: id, IdeaID: ideaID})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PlanningQuestion{}, domain.ErrPlanningQuestionNotFound
	}
	if err != nil {
		return domain.PlanningQuestion{}, fmt.Errorf("get planning question %s: %w", id, err)
	}
	return planningQuestionFromRow(row)
}

// ListPlanningQuestions lists an idea's questions, oldest first.
func (s *Store) ListPlanningQuestions(ctx context.Context, ideaID string) ([]domain.PlanningQuestion, error) {
	rows, err := s.qr.ListPlanningQuestions(ctx, ideaID)
	if err != nil {
		return nil, fmt.Errorf("list questions of idea %s: %w", ideaID, err)
	}
	return planningQuestionsFromRows(rows)
}

// ListPlanningProjectQuestions lists the questions of every idea in a project.
func (s *Store) ListPlanningProjectQuestions(ctx context.Context, project domain.ProjectID) ([]domain.PlanningQuestion, error) {
	rows, err := s.qr.ListPlanningProjectQuestions(ctx, string(project))
	if err != nil {
		return nil, fmt.Errorf("list planning questions of %s: %w", project, err)
	}
	return planningQuestionsFromRows(rows)
}

// AnswerPlanningQuestion records the first answer to a question. False means it
// was already answered and nothing changed.
func (s *Store) AnswerPlanningQuestion(ctx context.Context, ideaID, id, answer string, needsDelivery bool, now time.Time) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	first := false
	err := s.inTx(ctx, "answer planning question", func(q *gen.Queries) error {
		n, err := q.AnswerPlanningQuestion(ctx, gen.AnswerPlanningQuestionParams{
			ID: id, Answer: answer, AnsweredAt: sql.NullTime{Time: now, Valid: true}, NeedsDelivery: needsDelivery,
		})
		if err != nil || n == 0 {
			return err
		}
		first = true
		return q.TouchPlanningIdea(ctx, gen.TouchPlanningIdeaParams{ID: ideaID, UpdatedAt: now})
	})
	return first, err
}

// MarkPlanningAnswerDelivered records that an answer reached its chat.
func (s *Store) MarkPlanningAnswerDelivered(ctx context.Context, id string, now time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.MarkPlanningAnswerDelivered(ctx, gen.MarkPlanningAnswerDeliveredParams{ID: id, DeliveredAt: sql.NullTime{Time: now, Valid: true}})
}

// ListUndeliveredPlanningAnswers lists answers still owed to their chats.
func (s *Store) ListUndeliveredPlanningAnswers(ctx context.Context) ([]domain.PlanningQuestion, error) {
	rows, err := s.qr.ListUndeliveredPlanningAnswers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list undelivered planning answers: %w", err)
	}
	return planningQuestionsFromRows(rows)
}

// DeletePlanningQuestion removes a question.
func (s *Store) DeletePlanningQuestion(ctx context.Context, ideaID, id string, now time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.inTx(ctx, "delete planning question", func(q *gen.Queries) error {
		n, err := q.DeletePlanningQuestion(ctx, gen.DeletePlanningQuestionParams{ID: id, IdeaID: ideaID})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrPlanningQuestionNotFound
		}
		return q.TouchPlanningIdea(ctx, gen.TouchPlanningIdeaParams{ID: ideaID, UpdatedAt: now})
	})
}

// AddPlanningLaunch records that an idea was launched. A request ID already
// recorded for the idea adds nothing.
func (s *Store) AddPlanningLaunch(ctx context.Context, launch domain.PlanningLaunch) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.inTx(ctx, "add planning launch", func(q *gen.Queries) error {
		err := q.InsertPlanningLaunch(ctx, gen.InsertPlanningLaunchParams{
			ID: launch.ID, IdeaID: launch.IdeaID, Target: string(launch.Target), OrchestratorSessionID: string(launch.SessionID),
			RequestID: launch.RequestID, CreatedAt: launch.CreatedAt,
		})
		if launch.RequestID != "" && isSQLiteUnique(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return q.TouchPlanningIdea(ctx, gen.TouchPlanningIdeaParams{ID: launch.IdeaID, UpdatedAt: launch.CreatedAt})
	})
}

// ListPlanningProjectLaunches lists the launches of a project's ideas, oldest first.
func (s *Store) ListPlanningProjectLaunches(ctx context.Context, project domain.ProjectID) ([]domain.PlanningLaunch, error) {
	rows, err := s.qr.ListPlanningProjectLaunches(ctx, string(project))
	if err != nil {
		return nil, fmt.Errorf("list planning launches of %s: %w", project, err)
	}
	return planningLaunchesFromRows(rows), nil
}

// ListPlanningIdeaLaunches lists one idea's launches, oldest first.
func (s *Store) ListPlanningIdeaLaunches(ctx context.Context, ideaID string) ([]domain.PlanningLaunch, error) {
	rows, err := s.qr.ListPlanningIdeaLaunches(ctx, ideaID)
	if err != nil {
		return nil, fmt.Errorf("list launches of idea %s: %w", ideaID, err)
	}
	return planningLaunchesFromRows(rows), nil
}

// BindPlanningLaunch records the session a launch started.
func (s *Store) BindPlanningLaunch(ctx context.Context, id string, session domain.SessionID) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.BindPlanningLaunch(ctx, gen.BindPlanningLaunchParams{ID: id, SessionID: string(session)})
}

// MarkPlanningLaunchIntegrated records that a launch's work was integrated.
func (s *Store) MarkPlanningLaunchIntegrated(ctx context.Context, id string, at time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.MarkPlanningLaunchIntegrated(ctx, gen.MarkPlanningLaunchIntegratedParams{ID: id, IntegratedAt: sql.NullTime{Time: at, Valid: true}})
}

// GetPlanningLaunchWork reads what was last seen of a launch's work; a launch
// never looked at has none.
func (s *Store) GetPlanningLaunchWork(ctx context.Context, launchID string) (domain.PlanningLaunchWork, error) {
	var work domain.PlanningLaunchWork
	state, err := s.qr.GetPlanningLaunchState(ctx, launchID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return work, fmt.Errorf("read work of launch %s: %w", launchID, err)
	default:
		work.PlanID = state.PlanID
		if err := json.Unmarshal([]byte(state.PendingWorkers), &work.PendingWorkers); err != nil {
			return work, fmt.Errorf("read pending workers of launch %s: %w", launchID, err)
		}
	}
	rows, err := s.qr.ListPlanningLaunchPRs(ctx, launchID)
	if err != nil {
		return work, fmt.Errorf("list pull requests of launch %s: %w", launchID, err)
	}
	for _, r := range rows {
		work.PRs = append(work.PRs, domain.PlanningLaunchPR{
			URL: r.URL, Number: int(r.Number), Merged: r.Merged, Closed: r.Closed, Final: r.IsFinal,
		})
	}
	return work, nil
}

// SavePlanningLaunchWork records what was seen of a launch's work.
func (s *Store) SavePlanningLaunchWork(ctx context.Context, launchID string, work domain.PlanningLaunchWork) error {
	pending, err := json.Marshal(append([]domain.SessionID{}, work.PendingWorkers...))
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.inTx(ctx, "save planning launch work", func(q *gen.Queries) error {
		if err := q.UpsertPlanningLaunchState(ctx, gen.UpsertPlanningLaunchStateParams{
			LaunchID: launchID, PlanID: work.PlanID, PendingWorkers: string(pending),
		}); err != nil {
			return err
		}
		for _, pr := range work.PRs {
			if err := q.UpsertPlanningLaunchPR(ctx, gen.UpsertPlanningLaunchPRParams{
				LaunchID: launchID, URL: pr.URL, Number: int64(pr.Number), Merged: pr.Merged, Closed: pr.Closed, IsFinal: pr.Final,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func planningIdeaWritten(rows int64, err error) error {
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrPlanningIdeaNotFound
	}
	return nil
}

func planningNullTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}

func planningIdeaFromRow(r gen.PlanningIdea) domain.PlanningIdea {
	idea := domain.PlanningIdea{
		ID: r.ID, ProjectID: domain.ProjectID(r.ProjectID), ChatSessionID: domain.SessionID(r.ChatSessionID.String),
		Title: r.Title, Summary: r.Summary, Body: r.Body, Locale: r.Locale, Version: int(r.Version),
		Author: domain.PlanningAuthor(r.Author), Complete: r.Complete, DoneAt: nullTimeToTimePtr(r.DoneAt),
		IssueRequestedAt: nullTimeToTimePtr(r.IssueRequestedAt), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.IssueNumber > 0 || r.IssueURL != "" {
		idea.Issue = &domain.PlanningIssue{
			Provider: r.IssueProvider, Repo: r.IssueRepo, Number: int(r.IssueNumber), URL: r.IssueURL,
			ClosedAt: nullTimeToTimePtr(r.IssueClosedAt),
		}
	}
	return idea
}

func planningQuestionFromRow(r gen.PlanningQuestion) (domain.PlanningQuestion, error) {
	options := []string{}
	if err := json.Unmarshal([]byte(r.Options), &options); err != nil {
		return domain.PlanningQuestion{}, fmt.Errorf("decode options of question %s: %w", r.ID, err)
	}
	return domain.PlanningQuestion{
		ID: r.ID, IdeaID: r.IdeaID, Text: r.Text, Options: options, Answer: r.Answer, AskedAt: r.AskedAt,
		AnsweredAt: nullTimeToTimePtr(r.AnsweredAt), NeedsDelivery: r.NeedsDelivery,
		DeliveredAt: nullTimeToTimePtr(r.DeliveredAt),
	}, nil
}

func planningQuestionsFromRows(rows []gen.PlanningQuestion) ([]domain.PlanningQuestion, error) {
	out := make([]domain.PlanningQuestion, 0, len(rows))
	for _, row := range rows {
		q, err := planningQuestionFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, nil
}

func planningLaunchesFromRows(rows []gen.PlanningIdeaLaunch) []domain.PlanningLaunch {
	out := make([]domain.PlanningLaunch, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.PlanningLaunch{
			ID: r.ID, IdeaID: r.IdeaID, Target: domain.PlanningLaunchTarget(r.Target), SessionID: domain.SessionID(r.OrchestratorSessionID),
			RequestID: r.RequestID, IntegratedAt: nullTimeToTimePtr(r.IntegratedAt), CreatedAt: r.CreatedAt,
		})
	}
	return out
}

// SetPlanningChatQueueHeld records whether Planning is holding a chat's queue.
func (s *Store) SetPlanningChatQueueHeld(ctx context.Context, session domain.SessionID, project domain.ProjectID, held bool, now time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.SetPlanningChatQueueHeld(ctx, gen.SetPlanningChatQueueHeldParams{
		SessionID: string(session), ProjectID: string(project), CreatedAt: now, QueueHeld: held,
	})
}
