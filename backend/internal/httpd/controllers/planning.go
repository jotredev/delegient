package controllers

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/caller"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apispec"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
)

// PlanningService is the controller-facing planning contract.
type PlanningService interface {
	Chats(ctx context.Context, projectID domain.ProjectID) ([]planning.ChatView, error)
	StartChat(ctx context.Context, projectID domain.ProjectID, in planning.NewChatInput) (planning.ChatView, error)
	Ideas(ctx context.Context, projectID domain.ProjectID) ([]planning.IdeaView, error)
	CreateIdea(ctx context.Context, projectID domain.ProjectID, in planning.IdeaInput, actor planning.Actor) (planning.IdeaDetailView, error)
	Idea(ctx context.Context, id string) (planning.IdeaDetailView, error)
	UpdateIdea(ctx context.Context, id string, patch planning.IdeaPatch, actor planning.Actor) (planning.IdeaDetailView, error)
	DeleteIdea(ctx context.Context, id string) error
	MoveIdea(ctx context.Context, id string, in planning.MoveInput) error
	Versions(ctx context.Context, id string) ([]planning.VersionView, error)
	AddQuestion(ctx context.Context, ideaID, text string, options []string, actor planning.Actor) (planning.IdeaDetailView, error)
	AnswerQuestion(ctx context.Context, ideaID, questionID, answer string, actor planning.Actor) (planning.IdeaDetailView, error)
	AskQuestion(ctx context.Context, ideaID, text string, options []string, actor planning.Actor) (planning.IdeaDetailView, error)
	DeleteQuestion(ctx context.Context, ideaID, questionID string, actor planning.Actor) (planning.IdeaDetailView, error)
	SetDone(ctx context.Context, id string, done bool) (planning.IdeaDetailView, error)
	Issue(ctx context.Context, projectID domain.ProjectID, number string) (planning.IssueView, error)
	CreateIssues(ctx context.Context, projectID domain.ProjectID, in planning.IssuesInput) (planning.IssuesResult, error)
	Launch(ctx context.Context, projectID domain.ProjectID, in planning.LaunchInput) (planning.LaunchResult, error)
}

// PlanningController serves the project planning routes. A nil Svc answers 501.
type PlanningController struct {
	Svc PlanningService
}

// Register mounts the planning routes on r.
func (c *PlanningController) Register(r chi.Router) {
	route := func(method, path string, handle http.HandlerFunc) {
		r.Method(method, path, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if c.Svc == nil {
				apispec.NotImplemented(w, req, method, "/api/v1"+path)
				return
			}
			handle(w, req)
		}))
	}
	route(http.MethodGet, "/projects/{projectId}/planning/chats", c.chats)
	route(http.MethodPost, "/projects/{projectId}/planning/chats", c.startChat)
	route(http.MethodGet, "/projects/{projectId}/planning/ideas", c.ideas)
	route(http.MethodPost, "/projects/{projectId}/planning/ideas", c.createIdea)
	route(http.MethodGet, "/projects/{projectId}/planning/issues/{number}", c.issue)
	route(http.MethodPost, "/projects/{projectId}/planning/issues", c.createIssues)
	route(http.MethodPost, "/projects/{projectId}/planning/launch", c.launch)
	route(http.MethodGet, "/planning/ideas/{ideaId}", c.idea)
	route(http.MethodPatch, "/planning/ideas/{ideaId}", c.updateIdea)
	route(http.MethodDelete, "/planning/ideas/{ideaId}", c.deleteIdea)
	route(http.MethodPut, "/planning/ideas/{ideaId}/position", c.moveIdea)
	route(http.MethodGet, "/planning/ideas/{ideaId}/versions", c.versions)
	route(http.MethodPost, "/planning/ideas/{ideaId}/questions", c.addQuestion)
	route(http.MethodPost, "/planning/ideas/{ideaId}/questions/{questionId}/answer", c.answerQuestion)
	route(http.MethodDelete, "/planning/ideas/{ideaId}/questions/{questionId}", c.deleteQuestion)
	route(http.MethodPost, "/planning/ideas/{ideaId}/done", c.setDone(true))
	route(http.MethodDelete, "/planning/ideas/{ideaId}/done", c.setDone(false))
}

