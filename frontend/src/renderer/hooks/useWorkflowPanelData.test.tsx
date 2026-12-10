import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { first, prs, prompts, calls, events, segments } = vi.hoisted(() => ({ first: vi.fn(), prs: vi.fn(), prompts: vi.fn(), calls: vi.fn(), events: vi.fn(), segments: vi.fn() }));
vi.mock("../lib/workflow-panel-queries", () => ({
	TOOL_CALLS_PAGE: 3,
	fetchFirstRequest: first,
	fetchWorkerPrs: prs,
	fetchDeliveredPrompts: prompts,
	fetchToolCalls: calls,
	fetchSessionEvents: events,
	fetchWorkflowSegments: segments,
	workflowPanelKeys: {
		firstRequest: (id: string) => ["fr", id],
		scm: (id: string) => ["scm", id],
		prompts: (id: string) => ["pr", id],
		toolCalls: (id: string, kind: string) => ["tc", id, kind],
		events: (id: string) => ["ev", id],
		time: (id: string) => ["tm", id],
	},
}));

import { useWorkerCommands, useWorkerEvents, useWorkerFirstRequest, useWorkerPrompts, useWorkerPrs, useWorkerSegments, useWorkerToolCalls } from "./useWorkflowPanelData";

const wrapper = ({ children }: { children: ReactNode }) => (
	<QueryClientProvider client={new QueryClient()}>{children}</QueryClientProvider>
);

beforeEach(() => {
	first.mockReset().mockResolvedValue({ text: "brief", at: "t" });
	prs.mockReset().mockResolvedValue([]);
});

describe("workflow panel data hooks", () => {
	it("issue no request while the tab is hidden or the node has no session", async () => {
		renderHook(() => useWorkerFirstRequest("worker-1", false), { wrapper });
		renderHook(() => useWorkerPrs(null, true), { wrapper });
		await new Promise((resolve) => setTimeout(resolve, 20));
		expect(first).not.toHaveBeenCalled();
		expect(prs).not.toHaveBeenCalled();
	});

	it("reads once the tab is visible", async () => {
		const { result } = renderHook(() => useWorkerFirstRequest("worker-1", true), { wrapper });
		await waitFor(() => expect(result.current.data).toEqual({ text: "brief", at: "t" }));
		expect(first).toHaveBeenCalledWith("worker-1");
	});

	it("issues no request for the new tabs while hidden or without a session", async () => {
		renderHook(() => useWorkerPrompts("worker-1", false), { wrapper });
		renderHook(() => useWorkerToolCalls("worker-1", "skill", false), { wrapper });
		renderHook(() => useWorkerCommands(null, true), { wrapper });
		renderHook(() => useWorkerEvents("worker-1", false), { wrapper });
		renderHook(() => useWorkerSegments(undefined, "node-1", true), { wrapper });
		await new Promise((resolve) => setTimeout(resolve, 20));
		for (const fetcher of [prompts, calls, events, segments]) expect(fetcher).not.toHaveBeenCalled();
	});

	it("pages commands with the oldest start of a full page, and stops at a short one", async () => {
		const call = (id: string, startedAt: string) => ({ id, startedAt });
		calls.mockReset()
			.mockResolvedValueOnce([call("c", "2026-12-09T12:03:00Z"), call("b", "2026-12-09T12:02:00Z"), call("a", "2026-12-09T12:01:00Z")])
			.mockResolvedValueOnce([call("z", "2026-12-09T12:00:00Z")]);
		const { result } = renderHook(() => useWorkerCommands("worker-1", true), { wrapper });
		await waitFor(() => expect(result.current.data?.pages).toHaveLength(1));
		expect(result.current.hasNextPage).toBe(true);
		await result.current.fetchNextPage();
		await waitFor(() => expect(result.current.data?.pages).toHaveLength(2));
		expect(calls).toHaveBeenNthCalledWith(1, "worker-1", "command", undefined);
		expect(calls).toHaveBeenNthCalledWith(2, "worker-1", "command", "2026-12-09T12:01:00Z");
		expect(result.current.hasNextPage).toBe(false);
	});
});
