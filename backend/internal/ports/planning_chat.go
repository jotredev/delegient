package ports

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
