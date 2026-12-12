/** Query-key prefix shared by every workflow plan query; the event transport invalidates it. */
export const workflowPlanQueryRoot = ["workflow-plan"] as const;

/** One plan by id (`GET /workflow-plans/{planId}`). */
export const workflowPlanQueryKey = (planId: string) => ["workflow-plan", planId] as const;

/** The plan an orchestrator (or one of its workers) belongs to (`GET /sessions/{sessionId}/workflow-plan`). */
export const workflowSessionPlanQueryKey = (sessionId: string) => ["workflow-plan", "session", sessionId] as const;

/** Time segments and counted time of one plan (`GET /workflow-plans/{planId}/time`). */
export const workflowPlanTimeQueryKey = (planId: string) => ["workflow-plan", planId, "time"] as const;
