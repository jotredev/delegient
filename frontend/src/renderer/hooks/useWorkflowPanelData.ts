import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { agentLabel } from "@aoagents/product-ui";
import { AGENT_TOOL_CAPABILITIES_KEY, sessionModeKey, toolSupportFor, UNKNOWN_TOOL_SUPPORT, type AgentToolSupport } from "../lib/agent-tool-support";
import type { ChangesSelection } from "../lib/workflow-panel-model";
import {
	TOOL_CALLS_PAGE,
	fetchAgentToolCapabilities,
	fetchSessionMode,
	fetchDeliveredPrompts,
	fetchFirstRequest,
	fetchSessionEvents,
	fetchSessionMcpUsage,
	fetchSessionServers,
	fetchSessionSkills,
	fetchToolCalls,
	fetchWorkerChanges,
	fetchWorkerFileDiff,
	fetchWorkerPrFiles,
	fetchWorkerPrs,
	fetchSessionView,
	fetchWorkflowNodeTime,
	fetchWorkflowPlanTime,
	fetchWorkflowSegments,
	workflowPanelKeys,
	type ToolCallKind,
} from "../lib/workflow-panel-queries";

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

/** A worker's commits and file manifest; `data: null` once the worktree is gone. */
export function useWorkerChanges(sessionId: string | null, enabled: boolean) {
	return useQuery({
		queryKey: workflowPanelKeys.changes(sessionId ?? ""),
		queryFn: () => fetchWorkerChanges(sessionId as string),
		enabled: enabled && !!sessionId,
		retry: false,
		refetchOnWindowFocus: false,
	});
}

/** The files and patches of a pull request as GitHub reports them, for a worker whose worktree is gone. */
export function useWorkerPrFiles(sessionId: string | null, pr: { number: number; url: string } | null, enabled: boolean) {
	return useQuery({
		queryKey: workflowPanelKeys.prFiles(sessionId ?? "", pr?.number ?? 0),
		queryFn: () => fetchWorkerPrFiles(sessionId as string, (pr as { number: number }).number, (pr as { url: string }).url),
		enabled: enabled && !!sessionId && !!pr,
		retry: false,
		refetchOnWindowFocus: false,
		staleTime: 60_000,
	});
}

/** The patch of the one file being looked at; it refetches only when the file or the selection changes. */
export function useWorkerFileDiff({ sessionId, selection, path, enabled }: { sessionId: string | null; selection: ChangesSelection; path: string | null; enabled: boolean }) {
	return useQuery({
		queryKey: workflowPanelKeys.fileDiff(sessionId ?? "", selection, path ?? ""),
		queryFn: () => fetchWorkerFileDiff(sessionId as string, selection, path as string),
		enabled: enabled && !!sessionId && !!path,
		retry: false,
		refetchOnWindowFocus: false,
		staleTime: 30_000,
	});
}

const lazy = { retry: false, refetchOnWindowFocus: false } as const;

/** What was delivered to the worker's agent: the standing rules, the task and every correction. */
export function useWorkerPrompts(sessionId: string | null, enabled: boolean) {
	return useQuery({ queryKey: workflowPanelKeys.prompts(sessionId ?? ""), queryFn: () => fetchDeliveredPrompts(sessionId as string), enabled: enabled && !!sessionId, ...lazy });
}

/** Skill or MCP calls of a session in one read (a page of 200, newest first). */
export function useWorkerToolCalls(sessionId: string | null, kind: "skill" | "mcp", enabled: boolean) {
	return useQuery({ queryKey: workflowPanelKeys.toolCalls(sessionId ?? "", kind), queryFn: () => fetchToolCalls(sessionId as string, kind, undefined, 200), enabled: enabled && !!sessionId, ...lazy });
}

/**
 * The commands a session ran, newest first, a page at a time; the oldest `startedAt` of a full page is the next cursor.
 * `refetchInterval` keeps a running command honest while the agent works.
 */
export function useWorkerCommands(sessionId: string | null, enabled: boolean, refetchInterval: number | false = false) {
	const kind: ToolCallKind = "command";
	return useInfiniteQuery({
		queryKey: workflowPanelKeys.toolCalls(sessionId ?? "", kind),
		queryFn: ({ pageParam }) => fetchToolCalls(sessionId as string, kind, pageParam),
		initialPageParam: undefined as string | undefined,
		getNextPageParam: (page) => (page.length >= TOOL_CALLS_PAGE ? page[page.length - 1]?.startedAt : undefined),
		enabled: enabled && !!sessionId,
		refetchInterval,
		...lazy,
	});
}

