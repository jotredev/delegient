package httpd

import (
	"context"
	"net/http"
	"regexp"

	"github.com/aoagents/agent-orchestrator/backend/internal/caller"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
)

// PlannerSessions answers whether a session is a planning chat.
type PlannerSessions interface {
	IsPlanningChat(ctx context.Context, id domain.SessionID) (bool, error)
}

// plannerWrites are the only changes a planning chat's agent may make: its
// ideas, their questions, never a delete of an idea or the person's done mark.
var plannerWrites = map[string]*regexp.Regexp{
	http.MethodPost:   regexp.MustCompile(`^/api/v1/(projects/[^/]+/planning/ideas|planning/ideas/[^/]+/questions(/[^/]+/answer)?)$`),
	http.MethodPatch:  regexp.MustCompile(`^/api/v1/planning/ideas/[^/]+$`),
	http.MethodDelete: regexp.MustCompile(`^/api/v1/planning/ideas/[^/]+/questions/[^/]+$`),
}

// plannerGuard refuses a planning chat every other change, so it cannot launch
// sessions, claim or merge pull requests, or register plans. The caller header
// is cooperative local identity, like the rest of agent-to-daemon calls.
func plannerGuard(sessions PlannerSessions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := caller.From(r.Context())
			read := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
			allowed := plannerWrites[r.Method]
			if sessions == nil || id == "" || read || (allowed != nil && allowed.MatchString(r.URL.Path)) {
				next.ServeHTTP(w, r)
				return
			}
			planner, err := sessions.IsPlanningChat(r.Context(), domain.SessionID(id))
			if err != nil {
				envelope.WriteError(w, r, err)
				return
			}
			if planner {
				envelope.WriteAPIError(w, r, http.StatusForbidden, "forbidden", "PLANNING_CHAT_READ_ONLY",
					"A planning chat cannot start sessions, claim or merge pull requests, register plans or change anything but its ideas", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