func planningProject(r *http.Request) domain.ProjectID {
	return domain.ProjectID(chi.URLParam(r, "projectId"))
}

func planningActor(r *http.Request) planning.Actor {
	return planning.Actor{Session: domain.SessionID(caller.From(r.Context()))}
}

func planningBody(w http.ResponseWriter, r *http.Request, limit int64, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := decodeJSONStrict(r, out); err != nil {
		envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", "INVALID_JSON", "Invalid JSON body", nil)
		return false
	}
	return true
}

// maxPlanningBodyBytes fits a full document with its JSON escaping.
const maxPlanningBodyBytes = 4 << 20

func writePlanning(w http.ResponseWriter, r *http.Request, status int, body any, err error) {
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	envelope.WriteJSON(w, status, body)
}

func (c *PlanningController) chats(w http.ResponseWriter, r *http.Request) {
	chats, err := c.Svc.Chats(r.Context(), planningProject(r))
	writePlanning(w, r, http.StatusOK, ListPlanningChatsResponse{Chats: chats}, err)
}

func (c *PlanningController) startChat(w http.ResponseWriter, r *http.Request) {
	var req StartPlanningChatRequest
	if !planningBody(w, r, maxSpawnBodyBytes, &req) {
		return
	}
	if len(req.Message) > maxPromptLen {
		envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", "PROMPT_TOO_LONG", "Message must be 100 KiB or fewer", nil)
		return
	}
	attachments, attachErr := decodeSpawnAttachments(req.Attachments)
	if attachErr != nil {
		envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", attachErr.code, attachErr.message, nil)
		return
	}
	chat, err := c.Svc.StartChat(r.Context(), planningProject(r), planning.NewChatInput{
		Message: req.Message, Harness: req.Harness, Model: strings.TrimSpace(req.Model), Effort: strings.TrimSpace(req.Effort),
		Locale: strings.TrimSpace(req.Locale), Attachments: attachments,
	})
	writePlanning(w, r, http.StatusCreated, PlanningChatResponse{Chat: chat}, err)
}

func (c *PlanningController) ideas(w http.ResponseWriter, r *http.Request) {
	ideas, err := c.Svc.Ideas(r.Context(), planningProject(r))
	writePlanning(w, r, http.StatusOK, ListPlanningIdeasResponse{Ideas: ideas}, err)
}

func (c *PlanningController) createIdea(w http.ResponseWriter, r *http.Request) {
	var req CreatePlanningIdeaRequest
	if !planningBody(w, r, maxPlanningBodyBytes, &req) {
		return
	}
	idea, err := c.Svc.CreateIdea(r.Context(), planningProject(r), planning.IdeaInput{
		Title: req.Title, Summary: req.Summary, Body: req.Body, Complete: req.Complete,
		ChatSessionID: domain.SessionID(req.ChatSessionID), Locale: strings.TrimSpace(req.Locale),
		ChatName: req.ChatName,
	}, planningActor(r))
	writePlanning(w, r, http.StatusCreated, PlanningIdeaResponse{Idea: idea}, err)
}

func (c *PlanningController) idea(w http.ResponseWriter, r *http.Request) {
	idea, err := c.Svc.Idea(r.Context(), chi.URLParam(r, "ideaId"))
	writePlanning(w, r, http.StatusOK, PlanningIdeaResponse{Idea: idea}, err)
}

func (c *PlanningController) updateIdea(w http.ResponseWriter, r *http.Request) {
	var req UpdatePlanningIdeaRequest
	if !planningBody(w, r, maxPlanningBodyBytes, &req) {
		return
	}
	idea, err := c.Svc.UpdateIdea(r.Context(), chi.URLParam(r, "ideaId"), planning.IdeaPatch{
		Version: req.Version, Title: req.Title, Summary: req.Summary, Body: req.Body, Complete: req.Complete,
	}, planningActor(r))
	writePlanning(w, r, http.StatusOK, PlanningIdeaResponse{Idea: idea}, err)
}

