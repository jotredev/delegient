import { readFileSync } from "node:fs";
import { join } from "node:path";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowPlanQueryRoot } from "../lib/workflow-plan";

const { getMock, isDev } = vi.hoisted(() => ({ getMock: vi.fn(), isDev: { value: false } }));

vi.mock("../lib/api-client", () => ({
	apiClient: { GET: getMock },
	apiErrorCode: (error: unknown) => (error as { code?: string } | undefined)?.code,
	apiErrorMessage: () => "request failed",
}));
vi.mock("../lib/is-dev", () => ({
	get IS_DEV() {
		return isDev.value;
	},
}));

import { useSessionWorkflowPlanQuery } from "./useWorkflowPlanQuery";
import { workflowDemoPlan } from "../dev/workflow-demo-fixture";

function wrapper(queryClient: QueryClient) {
	return ({ children }: { children: ReactNode }) => <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
}

function client() {
	return new QueryClient({ defaultOptions: { queries: { retry: false } } });
}

beforeEach(() => {
	getMock.mockReset();
	isDev.value = false;
	localStorage.clear();
});

describe("demo fixture production purity", () => {
	it("imports the fixture only behind a literal import.meta.env.DEV check, which the bundler folds away", () => {
		const source = readFileSync(join(__dirname, "useWorkflowPlanQuery.ts"), "utf8");
		const guard = source.indexOf("if (import.meta.env.DEV");
		const dynamicImport = source.indexOf('import("../dev/workflow-demo-fixture")');
		expect(guard).toBeGreaterThan(-1);
		expect(dynamicImport).toBeGreaterThan(guard);
		expect(source.match(/workflow-demo-fixture/g)).toHaveLength(1);
	});
});

describe("useSessionWorkflowPlanQuery", () => {
	it("returns the plan from the session route", async () => {
		const plan = workflowDemoPlan("created", "s1");
		getMock.mockResolvedValue({ data: { plan }, error: undefined });
		const { result } = renderHook(() => useSessionWorkflowPlanQuery("s1"), { wrapper: wrapper(client()) });
		await waitFor(() => expect(result.current.plan).toEqual(plan));
		expect(getMock).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}/workflow-plan", { params: { path: { sessionId: "s1" } } });
		expect(result.current.isError).toBe(false);
	});

	it("treats 404 WORKFLOW_PLAN_NOT_FOUND as no plan without an error", async () => {
		getMock.mockResolvedValue({ data: undefined, error: { code: "WORKFLOW_PLAN_NOT_FOUND" }, response: { status: 404 } });
		const { result } = renderHook(() => useSessionWorkflowPlanQuery("s1"), { wrapper: wrapper(client()) });
		await waitFor(() => expect(result.current.isLoading).toBe(false));
		expect(result.current.plan).toBeNull();
		expect(result.current.isError).toBe(false);
	});

	it("does not fetch when disabled", async () => {
		const { result } = renderHook(() => useSessionWorkflowPlanQuery("s1", false), { wrapper: wrapper(client()) });
		await Promise.resolve();
		expect(getMock).not.toHaveBeenCalled();
		expect(result.current.plan).toBeNull();
		expect(result.current.isLoading).toBe(false);
	});

	it("reports an error for a 500", async () => {
		getMock.mockResolvedValue({ data: undefined, error: { code: "INTERNAL_ERROR" }, response: { status: 500 } });
		const { result } = renderHook(() => useSessionWorkflowPlanQuery("s1"), { wrapper: wrapper(client()) });
		await waitFor(() => expect(result.current.isError).toBe(true));
		expect(result.current.plan).toBeNull();
	});

	it("refetches when the workflow-plan query root is invalidated", async () => {
		getMock.mockResolvedValue({ data: { plan: workflowDemoPlan("created", "s1") }, error: undefined });
		const queryClient = client();
		const { result } = renderHook(() => useSessionWorkflowPlanQuery("s1"), { wrapper: wrapper(queryClient) });
		await waitFor(() => expect(result.current.plan).not.toBeNull());
		await act(async () => {
			await queryClient.invalidateQueries({ queryKey: workflowPlanQueryRoot });
		});
		expect(getMock).toHaveBeenCalledTimes(2);
	});

	it("serves the demo scenario only in dev with the storage flag", async () => {
		getMock.mockResolvedValue({ data: undefined, error: { code: "WORKFLOW_PLAN_NOT_FOUND" }, response: { status: 404 } });
		localStorage.setItem("delegient.dev.workflowDemo", "midflight");

		const prod = renderHook(() => useSessionWorkflowPlanQuery("s1"), { wrapper: wrapper(client()) });
		await waitFor(() => expect(prod.result.current.isLoading).toBe(false));
		expect(prod.result.current.plan).toBeNull();

		isDev.value = true;
		const dev = renderHook(() => useSessionWorkflowPlanQuery("s1"), { wrapper: wrapper(client()) });
		await waitFor(() => expect(dev.result.current.plan).not.toBeNull());
		expect(dev.result.current.plan?.orchestratorSessionId).toBe("s1");
		expect(dev.result.current.plan?.nodes.some((n) => n.subIssue.number === 43 && n.state === "fixing")).toBe(true);
	});
});
