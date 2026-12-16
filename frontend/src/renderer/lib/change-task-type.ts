import type { QueryClient } from "@tanstack/react-query";
import { AoError } from "../../../../packages/shared/telemetry/ao-error";
import { workspaceQueryKeyForHost } from "../hooks/useWorkspaceQuery";
import { appI18n } from "../i18n";
import { useUiStore } from "../stores/ui-store";
import type { WorkspaceSession } from "../types/workspace";
import { clientForSessionHost } from "./host-clients";
import type { TaskType } from "./task-type";

/**
 * Sets a worker's task type. The daemon renames the generated branch when it
 * can; when it cannot because the branch is already pushed (branchKept is
 * "pushed"), the person is told it stayed. Meant to be called from a menu row, which unmounts on select, so
 * it reports through the global toast rather than component state.
 */
export async function changeTaskType(queryClient: QueryClient, session: Pick<WorkspaceSession, "id" | "hostId">, taskType: TaskType): Promise<void> {
	const { showGlobalToast } = useUiStore.getState();
	try {
		const { data, error } = await clientForSessionHost(session.hostId).PATCH("/api/v1/sessions/{sessionId}/task-type", {
			params: { path: { sessionId: session.id } },
			body: { taskType },
		});
		if (error || !data) throw new AoError("TASK_TYPE_CHANGE_FAILED", appI18n.t("taskType.changeFailed"));
		// Only a pushed branch is worth saying: the other reasons (a branch the
		// person chose, the same type, naming still running) need no word.
		if (data.branchKept === "pushed") showGlobalToast(appI18n.t("taskType.branchKept"));
	} catch {
		showGlobalToast(appI18n.t("taskType.changeFailed"), undefined, "error");
	} finally {
		void queryClient.invalidateQueries({ queryKey: workspaceQueryKeyForHost(session.hostId) });
	}
}
