import { AoError } from "../../../../packages/shared/telemetry/ao-error";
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
import type { AgentToolCapabilities } from "./agent-tool-support";
import { IS_DEV } from "./is-dev";
import type { ChangesData, ChangesSelection, DeliveredPrompt, PrRemoteFile, SessionServer, ToolCall, WorkflowSegment } from "./workflow-panel-model";

export type WorkerPr = components["schemas"]["SessionPRSummary"];
export type FirstRequest = { text: string; at: string };

/** Query keys of every panel read; they all carry the session id so a node never shows another's data. */
export const workflowPanelKeys = {
	firstRequest: (sessionId: string) => ["workflow-panel", "first-request", sessionId] as const,
	scm: (sessionId: string) => ["workflow-panel", "scm", sessionId] as const,
	changes: (sessionId: string) => ["workflow-panel", "changes", sessionId] as const,
	prompts: (sessionId: string) => ["workflow-panel", "prompts", sessionId] as const,
	toolCalls: (sessionId: string, kind: string) => ["workflow-panel", "tool-calls", sessionId, kind] as const,
	servers: (sessionId: string) => ["workflow-panel", "servers", sessionId] as const,
	skills: (sessionId: string) => ["workflow-panel", "skills", sessionId] as const,
	mcpUsage: (sessionId: string) => ["workflow-panel", "mcp-usage", sessionId] as const,
	events: (sessionId: string) => ["workflow-panel", "events", sessionId] as const,
	time: (planId: string) => ["workflow-panel", "time", planId] as const,
	nodeTime: (planId: string, nodeId: string) => ["workflow-panel", "time", planId, nodeId, "node"] as const,
	planTime: (planId: string) => ["workflow-panel", "time", planId, "plan"] as const,
	sessionView: (sessionId: string) => ["workflow-panel", "session-view", sessionId] as const,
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

// ---- Instrucciones, Actividad and Historial ----------------------------------------------

/** What Delegient delivered to a session's agent, with who caused each message. */
export async function fetchDeliveredPrompts(sessionId: string): Promise<DeliveredPrompt[]> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoDeliveredPrompts(demo.scenario, sessionId, Date.now());
	const response = await apiClient.GET("/api/v1/sessions/{sessionId}/delivered-prompts", { params: { path: { sessionId } } });
	if (response.error) throw apiErrorException(response.error);
	return response.data?.prompts ?? [];
}

export type ToolCallKind = "command" | "skill" | "mcp";
export const TOOL_CALLS_PAGE = 50;

/** One page of a session's tool calls of one kind, newest first; `before` is the oldest `startedAt` of the previous page. */
export async function fetchToolCalls(sessionId: string, kind: ToolCallKind, before?: string, limit = TOOL_CALLS_PAGE): Promise<ToolCall[]> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoToolCalls(demo.scenario, sessionId, Date.now(), kind, before, limit);
	const response = await apiClient.GET("/api/v1/sessions/{sessionId}/tool-calls", {
		params: { path: { sessionId }, query: { kind, limit, ...(before ? { before } : {}) } },
	});
	if (response.error) throw apiErrorException(response.error);
	return response.data?.toolCalls ?? [];
}

/** The servers the agent started. */
export async function fetchSessionServers(sessionId: string): Promise<SessionServer[]> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoServers(demo.scenario, sessionId, Date.now());
	const response = await apiClient.GET("/api/v1/sessions/{sessionId}/servers", { params: { path: { sessionId } } });
	if (response.error) throw apiErrorException(response.error);
	return response.data?.servers ?? [];
}

export type SessionSkill = components["schemas"]["ConversationSkillResponse"];

/** The skills a session can load, with their descriptions. */
export async function fetchSessionSkills(sessionId: string): Promise<SessionSkill[]> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoSkills();
	const response = await apiClient.GET("/api/v1/sessions/{sessionId}/conversation/skills", { params: { path: { sessionId } } });
	if (response.error) throw apiErrorException(response.error);
	return response.data?.skills ?? [];
}

export type McpUsage = components["schemas"]["MCPServerUsageResponse"];

/** Approximate tokens and cost each MCP server put into the context, busiest first; empty when none was recorded. */
export async function fetchSessionMcpUsage(sessionId: string): Promise<McpUsage[]> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoMcpUsage(demo.scenario, sessionId);
	const response = await apiClient.GET("/api/v1/sessions/{sessionId}/mcp-usage", { params: { path: { sessionId } } });
	if (response.error) throw apiErrorException(response.error);
	return response.data?.mcpUsage ?? [];
}

