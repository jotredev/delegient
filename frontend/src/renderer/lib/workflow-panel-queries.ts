import type { components } from "../../api/schema";
import { fetchSessionScmSummary } from "../hooks/useSessionScmSummary";
import { apiClient } from "./api-client";
import { apiErrorException } from "./api-error-exception";
import { IS_DEV } from "./is-dev";

export type WorkerPr = components["schemas"]["SessionPRSummary"];
export type FirstRequest = { text: string; at: string };

/** Query keys of every panel read; they all carry the session id so a node never shows another's data. */
export const workflowPanelKeys = {
	firstRequest: (sessionId: string) => ["workflow-panel", "first-request", sessionId] as const,
	scm: (sessionId: string) => ["workflow-panel", "scm", sessionId] as const,
};

/**
 * The ONLY place panels reach the DEV demo fixture. The literal `import.meta.env.DEV` is what Vite
 * folds to `false` in production, so the branch and the fixture chunk disappear (a re-exported
 * constant such as IS_DEV alone is not folded).
 */
async function demoPanels() {
	if (import.meta.env.DEV && IS_DEV) {
		const fixture = await import("../dev/workflow-demo-fixture");
		const scenario = fixture.workflowDemoScenario();
		if (scenario) return { scenario, panels: await import("../dev/workflow-demo-panels") };
	}
	return null;
}

/** The first message a session's conversation received (history is newest first, so the last turn). */
export async function fetchFirstRequest(sessionId: string): Promise<FirstRequest | null> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoFirstRequest(demo.scenario, sessionId, Date.now());
	const head = await apiClient.GET("/api/v1/sessions/{sessionId}/history", {
		params: { path: { sessionId }, query: { limit: 1 } },
	});
	if (head.error) throw apiErrorException(head.error);
	const total = head.data?.total ?? 0;
	if (total === 0) return null;
	const oldest =
		total === 1
			? head.data?.turns[0]
			: (
					await apiClient.GET("/api/v1/sessions/{sessionId}/history", {
						params: { path: { sessionId }, query: { limit: 1, offset: total - 1 } },
					})
				).data?.turns[0];
	return oldest?.userRequest ? { text: oldest.userRequest, at: oldest.at } : null;
}

/** The pull requests a worker session opened, with their CI checks. */
export async function fetchWorkerPrs(sessionId: string): Promise<WorkerPr[]> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoWorkerPrs(demo.scenario, sessionId, Date.now());
	return (await fetchSessionScmSummary(sessionId)).prs;
}
