import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { getMock } = vi.hoisted(() => ({ getMock: vi.fn() }));
vi.mock("../lib/api-client", () => ({ apiClient: { GET: getMock } }));

import { useWorkflowAgentDefaults } from "./useWorkflowAgentDefaults";

const wrapper = ({ children }: { children: ReactNode }) => (
	<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{children}</QueryClientProvider>
);

beforeEach(() => getMock.mockReset());

describe("useWorkflowAgentDefaults", () => {
	it("reads worker, reviewer and orchestrator agent, model and effort from the project config", async () => {
		getMock.mockResolvedValue({
			data: {
				status: "ok",
				project: {
					config: {
						agentConfig: { model: "base-model", effort: "low" },
						worker: { agent: "claude-code", agentConfig: { model: "claude-sonnet-5-5", effort: "medium" } },
						orchestrator: { agent: "codex", agentConfig: { model: "gpt-5.6-sol", effort: "high" } },
						reviewers: [{ harness: "codex", agentConfig: { model: "gpt-5.6-sol" } }],
					},
				},
			},
			error: undefined,
		});
		const { result } = renderHook(() => useWorkflowAgentDefaults("proj-1"), { wrapper });
		await waitFor(() => expect(result.current.worker).toBeDefined());
		expect(result.current.worker).toEqual({ agent: "claude-code", model: "claude-sonnet-5-5", effort: "medium" });
		expect(result.current.orchestrator).toEqual({ agent: "codex", model: "gpt-5.6-sol", effort: "high" });
		expect(result.current.reviewer).toEqual({ agent: "codex", model: "gpt-5.6-sol", effort: "low" });
	});

	it("returns nothing while unknown and does not fetch without a project", () => {
		const { result } = renderHook(() => useWorkflowAgentDefaults(undefined), { wrapper });
		expect(result.current).toEqual({});
		expect(getMock).not.toHaveBeenCalled();
	});
});
