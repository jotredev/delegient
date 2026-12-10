import type { components } from "../../api/schema";
import { fetchSessionScmSummary } from "../hooks/useSessionScmSummary";
import {
	isMissingWorkspaceError,
	isWorkspaceNotFoundError,
	sessionWorkspaceDiffsQueryOptions,
	sessionWorkspaceFilesQueryOptions,
	sessionWorkspaceHistoryQueryOptions,
} from "../hooks/useSessionWorkspaceFiles";
import { apiClient } from "./api-client";
import { apiErrorException } from "./api-error-exception";
import { IS_DEV } from "./is-dev";
import type { ChangesData, ChangesSelection, PrRemoteFile } from "./workflow-panel-model";

export type WorkerPr = components["schemas"]["SessionPRSummary"];
export type FirstRequest = { text: string; at: string };

/** Query keys of every panel read; they all carry the session id so a node never shows another's data. */
export const workflowPanelKeys = {
	firstRequest: (sessionId: string) => ["workflow-panel", "first-request", sessionId] as const,
	scm: (sessionId: string) => ["workflow-panel", "scm", sessionId] as const,
	changes: (sessionId: string) => ["workflow-panel", "changes", sessionId] as const,
	prFiles: (sessionId: string, prNumber: number) => ["workflow-panel", "pr-files", sessionId, prNumber] as const,
	fileDiff: (sessionId: string, selection: ChangesSelection, path: string) =>
		["workflow-panel", "file-diff", sessionId, selection.kind === "commit" ? selection.sha : selection.kind, path] as const,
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

/** A worker's commits and file manifest. `data` is null when its worktree is gone (the tab says so). */
export async function fetchWorkerChanges(sessionId: string): Promise<{ data: ChangesData | null; demo: boolean }> {
	const demo = await demoPanels();
	if (demo) return { data: demo.panels.demoWorkspaceGone(demo.scenario, sessionId) ? null : demo.panels.demoChanges(demo.scenario, sessionId, Date.now()), demo: true };
	try {
		const [history, manifest] = await Promise.all([
			sessionWorkspaceHistoryQueryOptions(sessionId).queryFn(),
			sessionWorkspaceFilesQueryOptions(sessionId).queryFn(),
		]);
		return { data: { history, manifest }, demo: false };
	} catch (error) {
		// A removed worktree answers SESSION_WORKSPACE_NOT_FOUND; a missing project folder PROJECT_FOLDER_MISSING.
		if (isMissingWorkspaceError(error) || isWorkspaceNotFoundError(error)) return { data: null, demo: false };
		throw error;
	}
}

export type PrFiles = { files: PrRemoteFile[]; truncated: boolean };

/** A pull request's files and patches as GitHub reports them: no worktree needed, so it works for a finished worker. */
export async function fetchWorkerPrFiles(sessionId: string, prNumber: number, prUrl: string): Promise<PrFiles> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoPrFiles(demo.scenario, sessionId);
	const response = await apiClient.GET("/api/v1/sessions/{sessionId}/pr/{prNumber}/remote-files", {
		params: { path: { sessionId, prNumber }, query: { sourceUrl: prUrl } },
	});
	if (response.error) throw apiErrorException(response.error);
	return { files: response.data?.files ?? [], truncated: response.data?.truncated ?? false };
}

export type FileDiff = { patch: string; deferred: string | null; error: string | null };

/** The patch of exactly ONE file for the chosen selection; never a batch. */
export async function fetchWorkerFileDiff(sessionId: string, selection: ChangesSelection, path: string): Promise<FileDiff> {
	const demo = await demoPanels();
	if (demo) {
		const diff = demo.panels.demoFileDiff(demo.scenario, sessionId, path);
		return { ...diff, error: null };
	}
	const scope = selection.kind === "all" ? "combined" : selection.kind === "uncommitted" ? "uncommitted" : "committed";
	const response = await sessionWorkspaceDiffsQueryOptions({
		paths: [path],
		scope,
		sessionId,
		...(selection.kind === "commit" ? { commitShas: [selection.sha] } : {}),
	}).queryFn();
	const group = response.groups[0];
	return { patch: group?.patch ?? "", deferred: group?.deferred[0]?.reason ?? null, error: group?.errors[0]?.message ?? null };
}
