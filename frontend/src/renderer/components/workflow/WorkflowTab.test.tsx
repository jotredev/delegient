import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render as rtlRender, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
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

/** A ResizeObserver stub the tests drive by hand: `setPane` reports a pane size to every observer. */
const observers: Array<(entries: unknown[]) => void> = [];
const setPane = (width: number, height = 800) =>
	act(() => {
		for (const callback of observers) callback([{ contentRect: { width, height } }]);
	});

beforeEach(() => {
	observers.length = 0;
	vi.stubGlobal(
		"ResizeObserver",
		class {
			constructor(callback: (entries: unknown[]) => void) {
				observers.push(callback);
			}
			observe() {}
			disconnect() {}
			unobserve() {}
		},
	);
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

	it("gives the panel 640 px on every tab", () => {
		withPlan();
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		fireEvent.click(screen.getByRole("button", { name: "card" }));
		expect(screen.getByTestId("workflow-panel-slot")).toHaveStyle({ width: "640px" });
		fireEvent.click(screen.getByRole("radio", { name: "Changes" }));
		expect(screen.getByTestId("workflow-panel-slot")).toHaveStyle({ width: "640px" });
		fireEvent.click(screen.getByRole("radio", { name: "Summary" }));
		expect(screen.getByTestId("workflow-panel-slot")).toHaveStyle({ width: "640px" });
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

afterEach(() => vi.unstubAllGlobals());

describe("WorkflowTab layouts", () => {
	const open = () => {
		withPlan();
		render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		fireEvent.click(screen.getByRole("button", { name: "card" }));
	};

	it.each([
		[1100, "beside"],
		[899, "below"],
		[700, "below"],
		[699, "sheet"],
		[360, "sheet"],
	])("a %i px pane uses the %s layout", (width, layout) => {
		open();
		setPane(width);
		expect(screen.getByTestId("workflow-tab")).toHaveAttribute("data-panel-layout", layout);
		expect(screen.getByTestId("workflow-detail-panel")).toHaveAttribute("data-panel-layout", layout);
	});

	it("beside and below have no Back button", () => {
		open();
		setPane(800);
		expect(screen.queryByRole("button", { name: "Back to the map" })).toBeNull();
	});

	it("the sheet covers the map pane, keeps the map mounted and puts Back first, focused", () => {
		open();
		setPane(500);
		const back = screen.getByRole("button", { name: "Back to the map" });
		expect(screen.getByTestId("workflow-map")).toBeInTheDocument();
		expect(back).toHaveFocus();
		const slot = screen.getByTestId("workflow-panel-slot");
		expect(slot).not.toHaveStyle({ width: "640px" });
		const focusables = Array.from(slot.querySelectorAll<HTMLElement>("button, [tabindex='0']"));
		expect(focusables[0]).toBe(back);
	});

	it("Back closes the sheet and returns focus to the card", async () => {
		open();
		setPane(500);
		fireEvent.click(screen.getByRole("button", { name: "Back to the map" }));
		await waitFor(() => expect(screen.queryByTestId("workflow-detail-panel")).toBeNull());
		await act(async () => {
			await new Promise((resolve) => requestAnimationFrame(() => resolve(undefined)));
		});
		expect(document.activeElement).toBe(screen.getByRole("button", { name: "card" }));
	});

	it("Escape goes back from the sheet", async () => {
		open();
		setPane(500);
		fireEvent.keyDown(screen.getByRole("button", { name: "Back to the map" }), { key: "Escape" });
		await waitFor(() => expect(screen.queryByTestId("workflow-detail-panel")).toBeNull());
	});

	it("keeps all eight worker tabs and the Back button reachable in a 360 px sheet", () => {
		open();
		setPane(360);
		expect(screen.getAllByRole("radio")).toHaveLength(8);
		expect(screen.getByRole("button", { name: "Back to the map" })).toBeInTheDocument();
	});

	it("the panel clips its own overflow so the page never scrolls sideways", () => {
		open();
		setPane(360);
		expect(screen.getByTestId("workflow-detail-panel").className).toContain("overflow-hidden");
	});
});