export function useWorkerServers(sessionId: string | null, enabled: boolean) {
	return useQuery({ queryKey: workflowPanelKeys.servers(sessionId ?? ""), queryFn: () => fetchSessionServers(sessionId as string), enabled: enabled && !!sessionId, ...lazy });
}

export function useSessionSkills(sessionId: string | null, enabled: boolean) {
	return useQuery({ queryKey: workflowPanelKeys.skills(sessionId ?? ""), queryFn: () => fetchSessionSkills(sessionId as string), enabled: enabled && !!sessionId, ...lazy });
}

/** Approximate per-MCP token use and cost; a failure only hides the numbers, never the MCP rows. */
export function useSessionMcpUsage(sessionId: string | null, enabled: boolean) {
	return useQuery({ queryKey: workflowPanelKeys.mcpUsage(sessionId ?? ""), queryFn: () => fetchSessionMcpUsage(sessionId as string), enabled: enabled && !!sessionId, ...lazy });
}

/** The session's merged timeline; `refetchInterval` keeps «Ahora mismo» fresh while the agent works. */
export function useWorkerEvents(sessionId: string | null, enabled: boolean, refetchInterval: number | false = false) {
	return useQuery({ queryKey: workflowPanelKeys.events(sessionId ?? ""), queryFn: () => fetchSessionEvents(sessionId as string), enabled: enabled && !!sessionId, refetchInterval, ...lazy });
}

/** The time segments of one node of the plan. */
export function useWorkerSegments(planId: string | undefined, nodeId: string, enabled: boolean) {
	return useQuery({ queryKey: [...workflowPanelKeys.time(planId ?? ""), nodeId], queryFn: () => fetchWorkflowSegments(planId as string, nodeId), enabled: enabled && !!planId, ...lazy });
}

/** How often a running node's totals are read again, so the base of its live clocks never drifts far from the daemon's. */
const NODE_TIME_REFRESH_MS = 15_000;

/** One node's segments and the daemon's totals for it. Refetches while a segment is open. */
export function useWorkerTime(planId: string | undefined, nodeId: string, enabled: boolean) {
	return useQuery({
		queryKey: workflowPanelKeys.nodeTime(planId ?? "", nodeId),
		queryFn: () => fetchWorkflowNodeTime(planId as string, nodeId),
		enabled: enabled && !!planId,
		refetchInterval: (query) => (query.state.data?.segments.some((segment) => segment.endedAt === null) ? NODE_TIME_REFRESH_MS : false),
		...lazy,
	});
}

/** The whole plan's time: every node's segments and the daemon's sums. Refetches while any segment is open. */
export function useWorkflowPlanTime(planId: string | undefined, enabled: boolean) {
	return useQuery({
		queryKey: workflowPanelKeys.planTime(planId ?? ""),
		queryFn: () => fetchWorkflowPlanTime(planId as string),
		enabled: enabled && !!planId,
		refetchInterval: (query) => (query.state.data?.segments.some((segment) => segment.endedAt === null) ? NODE_TIME_REFRESH_MS : false),
		...lazy,
	});
}

/** What a session runs on (agent, model, reasoning): the orchestrator's line in the issue panel. */
export function useSessionView(sessionId: string | null, enabled = true) {
	return useQuery({ queryKey: workflowPanelKeys.sessionView(sessionId ?? ""), queryFn: () => fetchSessionView(sessionId as string), enabled: enabled && !!sessionId, staleTime: 60_000, ...lazy });
}

/** What every agent reports about its tools. One app-wide read: it never changes while the daemon runs, and a failure leaves the panels as they were. */
export function useAgentToolCapabilities() {
	return useQuery({ queryKey: AGENT_TOOL_CAPABILITIES_KEY, queryFn: () => fetchAgentToolCapabilities(), staleTime: Number.POSITIVE_INFINITY, gcTime: Number.POSITIVE_INFINITY, ...lazy });
}

/**
 * Which tool data a worker's agent reports, for the mode its session runs in. While the capabilities load, when the
 * read fails or when the daemon does not list the agent, everything counts as reported so no tab claims a gap it cannot prove.
 */
export function useWorkerToolSupport(agent: string, sessionId: string | null): { support: AgentToolSupport; agentName: string } {
	const capabilities = useAgentToolCapabilities();
	const mode = useQuery({ queryKey: sessionModeKey(sessionId ?? ""), queryFn: () => fetchSessionMode(sessionId as string), enabled: !!sessionId && !!agent, staleTime: 300_000, ...lazy });
	const entry = agent ? capabilities.data?.find((candidate) => candidate.agent === agent) : undefined;
	const support = useMemo(() => (entry ? toolSupportFor(entry, mode.data) : UNKNOWN_TOOL_SUPPORT), [entry, mode.data]);
	return { support, agentName: agent ? agentLabel(agent) : "" };
}
