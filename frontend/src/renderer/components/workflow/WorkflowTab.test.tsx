import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../dev/workflow-demo-fixture";
import type { WorkflowPlanQuery } from "../../hooks/useWorkflowPlanQuery";
import type { WorkspaceSession } from "../../types/workspace";

const { queryState, mapProps } = vi.hoisted(() => ({
	queryState: { current: undefined as unknown as WorkflowPlanQuery },
	mapProps: { current: undefined as undefined | { onGoToChat: () => void; plan: { nodes: unknown[] } } },
}));

vi.mock("../../hooks/useWorkflowPlanQuery", () => ({
	useSessionWorkflowPlanQuery: () => queryState.current,
}));
vi.mock("./WorkflowMap", () => ({
	WorkflowMap: (props: { onGoToChat: () => void; plan: { nodes: unknown[] } }) => {
		mapProps.current = props;
		return (
			<div data-testid="workflow-map">
				<button type="button" onClick={props.onGoToChat}>
					chat
				</button>
			</div>
		);
	},
}));

import { WorkflowTab } from "./WorkflowTab";

const session = { id: "sess-orch", kind: "orchestrator" } as unknown as WorkspaceSession;

beforeEach(() => {
	queryState.current = { plan: null, isLoading: false, isError: false, refetch: vi.fn() };
});

describe("WorkflowTab", () => {
	it("shows loading then the map", () => {
		queryState.current = { plan: null, isLoading: true, isError: false, refetch: vi.fn() };
		const { rerender } = render(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
		expect(screen.getByText("Loading the workflow…")).toBeInTheDocument();
		expect(screen.queryByTestId("workflow-map")).toBeNull();
		queryState.current = { plan: workflowDemoPlan("created", "sess-orch"), isLoading: false, isError: false, refetch: vi.fn() };
		rerender(<WorkflowTab session={session} active onGoToChat={vi.fn()} />);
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
		queryState.current = { plan: workflowDemoPlan("created", "sess-orch"), isLoading: false, isError: false, refetch: vi.fn() };
		const onGoToChat = vi.fn();
		render(<WorkflowTab session={session} active onGoToChat={onGoToChat} />);
		fireEvent.click(screen.getByRole("button", { name: "chat" }));
		expect(onGoToChat).toHaveBeenCalledTimes(1);
	});
});
