// Package planning holds a project's planning record: planning chats, the ideas
// talked through in them, their documents and the questions still to decide.
package planning

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	workflowsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
)

// Store is the durable planning record and the facts its read models need.
type Store interface {
	GetProject(ctx context.Context, id string) (domain.ProjectRecord, bool, error)
	GetSession(ctx context.Context, id domain.SessionID) (domain.SessionRecord, bool, error)
	ListSessions(ctx context.Context, project domain.ProjectID) ([]domain.SessionRecord, error)

	CreatePlanningChat(ctx context.Context, session domain.SessionID, project domain.ProjectID, locale string, now time.Time) error
	PlanningChatLocale(ctx context.Context, session domain.SessionID) (string, error)
	PlanningChatState(ctx context.Context, session domain.SessionID) (domain.PlanningChatState, error)
	SetPlanningChatNameFixed(ctx context.Context, session domain.SessionID, project domain.ProjectID, now time.Time) error
	SetPlanningChatClosedImplemented(ctx context.Context, session domain.SessionID, project domain.ProjectID, closed bool, now time.Time) error
	SetPlanningChatQueueHeld(ctx context.Context, session domain.SessionID, project domain.ProjectID, held bool, now time.Time) error
	RenameSessionIfDisplayName(ctx context.Context, id domain.SessionID, currentDisplayName, displayName string, updatedAt time.Time) (bool, error)

	CreatePlanningIdea(ctx context.Context, idea domain.PlanningIdea) error
	GetPlanningIdea(ctx context.Context, id string) (domain.PlanningIdea, error)
	ListPlanningIdeas(ctx context.Context, project domain.ProjectID) ([]domain.PlanningIdea, error)
	SavePlanningIdea(ctx context.Context, next domain.PlanningIdea, readVersion int) (domain.PlanningIdea, error)
	MovePlanningIdea(ctx context.Context, project domain.ProjectID, id, anchorID string, after bool) error
	ListPlanningIdeaVersions(ctx context.Context, id string) ([]domain.PlanningIdeaVersion, error)
	SetPlanningIdeaDone(ctx context.Context, id string, doneAt *time.Time, now time.Time) error
	DeletePlanningIdea(ctx context.Context, id string) error
	DeletePlanningProjectIdeas(ctx context.Context, project domain.ProjectID) error

	AddPlanningQuestion(ctx context.Context, question domain.PlanningQuestion) error
	GetPlanningQuestion(ctx context.Context, ideaID, id string) (domain.PlanningQuestion, error)
	ListPlanningQuestions(ctx context.Context, ideaID string) ([]domain.PlanningQuestion, error)
	ListPlanningProjectQuestions(ctx context.Context, project domain.ProjectID) ([]domain.PlanningQuestion, error)
	AnswerPlanningQuestion(ctx context.Context, ideaID, id, answer string, needsDelivery bool, now time.Time) (bool, error)
	MarkPlanningAnswerDelivered(ctx context.Context, id string, now time.Time) error
	ListUndeliveredPlanningAnswers(ctx context.Context) ([]domain.PlanningQuestion, error)
	DeletePlanningQuestion(ctx context.Context, ideaID, id string, now time.Time) error

	ListPlanningProjectLaunches(ctx context.Context, project domain.ProjectID) ([]domain.PlanningLaunch, error)
	ListPlanningIdeaLaunches(ctx context.Context, ideaID string) ([]domain.PlanningLaunch, error)
	BindPlanningLaunch(ctx context.Context, id string, session domain.SessionID) error
	GetSessionByClientRequestID(ctx context.Context, id string) (domain.SessionRecord, bool, error)
	ListQueuedSpawns(ctx context.Context, project domain.ProjectID) ([]domain.QueuedSpawn, error)
}

// Sessions starts, reopens and closes planning chats.
type Sessions interface {
	Spawn(ctx context.Context, cfg ports.SpawnConfig) (domain.Session, int, int, error)
	Restore(ctx context.Context, id domain.SessionID) (sessionsvc.RestoreOutcome, error)
	Kill(ctx context.Context, id domain.SessionID) (bool, error)
	ResumeAgent(ctx context.Context, id domain.SessionID) (sessionsvc.ResumeAgentOutcome, error)
	ProjectIssue(ctx context.Context, project domain.ProjectID, number int) (domain.Issue, error)
	AgentRunning(ctx context.Context, id domain.SessionID) (bool, error)
}