export type SessionEvents = components["schemas"]["ListSessionEventsResponse"];
export const SESSION_EVENTS_LIMIT = 500;

/** The session's merged timeline (newest first) and the file it is editing right now. */
export async function fetchSessionEvents(sessionId: string): Promise<SessionEvents> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoEvents(demo.scenario, sessionId, Date.now());
	const response = await apiClient.GET("/api/v1/sessions/{sessionId}/events", {
		params: { path: { sessionId }, query: { limit: SESSION_EVENTS_LIMIT } },
	});
	if (response.error) throw apiErrorException(response.error);
	return response.data ?? { currentFile: null, events: [], serverNow: new Date().toISOString() };
}

export type WorkflowNodeTime = components["schemas"]["WorkflowNodeTime"];
/** One node's segments and the daemon's own totals for it, as of `serverNow`. */
export type NodeTime = { segments: WorkflowSegment[]; perNode: WorkflowNodeTime | null; serverNow: string };

/** One node's time: its segments plus what the daemon summed from them (stopped time already left out). */
export async function fetchWorkflowNodeTime(planId: string, nodeId: string): Promise<NodeTime> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoNodeTime(demo.scenario, nodeId, Date.now());
	const response = await apiClient.GET("/api/v1/workflow-plans/{planId}/time", { params: { path: { planId } } });
	if (response.error) throw apiErrorException(response.error);
	return {
		perNode: response.data?.perNode.find((entry) => entry.nodeId === nodeId) ?? null,
		segments: (response.data?.segments ?? []).filter((segment) => segment.nodeId === nodeId),
		serverNow: response.data?.serverNow ?? new Date().toISOString(),
	};
}

export type PlanTime = components["schemas"]["WorkflowTimeResponse"];

/** The whole plan's time: every node's segments, the daemon's per-node sums and its totals (stopped time already left out). */
export async function fetchWorkflowPlanTime(planId: string): Promise<PlanTime> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoPlanTime(demo.scenario, Date.now());
	const response = await apiClient.GET("/api/v1/workflow-plans/{planId}/time", { params: { path: { planId } } });
	if (response.error) throw apiErrorException(response.error);
	if (!response.data) throw new AoError("WORKFLOW_TIME_UNAVAILABLE", "workflow time unavailable");
	return response.data;
}

/** What an agent session runs on, as the daemon reports it: empty strings for whatever it does not know. */
export type SessionView = { harness: string; model: string; effort: string };

export async function fetchSessionView(sessionId: string): Promise<SessionView | null> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoSessionView(demo.scenario, sessionId);
	const response = await apiClient.GET("/api/v1/sessions/{sessionId}", { params: { path: { sessionId } } });
	if (response.error) throw apiErrorException(response.error);
	const session = response.data?.session;
	return session ? { effort: session.effort ?? "", harness: session.harness ?? session.roleAgent ?? "", model: session.model ?? "" } : null;
}

/** The plan's time segments. */
export async function fetchWorkflowSegments(planId: string, nodeId: string): Promise<WorkflowSegment[]> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoSegments(demo.scenario, nodeId, Date.now());
	const response = await apiClient.GET("/api/v1/workflow-plans/{planId}/time", { params: { path: { planId } } });
	if (response.error) throw apiErrorException(response.error);
	return (response.data?.segments ?? []).filter((segment) => segment.nodeId === nodeId);
}

// ---- What each agent reports about its tools ------------------------------------------------

/** What every agent reports about its tool calls (one read for the whole app; the list is static per daemon build). */
export async function fetchAgentToolCapabilities(): Promise<AgentToolCapabilities[]> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoToolCapabilities();
	const response = await apiClient.GET("/api/v1/agents/tool-capabilities");
	// The route declares no error body; a daemon without it (or a failed read) leaves the panels as they were.
	if (!response.data) throw new AoError("TOOL_CAPABILITIES_UNAVAILABLE", "agent tool capabilities unavailable");
	return response.data.agents;
}

/** How a session runs, `chat` or `tui`: the source of its tool data depends on it. `undefined` when the daemon does not say. */
export async function fetchSessionMode(sessionId: string): Promise<"chat" | "tui" | undefined> {
	const demo = await demoPanels();
	if (demo) return demo.panels.demoSessionMode(demo.scenario, sessionId);
	const response = await apiClient.GET("/api/v1/sessions/{sessionId}", { params: { path: { sessionId } } });
	if (response.error) throw apiErrorException(response.error);
	return response.data?.session.mode;
}
