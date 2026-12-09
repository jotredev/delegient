import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { first, prs } = vi.hoisted(() => ({ first: vi.fn(), prs: vi.fn() }));
vi.mock("../lib/workflow-panel-queries", () => ({
	fetchFirstRequest: first,
	fetchWorkerPrs: prs,
	workflowPanelKeys: {
		firstRequest: (id: string) => ["fr", id],
		scm: (id: string) => ["scm", id],
	},
}));

import { useWorkerFirstRequest, useWorkerPrs } from "./useWorkflowPanelData";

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
});