// Messenger writes a person's answer into a chat, once per message ID.
type Messenger interface {
	SendAsPerson(ctx context.Context, id domain.SessionID, message, clientMessageID string) error
}

// Plans reads an orchestrator's workflow plan.
type Plans interface {
	PlanForSession(ctx context.Context, sessionID domain.SessionID) (workflowsvc.PlanView, error)
}

// Deps are the service's collaborators. Plans may be nil.
type Deps struct {
	Store     Store
	Sessions  Sessions
	Messenger Messenger
	Plans     Plans
	// DataDir holds each idea's Markdown file.
	DataDir string
	Now     func() time.Time
	Logger  *slog.Logger
}

// Service is the planning application service.
type Service struct {
	store     Store
	sessions  Sessions
	messenger Messenger
	plans     Plans
	dataDir   string
	now       func() time.Time
	log       *slog.Logger
	// startedAt is when this run of the daemon began. An unconfirmed session
	// older than that has nobody left to finish starting it.
	startedAt time.Time

	// launchMu makes a repeated launch wait for the first one and see what it
	// did. Reopening a launched session takes it too, so that a plan never gets
	// two agents.
	launchMu sync.Mutex
	// deliverMu keeps one answer from being delivered twice at once.
	deliverMu sync.Mutex
	// fileMu keeps an older document from replacing a newer file.
	fileMu sync.Mutex
	// settleMu keeps one chat from being closed and reopened at once.
	settleMu sync.Mutex
	chats    Chats

	cards Cards
	// waiting holds, by question ID, the questions an agent is waiting on.
	waitMu  sync.Mutex
	waiting map[string]chan struct{}
}

