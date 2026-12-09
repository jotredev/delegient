import { useQuery } from "@tanstack/react-query";
import { useCallback } from "react";
import type { components } from "../../api/schema";
import { apiClient, apiErrorCode } from "../lib/api-client";
import { apiErrorException } from "../lib/api-error-exception";
import { IS_DEV } from "../lib/is-dev";
import { workflowSessionPlanQueryKey } from "../lib/workflow-plan";

export type WorkflowPlan = components["schemas"]["WorkflowPlan"];
export type WorkflowPlanQuery = {
	plan: WorkflowPlan | null;
	isLoading: boolean;
	isError: boolean;
	refetch: () => void;
};

const NO_PLAN_CODE = "WORKFLOW_PLAN_NOT_FOUND";

async function fetchSessionWorkflowPlan(sessionId: string): Promise<WorkflowPlan | null> {
	const { data, error } = await apiClient.GET("/api/v1/sessions/{sessionId}/workflow-plan", {
		params: { path: { sessionId } },
	});
	if (error) {
		if (apiErrorCode(error) === NO_PLAN_CODE) return null;
		throw apiErrorException(error);
	}
	return data?.plan ?? null;
}

async function loadPlan(sessionId: string): Promise<WorkflowPlan | null> {
	if (IS_DEV) {
		// Dynamic import inside the compile-time gate: Vite drops the whole
		// branch, and the fixture with it, from production builds.
		const fixture = await import("../dev/workflow-demo-fixture");
		const scenario = fixture.workflowDemoScenarioFromStorage();
		if (scenario) return fixture.workflowDemoPlan(scenario, sessionId);
	}
	return fetchSessionWorkflowPlan(sessionId);
}

/**
 * The workflow plan of an orchestrator session. `plan` is null (and `isError`
 * false) while the daemon has no plan for the session, so the tab stays hidden.
 * The event transport invalidates `workflowPlanQueryRoot`, which refetches this.
 */
export function useSessionWorkflowPlanQuery(sessionId: string | undefined, enabled = true): WorkflowPlanQuery {
	const query = useQuery({
		queryKey: workflowSessionPlanQueryKey(sessionId ?? ""),
		queryFn: () => loadPlan(sessionId as string),
		enabled: enabled && !!sessionId,
		retry: false,
		refetchOnWindowFocus: false,
	});
	const { refetch } = query;
	const retry = useCallback(() => void refetch(), [refetch]);
	return {
		plan: query.data ?? null,
		isLoading: query.isLoading,
		isError: query.isError,
		refetch: retry,
	};
}
