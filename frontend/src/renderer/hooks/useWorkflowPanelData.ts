import { useQuery } from "@tanstack/react-query";
import { fetchFirstRequest, fetchWorkerPrs, workflowPanelKeys } from "../lib/workflow-panel-queries";

/**
 * Lazy reads of the detail panels. Every hook takes `enabled` (the tab is visible) so a tab nobody
 * looks at issues no request, and every key carries the session id so a node never shows another's data.
 */
export function useWorkerFirstRequest(sessionId: string | null, enabled: boolean) {
	return useQuery({
		queryKey: workflowPanelKeys.firstRequest(sessionId ?? ""),
		queryFn: () => fetchFirstRequest(sessionId as string),
		enabled: enabled && !!sessionId,
		retry: false,
		refetchOnWindowFocus: false,
	});
}

export function useWorkerPrs(sessionId: string | null, enabled: boolean) {
	return useQuery({
		queryKey: workflowPanelKeys.scm(sessionId ?? ""),
		queryFn: () => fetchWorkerPrs(sessionId as string),
		enabled: enabled && !!sessionId,
		retry: 1,
		refetchOnWindowFocus: false,
	});
}