// New builds the service.
func New(deps Deps) *Service {
	s := &Service{
		store: deps.Store, sessions: deps.Sessions, messenger: deps.Messenger, plans: deps.Plans,
		dataDir: deps.DataDir, now: deps.Now, log: deps.Logger,
	}
	if s.now == nil {
		s.now = func() time.Time { return time.Now().UTC() }
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	s.startedAt = s.now()
	return s
}

// SetPlans supplies workflow plans, which the daemon builds after this service.
// Call it before serving.
func (s *Service) SetPlans(plans Plans) { s.plans = plans }

// Input limits.
const (
	maxTitleRunes   = 200
	maxSummaryRunes = 1000
	maxBodyBytes    = 1 << 20
)

// QuestionView is one question of an idea.
type QuestionView struct {
	ID         string     `json:"id"`
	Text       string     `json:"text"`
	Options    []string   `json:"options" nullable:"false"`
	Answer     string     `json:"answer"`
	AskedAt    time.Time  `json:"askedAt"`
	AnsweredAt *time.Time `json:"answeredAt"`
}

// IssueRefView is the tracker issue an idea is tied to.
type IssueRefView struct {
	Provider string     `json:"provider"`
	Repo     string     `json:"repo"`
	Number   int        `json:"number"`
	URL      string     `json:"url"`
	ClosedAt *time.Time `json:"closedAt"`
}

// LaunchView is one launch of an idea.
type LaunchView struct {
	ID     string `json:"id"`
	Target string `json:"target" enum:"orchestrator,worker"`
	// SessionID is empty while the worker waits in the queue.
	SessionID    string     `json:"sessionId,omitempty"`
	Queued       bool       `json:"queued,omitempty"`
	IntegratedAt *time.Time `json:"integratedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// ProgressView counts the parts of the latest launch's plan.
type ProgressView struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// IdeaView is one idea as a card shows it.
type IdeaView struct {
	ID               string         `json:"id"`
	ProjectID        string         `json:"projectId"`
	ChatSessionID    *string        `json:"chatSessionId"`
	ChatTitle        string         `json:"chatTitle"`
	Title            string         `json:"title"`
	Summary          string         `json:"summary"`
	Status           string         `json:"status" enum:"done,queued,running,needs_you,ready,paused,idea"`
	Complete         bool           `json:"complete"`
	Author           string         `json:"author" enum:"agent,user"`
	Version          int            `json:"version"`
	Questions        []QuestionView `json:"questions" nullable:"false"`
	PendingQuestions int            `json:"pendingQuestions"`
	DoneAt           *time.Time     `json:"doneAt"`
	Issue            *IssueRefView  `json:"issue"`
	Launches         []LaunchView   `json:"launches" nullable:"false"`
	Progress         *ProgressView  `json:"progress"`
	CreatedAt        time.Time      `json:"createdAt"`
	UpdatedAt        time.Time      `json:"updatedAt"`
}

// IdeaDetailView adds the document.
type IdeaDetailView struct {
	IdeaView
	// Body is the editable Markdown.
	Body string `json:"body"`
	// Document is what a person reads and downloads: the body plus what is
	// still to decide.
	Document string `json:"document"`
}

// VersionView is one saved version of a document.
type VersionView struct {
	Version   int       `json:"version"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	Body      string    `json:"body"`
	Author    string    `json:"author" enum:"agent,user"`
	CreatedAt time.Time `json:"createdAt"`
}

// IdeaInput is a new idea.
type IdeaInput struct {
	Title         string
	Summary       string
	Body          string
	Complete      bool
	ChatSessionID domain.SessionID
	Locale        string
	// ChatName is the short name the agent gives its chat with its first plan.
	ChatName string
}

// IdeaPatch changes an idea's document. Nil fields keep their value.
type IdeaPatch struct {
	// Version is the version the writer read.
	Version  int
	Title    *string
	Summary  *string
	Body     *string
	Complete *bool
}

// Actor is who is writing: a planning chat's agent, or the person.
type Actor struct {
	Session domain.SessionID
}

// author resolves who an actor writes as, and the chat it writes from.
func (s *Service) author(ctx context.Context, actor Actor) (domain.PlanningAuthor, domain.SessionRecord, error) {
	if actor.Session == "" {
		return domain.PlanningAuthorUser, domain.SessionRecord{}, nil
	}
	rec, ok, err := s.store.GetSession(ctx, actor.Session)
	if err != nil {
		return "", domain.SessionRecord{}, err
	}
	if !ok {
		return domain.PlanningAuthorUser, domain.SessionRecord{}, nil
	}
	return domain.PlanningAuthorAgent, rec, nil
}

// checkScope keeps a planning chat's agent inside its own project.
func checkScope(chat domain.SessionRecord, project domain.ProjectID) error {
	if chat.Kind == domain.KindPlanner && chat.ProjectID != project {
		return apierr.Invalid("PLANNING_OTHER_PROJECT", "A planning chat only reaches its own project", nil)
	}
	return nil
}

func (s *Service) requireProject(ctx context.Context, id domain.ProjectID) error {
	project, ok, err := s.store.GetProject(ctx, string(id))
	if err != nil {
		return fmt.Errorf("planning: project %s: %w", id, err)
	}
	if !ok || !project.ArchivedAt.IsZero() {
		return apierr.NotFound("PROJECT_NOT_FOUND", "Unknown project")
	}
	return nil
}

func (s *Service) idea(ctx context.Context, id string) (domain.PlanningIdea, error) {
	idea, err := s.store.GetPlanningIdea(ctx, id)
	return idea, apiError(err)
}

func apiError(err error) error {
	switch {
	case errors.Is(err, domain.ErrPlanningIdeaNotFound):
		return apierr.NotFound("PLANNING_IDEA_NOT_FOUND", "Unknown idea")
	case errors.Is(err, domain.ErrPlanningQuestionNotFound):
		return apierr.NotFound("PLANNING_QUESTION_NOT_FOUND", "Unknown question")
	default:
		return err
	}
}

func validText(field, value string, maxRunes int) error {
	if utf8.RuneCountInString(value) > maxRunes {
		return apierr.Invalid("PLANNING_TOO_LONG", fmt.Sprintf("%s must be %d characters or fewer", field, maxRunes), nil)
	}
	return nil
}

func validDocument(title, summary, body string) error {
	if strings.TrimSpace(title) == "" {
		return apierr.Invalid("PLANNING_TITLE_REQUIRED", "An idea needs a title", nil)
	}
	if err := validText("title", title, maxTitleRunes); err != nil {
		return err
	}
	if err := validText("summary", summary, maxSummaryRunes); err != nil {
		return err
	}
	if len(body) > maxBodyBytes {
		return apierr.Invalid("PLANNING_TOO_LONG", "The document is too large", nil)
	}
	return nil
}

// CreateIdea stores a new idea.
func (s *Service) CreateIdea(ctx context.Context, projectID domain.ProjectID, in IdeaInput, actor Actor) (IdeaDetailView, error) {
	if err := s.requireProject(ctx, projectID); err != nil {
		return IdeaDetailView{}, err
	}
	author, caller, err := s.author(ctx, actor)
	if err != nil {
		return IdeaDetailView{}, err
	}
	if err := checkScope(caller, projectID); err != nil {
		return IdeaDetailView{}, err
	}
	title := strings.TrimSpace(in.Title)
	if err := validDocument(title, in.Summary, in.Body); err != nil {
		return IdeaDetailView{}, err
	}
	chatID := in.ChatSessionID
	if caller.Kind == domain.KindPlanner {
		chatID = caller.ID
	}
	if chatID != "" {
		chat, ok, err := s.store.GetSession(ctx, chatID)
		if err != nil {
			return IdeaDetailView{}, err
		}
		if !ok || chat.Kind != domain.KindPlanner || chat.ProjectID != projectID {
			return IdeaDetailView{}, apierr.Invalid("PLANNING_CHAT_NOT_FOUND", "Unknown planning chat in this project", nil)
		}
	}
	locale := in.Locale
	if locale == "" && chatID != "" {
		if locale, err = s.store.PlanningChatLocale(ctx, chatID); err != nil {
			return IdeaDetailView{}, err
		}
	}
	now := s.now()
	idea := domain.PlanningIdea{
		ID: uuid.NewString(), ProjectID: projectID, ChatSessionID: chatID,
		Title: title, Summary: in.Summary, Body: in.Body, Locale: locale, Version: 1,
		Author: author, Complete: in.Complete, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreatePlanningIdea(ctx, idea); err != nil {
		return IdeaDetailView{}, fmt.Errorf("planning: create idea: %w", err)
	}
	s.writeFile(ctx, idea.ID)
	if chatID != "" {
		// The plan is saved; a chat that keeps its old name is only less telling.
		if err := s.nameChat(ctx, chatID, cmp.Or(chatTitle(strings.TrimSpace(in.ChatName)), chatTitle(title))); err != nil {
			s.log.Warn("planning: name chat", "sessionID", chatID, "error", err)
		}
	}
	return s.Idea(ctx, idea.ID)
}

// UpdateIdea saves a new version over the one the writer read. When the idea
// moved on, nothing is written and the conflict carries the current document.
func (s *Service) UpdateIdea(ctx context.Context, id string, patch IdeaPatch, actor Actor) (IdeaDetailView, error) {
	current, err := s.idea(ctx, id)
	if err != nil {
		return IdeaDetailView{}, err
	}
	author, caller, err := s.author(ctx, actor)
	if err != nil {
		return IdeaDetailView{}, err
	}
	if err := checkScope(caller, current.ProjectID); err != nil {
		return IdeaDetailView{}, err
	}
	if patch.Version <= 0 {
		return IdeaDetailView{}, apierr.Invalid("PLANNING_VERSION_REQUIRED", "Send the version you read", nil)
	}
	next := current
	if patch.Title != nil {
		next.Title = strings.TrimSpace(*patch.Title)
	}
	if patch.Summary != nil {
		next.Summary = *patch.Summary
	}
	if patch.Body != nil {
		next.Body = *patch.Body
	}
	if patch.Complete != nil {
		next.Complete = *patch.Complete
	}
	if err := validDocument(next.Title, next.Summary, next.Body); err != nil {
		return IdeaDetailView{}, err
	}
	// An implemented plan can still be renamed.
	if next.Summary != current.Summary || next.Body != current.Body || next.Complete != current.Complete {
		if err := s.requireUnimplemented(ctx, id); err != nil {
			return IdeaDetailView{}, err
		}
	}
	next.Author = author
	next.UpdatedAt = s.now()
	if _, err := s.store.SavePlanningIdea(ctx, next, patch.Version); err != nil {
		if !errors.Is(err, domain.ErrPlanningIdeaConflict) {
			return IdeaDetailView{}, apiError(err)
		}
		latest, readErr := s.Idea(ctx, id)
		if readErr != nil {
			return IdeaDetailView{}, readErr
		}
		return IdeaDetailView{}, apierr.Conflict("PLANNING_IDEA_CONFLICT", "The document changed since you read it",
			map[string]any{"currentVersion": latest.Version, "current": latest})
	}
	s.writeFile(ctx, id)
	return s.Idea(ctx, id)
}

// Idea reads one idea with its document.
func (s *Service) Idea(ctx context.Context, id string) (IdeaDetailView, error) {
	idea, err := s.idea(ctx, id)
	if err != nil {
		return IdeaDetailView{}, err
	}
	questions, err := s.store.ListPlanningQuestions(ctx, id)
	if err != nil {
		return IdeaDetailView{}, err
	}
	launches, err := s.store.ListPlanningIdeaLaunches(ctx, id)
	if err != nil {
		return IdeaDetailView{}, err
	}
	launches, err = s.resolveLaunches(ctx, idea.ProjectID, launches)
	if err != nil {
		return IdeaDetailView{}, err
	}
	view, err := s.ideaView(ctx, idea, questions, launches)
	if err != nil {
		return IdeaDetailView{}, err
	}
	return IdeaDetailView{IdeaView: view, Body: idea.Body, Document: composeDocument(idea, questions)}, nil
}

// MoveInput is an idea's new place: right before or right after another one.
type MoveInput struct {
	BeforeIdeaID string
	AfterIdeaID  string
}

// MoveIdea changes the person's priority order. Moving relative to a neighbour
// leaves the ideas a filter hides where they were among the rest.
func (s *Service) MoveIdea(ctx context.Context, id string, in MoveInput) error {
	anchor, after := in.BeforeIdeaID, false
	if in.AfterIdeaID != "" {
		anchor, after = in.AfterIdeaID, true
	}
	if anchor == "" || anchor == id || (in.BeforeIdeaID != "" && in.AfterIdeaID != "") {
		return apierr.Invalid("PLANNING_MOVE_INVALID", "Name one other idea to move before or after", nil)
	}
	idea, err := s.idea(ctx, id)
	if err != nil {
		return err
	}
	return apiError(s.store.MovePlanningIdea(ctx, idea.ProjectID, id, anchor, after))
}

// Ideas lists a project's ideas in the person's priority order.
func (s *Service) Ideas(ctx context.Context, projectID domain.ProjectID) ([]IdeaView, error) {
	if err := s.requireProject(ctx, projectID); err != nil {
		return nil, err
	}
	return s.ideaViews(ctx, projectID)
}

func (s *Service) ideaViews(ctx context.Context, projectID domain.ProjectID) ([]IdeaView, error) {
	ideas, err := s.store.ListPlanningIdeas(ctx, projectID)
	if err != nil {
		return nil, err
	}
	questions, err := s.store.ListPlanningProjectQuestions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	launches, err := s.store.ListPlanningProjectLaunches(ctx, projectID)
	if err != nil {
		return nil, err
	}
	launches, err = s.resolveLaunches(ctx, projectID, launches)
	if err != nil {
		return nil, err
	}
	questionsByIdea := map[string][]domain.PlanningQuestion{}
	for _, q := range questions {
		questionsByIdea[q.IdeaID] = append(questionsByIdea[q.IdeaID], q)
	}
	launchesByIdea := map[string][]domain.PlanningLaunch{}
	for _, l := range launches {
		launchesByIdea[l.IdeaID] = append(launchesByIdea[l.IdeaID], l)
	}
	out := make([]IdeaView, 0, len(ideas))
	for _, idea := range ideas {
		view, err := s.ideaView(ctx, idea, questionsByIdea[idea.ID], launchesByIdea[idea.ID])
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *Service) ideaView(ctx context.Context, idea domain.PlanningIdea, questions []domain.PlanningQuestion, launches []domain.PlanningLaunch) (IdeaView, error) {
	view := IdeaView{
		ID: idea.ID, ProjectID: string(idea.ProjectID), Title: idea.Title, Summary: idea.Summary,
		Complete: idea.Complete, Author: string(idea.Author), Version: idea.Version,
		Questions: []QuestionView{}, Launches: []LaunchView{}, CreatedAt: idea.CreatedAt, UpdatedAt: idea.UpdatedAt,
	}
	if idea.ChatSessionID != "" {
		chat, ok, err := s.store.GetSession(ctx, idea.ChatSessionID)
		if err != nil {
			return IdeaView{}, err
		}
		if ok {
			chatID := string(chat.ID)
			view.ChatSessionID, view.ChatTitle = &chatID, chat.DisplayName
		}
	}
	for _, q := range questions {
		view.Questions = append(view.Questions, questionView(q))
		if q.Pending() {
			view.PendingQuestions++
		}
	}
	latest := latestLaunch(launches)
	view.DoneAt = sinceLaunch(idea.DoneAt, latest)
	facts := domain.PlanningIdeaFacts{
		DoneByPerson: view.DoneAt != nil, PendingQuestions: view.PendingQuestions, Complete: idea.Complete,
		IssueCompleted: idea.Issue != nil && sinceLaunch(idea.Issue.ClosedAt, latest) != nil,
		LastActivity:   idea.UpdatedAt, Now: s.now(),
	}
	if idea.Issue != nil {
		view.Issue = &IssueRefView{
			Provider: idea.Issue.Provider, Repo: idea.Issue.Repo, Number: idea.Issue.Number,
			URL: idea.Issue.URL, ClosedAt: idea.Issue.ClosedAt,
		}
	}
	// A session that cannot be checked is shown as still working.
	live, err := s.liveLaunch(ctx, launches)
	if err != nil && !isStateUnknown(err) {
		return IdeaView{}, err
	}
	done := integrated(launches)
	// The one still at work stands for the idea, even if a later one failed. It
	// goes last, which is where the app looks for the session to open.
	current := latest
	if live != nil {
		current = live
		launches = append(slices.DeleteFunc(slices.Clone(launches), func(x domain.PlanningLaunch) bool { return x.ID == live.ID }), *live)
	}
	for _, l := range launches {
		view.Launches = append(view.Launches, LaunchView{
			ID: l.ID, Target: string(l.Target), SessionID: string(l.SessionID), Queued: l.Queued,
			IntegratedAt: l.IntegratedAt, CreatedAt: l.CreatedAt,
		})
	}
	if current != nil {
		facts.HasLaunch = true
		facts.LaunchIntegrated = done
		facts.LaunchQueued = current.Queued
		facts.SessionLive = live != nil && !current.Queued
		// Only an orchestrator has a workflow plan.
		if plan, ok := s.launchedPlan(ctx, *current); ok {
			facts.LaunchIntegrated = facts.LaunchIntegrated || plan.Status == string(domain.WorkflowPlanIntegrated)
			progress := ProgressView{Total: len(plan.Nodes)}
			for _, node := range plan.Nodes {
				switch domain.WorkflowNodeState(node.State) {
				case domain.NodeIntegrated, domain.NodeDone:
					progress.Done++
				}
			}
			view.Progress = &progress
		}
	}
	view.Status = string(domain.DerivePlanningIdeaStatus(facts))
	return view, nil
}

func (s *Service) launchedPlan(ctx context.Context, launch domain.PlanningLaunch) (workflowsvc.PlanView, bool) {
	if launch.Target != domain.PlanningTargetOrchestrator || launch.SessionID == "" {
		return workflowsvc.PlanView{}, false
	}
	return s.plan(ctx, launch.SessionID)
}

// plan reads an orchestrator's plan; one that has none, or cannot be read,
// only leaves the card without progress.
func (s *Service) plan(ctx context.Context, orchestrator domain.SessionID) (workflowsvc.PlanView, bool) {
	if s.plans == nil {
		return workflowsvc.PlanView{}, false
	}
	plan, err := s.plans.PlanForSession(ctx, orchestrator)
	if err != nil {
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindNotFound {
			s.log.Warn("planning: read workflow plan", "sessionID", orchestrator, "error", err)
		}
		return workflowsvc.PlanView{}, false
	}
	return plan, true
}

func questionView(q domain.PlanningQuestion) QuestionView {
	return QuestionView{
		ID: q.ID, Text: q.Text, Options: append([]string{}, q.Options...), Answer: q.Answer,
		AskedAt: q.AskedAt, AnsweredAt: q.AnsweredAt,
	}
}

// Versions lists an idea's document versions, newest first.
func (s *Service) Versions(ctx context.Context, id string) ([]VersionView, error) {
	if _, err := s.idea(ctx, id); err != nil {
		return nil, err
	}
	versions, err := s.store.ListPlanningIdeaVersions(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]VersionView, 0, len(versions))
	for _, v := range versions {
		out = append(out, VersionView{
			Version: v.Version, Title: v.Title, Summary: v.Summary, Body: v.Body,
			Author: string(v.Author), CreatedAt: v.CreatedAt,
		})
	}
	return out, nil
}

// latestLaunch is the newest of an idea's launches, listed oldest first.
func latestLaunch(launches []domain.PlanningLaunch) *domain.PlanningLaunch {
	if len(launches) == 0 {
		return nil
	}
	return &launches[len(launches)-1]
}

// sinceLaunch drops a completion mark, the person's or the closed issue's, made
// before the latest launch: the idea follows its new work.
func sinceLaunch(at *time.Time, latest *domain.PlanningLaunch) *time.Time {
	if at != nil && latest != nil && at.Before(latest.CreatedAt) {
		return nil
	}
	return at
}

// SetDone marks an idea done by the person, or clears the mark.
func (s *Service) SetDone(ctx context.Context, id string, done bool) (IdeaDetailView, error) {
	idea, err := s.idea(ctx, id)
	if err != nil {
		return IdeaDetailView{}, err
	}
	launches, err := s.store.ListPlanningIdeaLaunches(ctx, id)
	if err != nil {
		return IdeaDetailView{}, err
	}
	launches, err = s.resolveLaunches(ctx, idea.ProjectID, launches)
	if err != nil {
		return IdeaDetailView{}, err
	}
	// Marking twice keeps the first date and is not new activity. A mark from
	// before the latest launch no longer counts.
	if done == (sinceLaunch(idea.DoneAt, latestLaunch(launches)) == nil) {
		now := s.now()
		var at *time.Time
		if done {
			at = &now
		}
		if err := s.store.SetPlanningIdeaDone(ctx, id, at, now); err != nil {
			return IdeaDetailView{}, apiError(err)
		}
	}
	s.settleAfterWrite(ctx, idea.ChatSessionID)
	return s.Idea(ctx, id)
}

// DeleteIdea removes an idea and its file.
func (s *Service) DeleteIdea(ctx context.Context, id string) error {
	idea, err := s.idea(ctx, id)
	if err != nil {
		return err
	}
	questions, err := s.store.ListPlanningQuestions(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeletePlanningIdea(ctx, id); err != nil {
		return apiError(err)
	}
	s.releaseQuestions(ctx, []domain.PlanningIdea{idea}, questions)
	s.removeFile(idea)
	s.settleAfterWrite(ctx, idea.ChatSessionID)
	return nil
}

// DeleteProject removes everything planned for a project being removed.
func (s *Service) DeleteProject(ctx context.Context, projectID domain.ProjectID) error {
	ideas, err := s.store.ListPlanningIdeas(ctx, projectID)
	if err != nil {
		return fmt.Errorf("planning: list ideas of %s: %w", projectID, err)
	}
	questions, err := s.store.ListPlanningProjectQuestions(ctx, projectID)
	if err != nil {
		return fmt.Errorf("planning: list questions of %s: %w", projectID, err)
	}
	if err := s.store.DeletePlanningProjectIdeas(ctx, projectID); err != nil {
		return fmt.Errorf("planning: delete ideas of %s: %w", projectID, err)
	}
	s.releaseQuestions(ctx, ideas, questions)
	s.removeProjectFiles(projectID)
	return nil
}
