package ports

import "errors"

// EnvPlanningChat marks the launch of a planning chat for its driver and its
// Delegient tool server. The chat service sets it; no other chat keeps it.
const EnvPlanningChat = "DELEGIENT_PLANNING_CHAT"

// IsPlanningChatEnv reports whether a launch environment is a planning chat's.
func IsPlanningChatEnv(env map[string]string) bool { return env[EnvPlanningChat] == "1" }

// PlanningToolNames are the tools the Delegient tool server offers a planning
// chat, and the only ones it offers it.
var PlanningToolNames = []string{"planning_list_ideas", "planning_save_idea", "planning_ask", "planning_read_issue"}

// PlanningQuestionRequestPrefix starts the request ID of a chat card Delegient
// raises for a planning question: <prefix><ideaID>:<questionID>.
const PlanningQuestionRequestPrefix = "planning-question:"

// PlanningAnswerMessagePrefix starts the client message ID of an answer the
// person gave to a planning question. With AuthoredByUser it makes the relayed
// message theirs in the chat; the ID is what every queue keeps.
const PlanningAnswerMessagePrefix = "planning-answer-"

// ErrPlanningSignIn means the person's Codex sign-in cannot reach a planning
// chat. PlanningSignInMessage is what they are told.
var ErrPlanningSignIn = errors.New("planning chat cannot use the Codex sign-in")

// PlanningSignInMessage explains ErrPlanningSignIn and what to do about it.
const PlanningSignInMessage = "Your Codex sign-in is kept only in the system keychain, which a planning chat cannot use. " +
	"Start the planning chat with Claude Code, or set cli_auth_credentials_store = \"file\" and sign in to Codex again."
