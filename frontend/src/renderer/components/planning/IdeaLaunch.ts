import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { AoError } from "../../../../../packages/shared/telemetry/ao-error";
import type { components } from "../../../api/schema";
import { workspaceQueryKey } from "../../hooks/useWorkspaceQuery";
import { apiClient, apiErrorCode, apiErrorMessage } from "../../lib/api-client";
import { planningQueryRoot } from "../../lib/planning-query";
import { planningIdeasQueryOptions, type PlanningIdea } from "./usePlanning";

export type IssuesOutcome = components["schemas"]["CreatePlanningIssuesResponse"];

/** How often closed issues are asked about while the ideas are on screen. */
const ISSUE_CHECK_MS = 3 * 60_000;

/** A refused request carries the daemon's envelope; anything else lost the answer. */
export function useLaunchErrorText() {
	const { t } = useTranslation();
	return (error: unknown) => {
		switch (apiErrorCode(error)) {
			case "PLANNING_DIFFERENT_ISSUES":
				return t("planning.launch.differentIssues");
			case "PLANNING_PROMPT_TOO_LONG":
				return t("planning.launch.tooLong");
			case "PLANNING_NO_TRACKER":
				return t("planning.launch.noTracker");
			case undefined:
				return t("planning.launch.lostAnswer");
			default:
				return apiErrorMessage(error);
		}
	};
}

/** Where an idea is being worked on, if it is. */
export function runningSession(idea: PlanningIdea): string | undefined {
	return idea.status === "running" ? idea.launches.at(-1)?.orchestratorSessionId : undefined;
}

/** A repository and number repeat from one server to another; `host` is lowercase, with any port its scheme does not imply. */
function issueKey({ provider, repo, number, url }: NonNullable<PlanningIdea["issue"]>): string {
	return `${provider}/${URL.canParse(url) ? new URL(url).host : ""}/${repo}#${number}`;
}

export function hasDifferentIssues(ideas: PlanningIdea[]): boolean {
	return new Set(ideas.flatMap(({ issue }) => (issue ? [issueKey(issue)] : []))).size > 1;
}

export function useLaunchIdeas(projectId: string) {
	const client = useQueryClient();
	// The same ideas keep their request id until the daemon answers, so trying
	// again after a cut finds what the first try did.
	const request = useRef<{ ideas: string; id: string }>(undefined);
	return useMutation({
		mutationFn: async (ideaIds: string[]) => {
			const ideas = ideaIds.join(",");
			if (request.current?.ideas !== ideas) request.current = { ideas, id: crypto.randomUUID() };
			const { data, error } = await apiClient.POST("/api/v1/projects/{projectId}/planning/launch", {
				params: { path: { projectId } },
				body: { ideaIds, requestId: request.current.id },
			});
			if (error || !data) {
				const code = apiErrorCode(error);
				// A start still under way must be asked about with the same id.
				if (code && code !== "CLIENT_REQUEST_INCOMPLETE") request.current = undefined;
				throw error ?? new AoError("PLANNING_EMPTY_RESPONSE", "empty response");
			}
			request.current = undefined;
			return data.sessionId;
		},
		onSuccess: () =>
			Promise.all([
				client.invalidateQueries({ queryKey: planningQueryRoot }),
				client.invalidateQueries({ queryKey: workspaceQueryKey }),
			]),
	});
}

export function usePlanningIssues(projectId: string) {
	const client = useQueryClient();
	return useMutation({
		mutationFn: async (body: components["schemas"]["CreatePlanningIssuesRequest"]) => {
			const { data, error } = await apiClient.POST("/api/v1/projects/{projectId}/planning/issues", {
				params: { path: { projectId } },
				body,
			});
			if (error || !data) throw error ?? new AoError("PLANNING_EMPTY_RESPONSE", "empty response");
			return data;
		},
		onSettled: (_data, _error, body) => (body.preview ? undefined : client.invalidateQueries({ queryKey: planningQueryRoot })),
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
