import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { appI18n } from "../i18n";
import { apiClient, apiErrorCode } from "../lib/api-client";
import { apiErrorException } from "../lib/api-error-exception";
import { clientForHost } from "../lib/host-clients";
import type { QueuedSpawn } from "../lib/spawn-response";
import { useUiStore } from "../stores/ui-store";

/** A project's workers holding a place, its limit (null when unlimited), and the tasks waiting in its queue, oldest first. */
export type WorkerQueue = { active: number; limit: number | null; entries: QueuedSpawn[] };

export const workerQueueQueryKey = (projectId: string, hostId?: string) => ["worker-queue", hostId ?? "local", projectId] as const;

function clientFor(hostId?: string) {
	return hostId ? clientForHost(hostId) : apiClient;
}

/** Reads the project's worker queue; an answer without the queue's shape reads as an empty one. */
export async function fetchWorkerQueue(projectId: string, hostId?: string): Promise<WorkerQueue> {
	const result = await clientFor(hostId).GET("/api/v1/projects/{id}/worker-queue", { params: { path: { id: projectId } } });
	if (result?.error) throw apiErrorException(result.error);
	const data = result?.data as Partial<WorkerQueue> | undefined;
	return {
		active: typeof data?.active === "number" ? data.active : 0,
		limit: typeof data?.limit === "number" ? data.limit : null,
		entries: Array.isArray(data?.entries) ? data.entries : [],
	};
}

/** The project's worker queue, refreshed every 5 seconds while shown. */
export function useWorkerQueue(projectId: string | undefined, hostId?: string) {
	return useQuery({
		queryKey: workerQueueQueryKey(projectId ?? "", hostId),
		queryFn: () => fetchWorkerQueue(projectId ?? "", hostId),
		enabled: Boolean(projectId),
		refetchInterval: 5_000,
	});
}

/** Removes a task from the project's queue as the user; the orchestrator that asked for it is told. */
export function useRemoveQueuedSpawn(projectId: string | undefined, hostId?: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: async (entryId: number) => {
			const result = await clientFor(hostId).DELETE("/api/v1/projects/{id}/worker-queue/{entryId}", { params: { path: { id: projectId ?? "", entryId } } });
			if (!result?.error) return;
			if (apiErrorCode(result.error) === "WORKER_QUEUE_ENTRY_STARTING") {
				useUiStore.getState().showGlobalToast(appI18n.t("board.waiting.alreadyStarting"), undefined, "error");
			}
			throw apiErrorException(result.error);
		},
		onSettled: () => queryClient.invalidateQueries({ queryKey: workerQueueQueryKey(projectId ?? "", hostId) }),
	});
}
