import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../dev/workflow-demo-fixture";
import { TooltipProvider } from "../ui/tooltip";

vi.mock("../../hooks/useWorkflowAgentDefaults", () => ({ useWorkflowAgentDefaults: () => ({}) }));
vi.mock("../../lib/workflow-panel-queries", () => ({
	fetchFirstRequest: vi.fn().mockResolvedValue(null),
	fetchWorkerPrs: vi.fn().mockResolvedValue([]),
	fetchWorkerChanges: vi.fn().mockResolvedValue({ data: null, demo: false }),
	fetchWorkerFileDiff: vi.fn().mockResolvedValue({ patch: "", deferred: null, error: null }),
	workflowPanelKeys: { firstRequest: (id: string) => ["fr", id], scm: (id: string) => ["scm", id], changes: (id: string) => ["ch", id], fileDiff: (id: string, _s: unknown, path: string) => ["fd", id, path] },
}));

import { WorkflowDetailPanel } from "./WorkflowDetailPanel";

const plan = workflowDemoPlan("midflight", "orch");

function renderPanel(nodeId: string) {
	return render(
		<QueryClientProvider client={new QueryClient()}>
			<TooltipProvider>
				<WorkflowDetailPanel onClose={vi.fn()} onSelect={vi.fn()} plan={plan} selection={{ nodeId }} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

describe("WorkflowDetailPanel router", () => {
	it("routes a worker card to the worker panel", () => {
		renderPanel("worker:node-41");
		expect(screen.getByRole("group", { name: "Worker detail" })).toBeInTheDocument();
		expect(screen.getByText("#41 · Worker")).toBeInTheDocument();
	});

	it("routes a reviewer card to the reviewer panel", () => {
		renderPanel("reviewer:node-43");
		expect(screen.getByTestId("reviewer-panel")).toBeInTheDocument();
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("Review of #43");
	});

	it("keeps the placeholder for the cards whose panels arrive later", () => {
		renderPanel("final");
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("The detail of this step is coming soon.");
		expect(screen.queryByRole("group", { name: "Worker detail" })).toBeNull();
	});
});
