package planning

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

const maxChatTitleRunes = 60

// Chat statuses.
const (
	chatWorking  = "working"
	chatNeedsYou = "needs_you"
	chatIdle     = "idle"
	chatClosed   = "closed"
)

// ChatView is one planning chat in a project's list.
type ChatView struct {
	SessionID string `json:"sessionId"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	Harness   string `json:"harness"`
	Status    string `json:"status" enum:"working,needs_you,idle,closed"`
	IdeaCount int    `json:"ideaCount"`
	// AwaitingAnswer is true while the chat or one of its ideas waits on the person.
	AwaitingAnswer bool `json:"awaitingAnswer"`
	Closed         bool `json:"closed"`
	// Implemented: every one of its plans is implemented, so it takes no more
	// messages.
	Implemented bool      `json:"implemented"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// NewChatInput starts a planning chat with its first message.
type NewChatInput struct {
	Message     string
	Harness     domain.AgentHarness
	Model       string
	Effort      string
	Locale      string
	Attachments []ports.SpawnAttachment
}

// StartChat opens a planning chat.
func (s *Service) StartChat(ctx context.Context, projectID domain.ProjectID, in NewChatInput) (ChatView, error) {
	if err := s.requireProject(ctx, projectID); err != nil {
		return ChatView{}, err
	}
	message := strings.TrimSpace(in.Message)
	if message == "" {
		return ChatView{}, apierr.Invalid("PLANNING_MESSAGE_REQUIRED", "Write what you want to plan", nil)
	}
	session, _, _, err := s.sessions.Spawn(ctx, ports.SpawnConfig{
		ProjectID: projectID, Kind: domain.KindPlanner, Harness: in.Harness, Prompt: message,
		AgentConfig: domain.AgentConfig{Model: in.Model, Effort: in.Effort}, EffortOverride: in.Effort != "",
		DisplayName: chatTitle(message), Attachments: in.Attachments,
	})
	if err != nil {
		return ChatView{}, err
	}
	// The chat exists and has the message, so losing its language only leaves
	// its ideas' headings in English.
	if err := s.store.CreatePlanningChat(context.WithoutCancel(ctx), session.ID, projectID, in.Locale, s.now()); err != nil {
		s.log.Warn("planning: record chat language", "sessionID", session.ID, "error", err)
	}
	return chatView(session.SessionRecord, 0, 0), nil
}

func chatTitle(message string) string {
	line, _, _ := strings.Cut(message, "\n")
	line = strings.Join(strings.Fields(line), " ")
	if utf8.RuneCountInString(line) <= maxChatTitleRunes {
		return line
	}
	return strings.TrimSpace(string([]rune(line)[:maxChatTitleRunes-1])) + "…"
}

// Chats lists a project's planning chats, most recently active first.
func (s *Service) Chats(ctx context.Context, projectID domain.ProjectID) ([]ChatView, error) {
	if err := s.requireProject(ctx, projectID); err != nil {
		return nil, err
	}
	sessions, err := s.store.ListSessions(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("planning: list chats: %w", err)
	}
	ideas, err := s.ideaViews(ctx, projectID)
	if err != nil {
		return nil, err
	}
	questions, err := s.store.ListPlanningProjectQuestions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	ideaCount := map[domain.SessionID]int{}
	chatOfIdea := map[string]domain.SessionID{}
	for _, idea := range ideas {
		if idea.ChatSessionID == nil {
			continue
		}
		chat := domain.SessionID(*idea.ChatSessionID)
		ideaCount[chat]++
		// An implemented plan no longer waits on anyone.
		if idea.Status != string(domain.PlanningIdeaDone) {
			chatOfIdea[idea.ID] = chat
		}
	}
	implemented := implementedChats(ideas)
	pending := map[domain.SessionID]int{}
	for _, q := range questions {
		if chat, ok := chatOfIdea[q.IdeaID]; ok && q.Pending() {
			pending[chat]++
		}
	}
	out := []ChatView{}
	for _, rec := range sessions {
		if rec.Kind != domain.KindPlanner || rec.IsTaskPreparation {
			continue
		}
		view := chatView(rec, ideaCount[rec.ID], pending[rec.ID])
		view.Implemented = implemented[rec.ID]
		if view.Implemented {
			busy := false
			if !view.Closed {
				if busy, err = s.answering(ctx, rec); err != nil {
					return nil, fmt.Errorf("planning: list chats: %w", err)
				}
			}
			// With no turn or card left, it waits for nothing.
			if !busy {
				view.AwaitingAnswer = false
				if !view.Closed {
					view.Status = chatIdle
				}
			}
		}
		out = append(out, view)
	}
	slices.SortStableFunc(out, func(a, b ChatView) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	return out, nil
}

func chatView(rec domain.SessionRecord, ideas, pendingQuestions int) ChatView {
	view := ChatView{
		SessionID: string(rec.ID), ProjectID: string(rec.ProjectID), Title: rec.DisplayName, Harness: string(rec.Harness),
		IdeaCount: ideas, Closed: rec.IsTerminated, CreatedAt: rec.CreatedAt, UpdatedAt: rec.UpdatedAt,
	}
	asking := rec.Activity.State == domain.ActivityWaitingInput || rec.Activity.State == domain.ActivityBlocked
	view.AwaitingAnswer = pendingQuestions > 0 || (asking && !rec.IsTerminated)
	switch {
	case rec.IsTerminated:
		view.Status = chatClosed
	case asking:
		view.Status = chatNeedsYou
	case rec.Activity.State == domain.ActivityActive || rec.ProvisionState.IsProvisioning():
		view.Status = chatWorking
	case pendingQuestions > 0:
		view.Status = chatNeedsYou
	default:
		view.Status = chatIdle
	}
	return view
}

// Issue reads one of the project's tracker issues, for a chat or the person.
func (s *Service) Issue(ctx context.Context, projectID domain.ProjectID, number string) (IssueView, error) {
	if err := s.requireProject(ctx, projectID); err != nil {
		return IssueView{}, err
	}
	n, err := strconv.Atoi(strings.TrimPrefix(number, "#"))
	if err != nil || n <= 0 {
		return IssueView{}, apierr.Invalid("PLANNING_ISSUE_NUMBER", "Send a positive issue number", nil)
	}
	issue, err := s.sessions.ProjectIssue(ctx, projectID, n)
	if err != nil {
		return IssueView{}, err
	}
	return IssueView{
		Number: n, Title: issue.Title, Body: issue.Body, State: string(issue.State), URL: issue.URL,
		Labels: append([]string{}, issue.Labels...),
	}, nil
}

// IssueView is one tracker issue.
type IssueView struct {
	Number int      `json:"number"`
	Title  string   `json:"title"`
	Body   string   `json:"body"`
	State  string   `json:"state"`
	URL    string   `json:"url"`
	Labels []string `json:"labels" nullable:"false"`
}

// IsPlanningChat reports whether a session is a planning chat.
func (s *Service) IsPlanningChat(ctx context.Context, id domain.SessionID) (bool, error) {
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil {
		return false, err
	}
	return ok && rec.Kind == domain.KindPlanner, nil
}
