import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { AoError } from "../../../../../packages/shared/telemetry/ao-error";
import type { components } from "../../../api/schema";
import { workspaceQueryKey } from "../../hooks/useWorkspaceQuery";
import { apiClient, apiErrorCode, apiErrorMessage } from "../../lib/api-client";
import { planningQueryRoot } from "../../lib/planning-query";
import { planningIdeasQueryOptions, type PlanningIdea } from "./usePlanning";

export type IssuesOutcome = components["schemas"]["CreatePlanningIssuesResponse"];
export type LaunchTarget = "orchestrator" | "worker";

/** How often closed issues are asked about while the ideas are on screen. */
const ISSUE_CHECK_MS = 3 * 60_000;

/** A refused request carries the daemon's envelope; anything else lost the answer. */
export function useLaunchErrorText() {
	const { t } = useTranslation();
	return (error: unknown) => {
		switch (apiErrorCode(error)) {
			case "PLANNING_PROMPT_TOO_LONG":
				return t("planning.launch.tooLong");
			case "PLANNING_NO_TRACKER":
				return t("planning.launch.noTracker");
			case "CLIENT_REQUEST_INCOMPLETE":
				return t("planning.launch.stillStarting");
			case "PLANNING_FAILED_SESSION_OPEN":
				return t("planning.launch.failedSessionOpen");
			case "PLANNING_SESSION_STATE_UNKNOWN":
				return t("planning.launch.stateUnknown");
			case "PLANNING_START_FAILED":
				return t("planning.launch.startFailed");
			case undefined:
				return t("planning.launch.lostAnswer");
			default:
				return apiErrorMessage(error);
		}
	};
}

/** Where a plan is being worked on, if it is. */
export function runningSession(idea: PlanningIdea): { sessionId: string; target: LaunchTarget } | undefined {
	const launch = idea.status === "running" ? idea.launches.at(-1) : undefined;
	return launch?.sessionId ? { sessionId: launch.sessionId, target: launch.target } : undefined;
}

export function useLaunchPlan(projectId: string) {
	const client = useQueryClient();
	// The same launch keeps its request id until the daemon answers, so trying
	// again after a cut finds what the first try did.
	const request = useRef<{ launch: string; id: string }>(undefined);
	return useMutation({
		mutationFn: async ({ ideaId, target }: { ideaId: string; target: LaunchTarget }) => {
			const launch = `${ideaId}:${target}`;
			if (request.current?.launch !== launch) request.current = { launch, id: crypto.randomUUID() };
			const { data, error } = await apiClient.POST("/api/v1/projects/{projectId}/planning/launch", {
				params: { path: { projectId } },
				body: { ideaIds: [ideaId], target, requestId: request.current.id },
			});
			if (error || !data) {
				const code = apiErrorCode(error);
				// A start still under way must be asked about with the same id.
				if (code && code !== "CLIENT_REQUEST_INCOMPLETE") request.current = undefined;
				throw error ?? new AoError("PLANNING_EMPTY_RESPONSE", "empty response");
			}
			request.current = undefined;
			return data;
		},
		onSuccess: () =>
			Promise.all([
				client.invalidateQueries({ queryKey: planningQueryRoot }),
				client.invalidateQueries({ queryKey: workspaceQueryKey }),
			]),
	});
}

async function postIssues(projectId: string, body: components["schemas"]["CreatePlanningIssuesRequest"]) {
	const { data, error } = await apiClient.POST("/api/v1/projects/{projectId}/planning/issues", {
		params: { path: { projectId } },
		body,
	});
	if (error || !data) throw error ?? new AoError("PLANNING_EMPTY_RESPONSE", "empty response");
	return data;
}

/** What creating a plan's issue would publish, and where. It changes nothing. */
export function issuePreviewQueryOptions(idea: PlanningIdea) {
	return queryOptions({
		queryKey: [...planningQueryRoot, "issue-preview", idea.id, idea.version],
		queryFn: () => postIssues(idea.projectId, { ideaIds: [idea.id], preview: true }),
		retry: false,
	});
}

export function usePlanningIssues(projectId: string) {
	const client = useQueryClient();
	return useMutation({
		mutationFn: (body: components["schemas"]["CreatePlanningIssuesRequest"]) => postIssues(projectId, body),
		onSettled: () => client.invalidateQueries({ queryKey: planningQueryRoot }),
	});
}

/**
 * Re-reads the ideas now and then while any of them has an open issue, which
 * makes the daemon look at it. Once for all of Planning.
 */
export function useIssueCheck(projectId: string) {
	useQuery({
		...planningIdeasQueryOptions(projectId),
		refetchInterval: (query) => (query.state.data?.some((idea) => idea.issue && !idea.issue.closedAt) ? ISSUE_CHECK_MS : false),
		notifyOnChangeProps: [],
	});
}
