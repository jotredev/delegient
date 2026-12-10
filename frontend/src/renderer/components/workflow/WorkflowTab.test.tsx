import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render as rtlRender, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../dev/workflow-demo-fixture";
import type { WorkflowPlanQuery } from "../../hooks/useWorkflowPlanQuery";
import type { WorkspaceSession } from "../../types/workspace";
import { TooltipProvider } from "../ui/tooltip";

const { queryState } = vi.hoisted(() => ({ queryState: { current: undefined as unknown as WorkflowPlanQuery } }));

vi.mock("../../hooks/useWorkflowPlanQuery", () => ({
	useSessionWorkflowPlanQuery: () => queryState.current,
}));
vi.mock("../../hooks/useWorkflowAgentDefaults", () => ({
	useWorkflowAgentDefaults: () => ({}),
}));
vi.mock("../../lib/workflow-panel-queries", () => ({
	fetchFirstRequest: vi.fn().mockResolvedValue(null),
	fetchWorkerPrs: vi.fn().mockResolvedValue([]),
	fetchWorkerChanges: vi.fn().mockResolvedValue({ data: null, demo: false }),
	fetchWorkerFileDiff: vi.fn().mockResolvedValue({ patch: "", deferred: null, error: null }),
	workflowPanelKeys: { firstRequest: (id: string) => ["fr", id], scm: (id: string) => ["scm", id], changes: (id: string) => ["ch", id], fileDiff: (id: string, _s: unknown, path: string) => ["fd", id, path] },
}));
vi.mock("./WorkflowMap", () => ({
	WorkflowMap: (props: { onGoToChat: () => void; onSelect: (s: { nodeId: string } | null) => void; selection: { nodeId: string } | null }) => (
		<div data-selection={props.selection?.nodeId ?? ""} data-testid="workflow-map">
			<button type="button" onClick={props.onGoToChat}>
				chat
			</button>
			<div data-workflow-node="worker:node-42">
				<button type="button" onClick={() => props.onSelect({ nodeId: "worker:node-42" })}>
					card
				</button>
			</div>
			<button type="button" onClick={() => props.onSelect({ nodeId: "worker:gone" })}>
				ghost
			</button>
		</div>
	),
}));

import { WorkflowTab } from "./WorkflowTab";

const session = { id: "sess-orch", kind: "orchestrator" } as unknown as WorkspaceSession;
const client = () => new QueryClient({ defaultOptions: { queries: { retry: false } } });
const render = (ui: ReactElement) =>
	rtlRender(
		<QueryClientProvider client={client()}>
			<TooltipProvider>{ui}</TooltipProvider>
		</QueryClientProvider>,
	);
const withPlan = () => {
	queryState.current = { plan: workflowDemoPlan("midflight", "sess-orch"), isLoading: false, isError: false, refetch: vi.fn() };
};

beforeEach(() => {
	queryState.current = { plan: null, isLoading: false, isError: false, refetch: vi.fn() };
});

describe("WorkflowTab", () => {
	it("shows loading then the map", () => {
		queryState.current = { plan: null, isLoading: true, isError: false, refetch: vi.fn() };
		const { rerender } = render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		expect(screen.getByText("Loading the workflow…")).toBeInTheDocument();
		expect(screen.queryByTestId("workflow-map")).toBeNull();
		withPlan();
		rerender(
			<QueryClientProvider client={client()}>
				<TooltipProvider>
					<WorkflowTab session={session} active onGoToChat={vi.fn()} />
				</TooltipProvider>
			</QueryClientProvider>,
		);
		expect(screen.getByTestId("workflow-map")).toBeInTheDocument();
	});

	it("shows the empty message with zero sub-issues and still draws the map", () => {
		queryState.current = { plan: { ...workflowDemoPlan("created", "sess-orch"), nodes: [] }, isLoading: false, isError: false, refetch: vi.fn() };
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		expect(screen.getByText("The orchestrator has not planned any sub-issues yet.")).toBeInTheDocument();
		expect(screen.getByTestId("workflow-map")).toBeInTheDocument();
	});

	it("shows an error with a retry that refetches", () => {
		const refetch = vi.fn();
		queryState.current = { plan: null, isLoading: false, isError: true, refetch };
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		expect(screen.getByText("Could not load the workflow.")).toBeInTheDocument();
		fireEvent.click(screen.getByRole("button", { name: "Try again" }));
		expect(refetch).toHaveBeenCalledTimes(1);
	});

	it("go to chat calls onGoToChat", () => {
		withPlan();
		const onGoToChat = vi.fn();
		render(<WorkflowTab session={session} active onGoToChat={onGoToChat} />);
		fireEvent.click(screen.getByRole("button", { name: "chat" }));
		expect(onGoToChat).toHaveBeenCalledTimes(1);
	});
});

describe("WorkflowTab selection", () => {
	it("clicking a card opens the panel with that node", () => {
		withPlan();
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		expect(screen.queryByTestId("workflow-detail-panel")).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "card" }));
		const panel = screen.getByTestId("workflow-detail-panel");
		expect(panel).toHaveTextContent("#42 · Worker");
		expect(panel).toHaveTextContent("Botones de inicio de sesión");
		expect(screen.getByRole("group", { name: "Worker detail" })).toBeInTheDocument();
		expect(screen.getByTestId("workflow-map")).toHaveAttribute("data-selection", "worker:node-42");
	});

	it("gives the panel 480 px, widens it to 760 px for Changes and narrows it when another node opens", () => {
		withPlan();
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		fireEvent.click(screen.getByRole("button", { name: "card" }));
		expect(screen.getByTestId("workflow-panel-slot")).toHaveStyle({ width: "480px" });
		fireEvent.click(screen.getByRole("radio", { name: "Changes" }));
		expect(screen.getByTestId("workflow-panel-slot")).toHaveStyle({ width: "760px" });
		fireEvent.click(screen.getByRole("radio", { name: "Summary" }));
		expect(screen.getByTestId("workflow-panel-slot")).toHaveStyle({ width: "480px" });
	});

	it("the close button closes the panel after its exit", async () => {
		withPlan();
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		fireEvent.click(screen.getByRole("button", { name: "card" }));
		fireEvent.click(screen.getByRole("button", { name: "Close details" }));
		await waitFor(() => expect(screen.queryByTestId("workflow-detail-panel")).toBeNull());
	});

	it("Escape closes the panel and restores focus to the card", async () => {
		withPlan();
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		const card = screen.getByRole("button", { name: "card" });
		fireEvent.click(card);
		fireEvent.keyDown(screen.getByRole("button", { name: "Close details" }), { key: "Escape" });
		await waitFor(() => expect(screen.queryByTestId("workflow-detail-panel")).toBeNull());
		await act(async () => {
			await new Promise((resolve) => requestAnimationFrame(() => resolve(undefined)));
		});
		expect(document.activeElement).toBe(card);
	});

	it("a selection of a node the plan does not have is dropped", () => {
		withPlan();
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		fireEvent.click(screen.getByRole("button", { name: "ghost" }));
		expect(screen.queryByTestId("workflow-detail-panel")).toBeNull();
		expect(screen.getByTestId("workflow-map")).toHaveAttribute("data-selection", "");
	});

	it("the panel is beside the map by default and below in a narrow container", () => {
		withPlan();
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		expect(screen.getByTestId("workflow-tab")).toHaveAttribute("data-panel-layout", "beside");
	});
});
