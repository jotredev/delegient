import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ReactFlowProvider, type NodeProps } from "@xyflow/react";
import { render, screen, within } from "@testing-library/react";
import type { ComponentType } from "react";
import { describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../dev/workflow-demo-fixture";
import { buildWorkflowGraph } from "../../lib/workflow-graph";
import { installReactFlowDomMocks } from "../../test/react-flow-test-utils";
import { TooltipProvider } from "../ui/tooltip";
import { ReviewerNode } from "./ReviewerNode";
import { WorkerNode } from "./WorkerNode";
import { WorkflowMapContext, type FlowNode } from "./WorkflowMapContext";

vi.mock("../../hooks/useWorkflowAgentDefaults", () => ({ useWorkflowAgentDefaults: () => ({}) }));
vi.mock("../../lib/workflow-panel-queries", () => ({
	fetchFirstRequest: vi.fn().mockResolvedValue(null),
	fetchWorkerPrs: vi.fn().mockResolvedValue([]),
	fetchWorkerChanges: vi.fn().mockResolvedValue({ data: null, demo: false }),
	fetchDeliveredPrompts: vi.fn().mockResolvedValue([]),
	fetchSessionView: vi.fn().mockResolvedValue(null),
	fetchWorkerFileDiff: vi.fn().mockResolvedValue({ patch: "", deferred: null, error: null }),
	workflowPanelKeys: { prompts: (id: string) => ["pr", id], sessionView: (id: string) => ["sv", id], firstRequest: (id: string) => ["fr", id], scm: (id: string) => ["scm", id], changes: (id: string) => ["ch", id], fileDiff: (id: string, _s: unknown, path: string) => ["fd", id, path] },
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

	it("routes the issue card to the issue panel and opens Instructions for the request section", () => {
		render(
			<QueryClientProvider client={new QueryClient()}>
				<TooltipProvider>
					<WorkflowDetailPanel onClose={vi.fn()} onSelect={vi.fn()} plan={plan} selection={{ nodeId: "issue", section: "request" }} />
				</TooltipProvider>
			</QueryClientProvider>,
		);
		expect(screen.getByRole("group", { name: "Issue detail" })).toBeInTheDocument();
		expect(screen.getByRole("radio", { name: "Instructions" })).toHaveAttribute("aria-checked", "true");
	});

	it("routes the final PR, the sync and the end point to their panels", () => {
		for (const [nodeId, testId] of [["final", "final-pr-panel"], ["sync", "sync-panel"], ["end", "end-panel"]] as const) {
			const { unmount } = renderPanel(nodeId);
			expect(screen.getByTestId(testId)).toBeInTheDocument();
			unmount();
		}
	});

	it("keeps the placeholder for a card the plan no longer has", () => {
		renderPanel("reviewer:gone");
		expect(screen.getByTestId("workflow-detail-panel")).toHaveTextContent("The detail of this step is coming soon.");
		expect(screen.queryByRole("group", { name: "Worker detail" })).toBeNull();
	});
});

describe("card and panel agree", () => {
	const context = {
		selection: null, select: vi.fn(), hoveredId: null, setHoveredId: vi.fn(), related: null, focus: null, orientation: "horizontal" as const,
		goToChat: vi.fn(), now: Date.now(), railX: 0, agentDefaults: {}, orchestratorAgent: "", tabStopId: "", queue: [],
	};

	function cardPill(Component: ComponentType<NodeProps<FlowNode>>, id: string): string {
		installReactFlowDomMocks();
		const node = buildWorkflowGraph(plan, "horizontal").nodes.find((n) => n.id === id);
		const props = { id, data: node?.data, type: node?.type, selected: false } as unknown as NodeProps<FlowNode>;
		const { container, unmount } = render(
			<TooltipProvider>
				<ReactFlowProvider>
					<WorkflowMapContext.Provider value={context}>
						<Component {...props} />
					</WorkflowMapContext.Provider>
				</ReactFlowProvider>
			</TooltipProvider>,
		);
		const text = container.querySelector("[data-workflow-status]")?.textContent ?? "";
		unmount();
		return text;
	}

	it("a worker card and its panel show the same status", () => {
		const card = cardPill(WorkerNode, "worker:node-43");
		expect(card).toBe("Addressing comments");
		renderPanel("worker:node-43");
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(within(panel).getAllByText(card).length).toBeGreaterThan(0);
	});

	it("a reviewer card and its panel show the same status", () => {
		const card = cardPill(ReviewerNode, "reviewer:node-43");
		expect(card).toBe("Requested changes");
		renderPanel("reviewer:node-43");
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(within(panel).getAllByText(card).length).toBeGreaterThan(0);
	});
});
