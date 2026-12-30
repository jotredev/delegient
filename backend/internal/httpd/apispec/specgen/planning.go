package specgen

import (
	"net/http"

	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/controllers"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
)

func planningOperations() []operation {
	project := []any{controllers.PlanningProjectParam{}}
	idea := []any{controllers.PlanningIdeaParam{}}
	question := []any{controllers.PlanningQuestionParam{}}
	errs := []respUnit{
		{http.StatusBadRequest, envelope.APIError{}},
		{http.StatusForbidden, envelope.APIError{}},
		{http.StatusNotFound, envelope.APIError{}},
		{http.StatusInternalServerError, envelope.APIError{}},
		{http.StatusNotImplemented, envelope.APIError{}},
	}
	ok := func(status int, body any, extra ...respUnit) []respUnit {
		return append(append([]respUnit{{status, body}}, extra...), errs...)
	}
	const tag = "planning"
	ideaResp := controllers.PlanningIdeaResponse{}
	return []operation{
		{method: http.MethodGet, path: "/api/v1/projects/{projectId}/planning/chats", id: "listPlanningChats", tag: tag, summary: "List a project's planning chats", pathParams: project, resps: ok(http.StatusOK, controllers.ListPlanningChatsResponse{})},
		{method: http.MethodPost, path: "/api/v1/projects/{projectId}/planning/chats", id: "startPlanningChat", tag: tag, summary: "Start a read-only planning chat with its first message", pathParams: project, reqBody: controllers.StartPlanningChatRequest{}, resps: ok(http.StatusCreated, controllers.PlanningChatResponse{})},
		{method: http.MethodGet, path: "/api/v1/projects/{projectId}/planning/ideas", id: "listPlanningIdeas", tag: tag, summary: "List a project's ideas", pathParams: project, resps: ok(http.StatusOK, controllers.ListPlanningIdeasResponse{})},
		{method: http.MethodPost, path: "/api/v1/projects/{projectId}/planning/ideas", id: "createPlanningIdea", tag: tag, summary: "Create an idea", pathParams: project, reqBody: controllers.CreatePlanningIdeaRequest{}, resps: ok(http.StatusCreated, ideaResp)},
		{method: http.MethodGet, path: "/api/v1/projects/{projectId}/planning/issues/{number}", id: "getPlanningIssue", tag: tag, summary: "Read one of the project's tracker issues", pathParams: []any{controllers.PlanningIssueParam{}}, resps: ok(http.StatusOK, controllers.PlanningIssueResponse{})},
		{method: http.MethodPost, path: "/api/v1/projects/{projectId}/planning/issues", id: "createPlanningIssues", tag: tag, summary: "Create one issue per idea, or preview it", pathParams: project, reqBody: controllers.CreatePlanningIssuesRequest{}, resps: ok(http.StatusOK, controllers.CreatePlanningIssuesResponse{})},
		{method: http.MethodPost, path: "/api/v1/projects/{projectId}/planning/launch", id: "launchPlanningIdeas", tag: tag, summary: "Launch ideas into an orchestrator", pathParams: project, reqBody: controllers.LaunchPlanningIdeasRequest{}, resps: ok(http.StatusCreated, controllers.LaunchPlanningIdeasResponse{}, respUnit{http.StatusConflict, envelope.APIError{}})},
		{method: http.MethodGet, path: "/api/v1/planning/ideas/{ideaId}", id: "getPlanningIdea", tag: tag, summary: "Get an idea and its document", pathParams: idea, resps: ok(http.StatusOK, ideaResp)},
		{method: http.MethodPatch, path: "/api/v1/planning/ideas/{ideaId}", id: "updatePlanningIdea", tag: tag, summary: "Save a new version of an idea over the version read", pathParams: idea, reqBody: controllers.UpdatePlanningIdeaRequest{}, resps: ok(http.StatusOK, ideaResp, respUnit{http.StatusConflict, envelope.APIError{}})},
		{method: http.MethodDelete, path: "/api/v1/planning/ideas/{ideaId}", id: "deletePlanningIdea", tag: tag, summary: "Delete an idea", pathParams: idea, resps: ok(http.StatusNoContent, nil)},
		{method: http.MethodPut, path: "/api/v1/planning/ideas/{ideaId}/position", id: "movePlanningIdea", tag: tag, summary: "Move an idea in the priority order", pathParams: idea, reqBody: controllers.MovePlanningIdeaRequest{}, resps: ok(http.StatusNoContent, nil)},
		{method: http.MethodGet, path: "/api/v1/planning/ideas/{ideaId}/versions", id: "listPlanningIdeaVersions", tag: tag, summary: "List an idea's document versions", pathParams: idea, resps: ok(http.StatusOK, controllers.ListPlanningIdeaVersionsResponse{})},
		{method: http.MethodPost, path: "/api/v1/planning/ideas/{ideaId}/questions", id: "addPlanningQuestion", tag: tag, summary: "Record something still to decide", pathParams: idea, reqBody: controllers.AddPlanningQuestionRequest{}, resps: ok(http.StatusCreated, ideaResp)},
		{method: http.MethodPost, path: "/api/v1/planning/ideas/{ideaId}/questions/{questionId}/answer", id: "answerPlanningQuestion", tag: tag, summary: "Answer a question and send it to the idea's chat", pathParams: question, reqBody: controllers.AnswerPlanningQuestionRequest{}, resps: ok(http.StatusOK, ideaResp)},
		{method: http.MethodDelete, path: "/api/v1/planning/ideas/{ideaId}/questions/{questionId}", id: "deletePlanningQuestion", tag: tag, summary: "Remove a question", pathParams: question, resps: ok(http.StatusOK, ideaResp)},
		{method: http.MethodPost, path: "/api/v1/planning/ideas/{ideaId}/done", id: "markPlanningIdeaDone", tag: tag, summary: "Mark an idea done", pathParams: idea, resps: ok(http.StatusOK, ideaResp)},
		{method: http.MethodDelete, path: "/api/v1/planning/ideas/{ideaId}/done", id: "unmarkPlanningIdeaDone", tag: tag, summary: "Clear an idea's done mark", pathParams: idea, resps: ok(http.StatusOK, ideaResp)},
	}
}
