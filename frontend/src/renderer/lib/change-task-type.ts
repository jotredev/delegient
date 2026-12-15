import type { QueryClient } from "@tanstack/react-query";
import { AoError } from "../../../../packages/shared/telemetry/ao-error";
import { workspaceQueryKeyForHost } from "../hooks/useWorkspaceQuery";
import { appI18n } from "../i18n";
import { useUiStore } from "../stores/ui-store";
import type { WorkspaceSession } from "../types/workspace";
import { apiErrorMessage } from "./api-client";
import { clientForSessionHost } from "./host-clients";
import type { TaskType } from "./task-type";

/**
 * Sets a worker's task type. The daemon renames the generated branch when it
 * can; when it cannot because the branch is already pushed, the person is told
 * it stayed. Meant to be called from a menu row, which unmounts on select, so
 * it reports through the global toast rather than component state.
 */
export async function changeTaskType(queryClient: QueryClient, session: Pick<WorkspaceSession, "id" | "hostId" | "branch">, taskType: TaskType): Promise<void> {
	const { showGlobalToast } = useUiStore.getState();
	try {
		const { data, error } = await clientForSessionHost(session.hostId).PATCH("/api/v1/sessions/{sessionId}/task-type", {
			params: { path: { sessionId: session.id } },
			body: { taskType },
		});
		if (error || !data) throw new AoError("TASK_TYPE_CHANGE_FAILED", apiErrorMessage(error));
		if (!data.branchRenamed && (data.session?.branch || session.branch)) showGlobalToast(appI18n.t("taskType.branchKept"));
	} catch (failure) {
		showGlobalToast(failure instanceof Error ? failure.message : String(failure), undefined, "error");
	} finally {
		void queryClient.invalidateQueries({ queryKey: workspaceQueryKeyForHost(session.hostId) });
	}
}
