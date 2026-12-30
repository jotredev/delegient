import { useQuery } from "@tanstack/react-query";
import { useWorkspaceQuery, toWorkspaceSession } from "../../hooks/useWorkspaceQuery";
import { apiClient } from "../../lib/api-client";
import { apiErrorException } from "../../lib/api-error-exception";

/**
 * A planning chat's session, read on its own. It is not one of the project's
 * sessions, so it must never join the lists the sidebar and Board draw.
 */
export function usePlanningSession(projectId: string, sessionId: string) {
	const projectName = useWorkspaceQuery().data?.find((workspace) => workspace.id === projectId)?.name ?? "";
	return useQuery({
		queryKey: ["session", sessionId],
		queryFn: async () => {
			const { data, error } = await apiClient.GET("/api/v1/sessions/{sessionId}", { params: { path: { sessionId } } });
			if (error) throw apiErrorException(error);
			const session = data?.session;
			if (session?.kind !== "planner" || session.projectId !== projectId) return null;
			return toWorkspaceSession(session, { id: projectId, name: projectName });
		},
	});
}