func (c *PlanningController) deleteIdea(w http.ResponseWriter, r *http.Request) {
	if err := c.Svc.DeleteIdea(r.Context(), chi.URLParam(r, "ideaId")); err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *PlanningController) moveIdea(w http.ResponseWriter, r *http.Request) {
	var req MovePlanningIdeaRequest
	if !planningBody(w, r, maxPlanningBodyBytes, &req) {
		return
	}
	in := planning.MoveInput{BeforeIdeaID: req.BeforeIdeaID, AfterIdeaID: req.AfterIdeaID}
	if err := c.Svc.MoveIdea(r.Context(), chi.URLParam(r, "ideaId"), in); err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *PlanningController) versions(w http.ResponseWriter, r *http.Request) {
	versions, err := c.Svc.Versions(r.Context(), chi.URLParam(r, "ideaId"))
	writePlanning(w, r, http.StatusOK, ListPlanningIdeaVersionsResponse{Versions: versions}, err)
}

func (c *PlanningController) addQuestion(w http.ResponseWriter, r *http.Request) {
	var req AddPlanningQuestionRequest
	if !planningBody(w, r, maxPlanningBodyBytes, &req) {
		return
	}
	add := c.Svc.AddQuestion
	// planning_ask: show the question in the asking chat and answer once the
	// person has.
	if r.URL.Query().Get("ask") == "true" {
		add = c.Svc.AskQuestion
	}
	idea, err := add(r.Context(), chi.URLParam(r, "ideaId"), req.Text, req.Options, planningActor(r))
	writePlanning(w, r, http.StatusCreated, PlanningIdeaResponse{Idea: idea}, err)
}

func (c *PlanningController) answerQuestion(w http.ResponseWriter, r *http.Request) {
	var req AnswerPlanningQuestionRequest
	if !planningBody(w, r, maxPlanningBodyBytes, &req) {
		return
	}
	idea, err := c.Svc.AnswerQuestion(r.Context(), chi.URLParam(r, "ideaId"), chi.URLParam(r, "questionId"), req.Answer, planningActor(r))
	writePlanning(w, r, http.StatusOK, PlanningIdeaResponse{Idea: idea}, err)
}

func (c *PlanningController) deleteQuestion(w http.ResponseWriter, r *http.Request) {
	idea, err := c.Svc.DeleteQuestion(r.Context(), chi.URLParam(r, "ideaId"), chi.URLParam(r, "questionId"), planningActor(r))
	writePlanning(w, r, http.StatusOK, PlanningIdeaResponse{Idea: idea}, err)
}

func (c *PlanningController) setDone(done bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idea, err := c.Svc.SetDone(r.Context(), chi.URLParam(r, "ideaId"), done)
		writePlanning(w, r, http.StatusOK, PlanningIdeaResponse{Idea: idea}, err)
	}
}

func (c *PlanningController) issue(w http.ResponseWriter, r *http.Request) {
	issue, err := c.Svc.Issue(r.Context(), planningProject(r), chi.URLParam(r, "number"))
	writePlanning(w, r, http.StatusOK, PlanningIssueResponse{Issue: issue}, err)
}

func (c *PlanningController) createIssues(w http.ResponseWriter, r *http.Request) {
	var req CreatePlanningIssuesRequest
	if !planningBody(w, r, maxPlanningBodyBytes, &req) {
		return
	}
	out, err := c.Svc.CreateIssues(r.Context(), planningProject(r), planning.IssuesInput{IdeaIDs: req.IdeaIDs, Preview: req.Preview, Fingerprints: req.Fingerprints})
	writePlanning(w, r, http.StatusOK, CreatePlanningIssuesResponse(out), err)
}

func (c *PlanningController) launch(w http.ResponseWriter, r *http.Request) {
	var req LaunchPlanningIdeasRequest
	if !planningBody(w, r, maxPlanningBodyBytes, &req) {
		return
	}
	out, err := c.Svc.Launch(r.Context(), planningProject(r), planning.LaunchInput{IdeaIDs: req.IdeaIDs, RequestID: req.RequestID, Target: domain.PlanningLaunchTarget(req.Target)})
	writePlanning(w, r, http.StatusCreated, LaunchPlanningIdeasResponse{Target: string(out.Target), SessionID: string(out.SessionID), Queued: out.Queued}, err)
}
