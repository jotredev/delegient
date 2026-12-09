import { useQuery } from "@tanstack/react-query";
import type { components } from "../../api/schema";
import { AoError } from "../../../../packages/shared/telemetry/ao-error";
import { apiClient } from "../lib/api-client";
import { apiErrorException } from "../lib/api-error-exception";
import type { AgentSpec, WorkflowAgentDefaults } from "../lib/workflow-agent";

type Project = components["schemas"]["Project"];

/** Same key the project settings form uses, so the two share one cached project. */
const projectQueryKey = (id: string) => ["project", id] as const;

const NONE: WorkflowAgentDefaults = {};

function specs(project: Project | undefined): WorkflowAgentDefaults {
	const config = project?.config;
	if (!config) return NONE;
	const spec = (agent: string | undefined, model: string | undefined, effort: string | undefined): AgentSpec | undefined =>
		agent ? { agent, model: model ?? config.agentConfig?.model ?? "", effort: effort ?? config.agentConfig?.effort ?? "" } : undefined;
	const reviewer = config.reviewers?.[0];
	return {
		worker: spec(config.worker?.agent, config.worker?.agentConfig?.model, config.worker?.agentConfig?.effort),
		orchestrator: spec(config.orchestrator?.agent, config.orchestrator?.agentConfig?.model, config.orchestrator?.agentConfig?.effort),
		reviewer: spec(reviewer?.harness, reviewer?.agentConfig?.model, reviewer?.agentConfig?.effort),
	};
}

/**
 * What the project is configured to run for its workers, reviewer and orchestrator (the values
 * the Agents settings show). A workflow card shows these before its node reports its own.
 */
export function useWorkflowAgentDefaults(projectId: string | undefined): WorkflowAgentDefaults {
	const query = useQuery({
		queryKey: projectQueryKey(projectId ?? ""),
		enabled: !!projectId,
		staleTime: 60_000,
		retry: false,
		queryFn: async () => {
			const { data, error } = await apiClient.GET("/api/v1/projects/{id}", { params: { path: { id: projectId as string } } });
			if (error) throw apiErrorException(error);
			if (data?.status !== "ok") throw new AoError("WORKFLOW_PROJECT_UNAVAILABLE", "The project configuration is unavailable");
			return data.project as Project;
		},
	});
	return specs(query.data);
}
