import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { ProjectOrchestratorAction } from "../hooks/useProjectOrchestratorAction";
import { ProjectBoardEmpty } from "./BoardEmptyStates";

function makeActions(overrides: Partial<ProjectOrchestratorAction> = {}): ProjectOrchestratorAction {
	return {
		projectId: "proj-1",
		hostId: undefined,
		orchestrator: undefined,
		isSpawning: false,
		isProjectRestarting: false,
		isProvisioning: false,
		spawnError: "",
		canCreateAsTui: false,
		openNewTask: vi.fn(),
		openOrchestrator: vi.fn(),
		...overrides,
	};
}

function renderWithQuery(ui: React.ReactElement) {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	return render(ui, {
		wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
	});
}

describe("ProjectBoardEmpty", () => {
	it("shows the read-only guest empty state without project actions", () => {
		renderWithQuery(<ProjectBoardEmpty actions={null} />);
		expect(screen.getByRole("heading", { name: "No worker sessions yet" })).toBeInTheDocument();

		renderWithQuery(<ProjectBoardEmpty actions={null} orchestratorStarted />);
		expect(screen.getByRole("heading", { name: "No workers in this project yet" })).toBeInTheDocument();
		expect(screen.getByText(/The orchestrator already has a conversation/)).toBeInTheDocument();
	});

	it("renders the two-half interactive stage when project actions are available", async () => {
		const actions = makeActions();
		renderWithQuery(<ProjectBoardEmpty projectActions={actions} />);

		expect(screen.getByTestId("board-empty-stage")).toBeInTheDocument();
		expect(screen.getByText("Direct the project with the orchestrator")).toBeInTheDocument();
		expect(screen.getByText("Direct task")).toBeInTheDocument();

		await userEvent.click(screen.getByRole("button", { name: "Spawn orchestrator agent" }));
		expect(actions.openOrchestrator).toHaveBeenCalledTimes(1);

		await userEvent.click(screen.getByRole("button", { name: "New task" }));
		expect(actions.openNewTask).toHaveBeenCalledTimes(1);
	});

	it.each([false, true])("animates only the hovered board card with orchestratorStarted=%s", (orchestratorStarted) => {
		renderWithQuery(<ProjectBoardEmpty projectActions={makeActions()} orchestratorStarted={orchestratorStarted} />);
		const orchestrator = screen.getByTestId("board-empty-orchestrator-card");
		const task = screen.getByTestId("board-empty-task-card");

		expect(orchestrator).not.toHaveStyle({ opacity: "0" });
		expect(task).not.toHaveStyle({ opacity: "0" });
		fireEvent.pointerOver(orchestrator, { pointerType: "mouse" });
		expect(orchestrator).not.toHaveClass("is-awake");
		expect(task).not.toHaveClass("is-awake");

		fireEvent.pointerMove(orchestrator, { pointerType: "mouse", clientX: 20, clientY: 20 });
		expect(orchestrator).toHaveClass("is-awake");
		expect(task).not.toHaveClass("is-awake");

		fireEvent.pointerOut(orchestrator, { pointerType: "mouse", relatedTarget: task });
		fireEvent.pointerMove(task, { pointerType: "mouse", clientX: 30, clientY: 20 });
		expect(orchestrator).not.toHaveClass("is-awake");
		expect(task).toHaveClass("is-awake");

		fireEvent.pointerOut(task, { pointerType: "mouse" });
		expect(task).not.toHaveClass("is-awake");
	});

	it("resets the illustration when switching between two empty projects", () => {
		const { rerender } = renderWithQuery(<ProjectBoardEmpty projectActions={makeActions()} />);
		fireEvent.pointerMove(screen.getByTestId("board-empty-task-card"), { pointerType: "mouse", clientX: 20, clientY: 20 });
		expect(screen.getByTestId("board-empty-task-card")).toHaveClass("is-awake");

		rerender(<ProjectBoardEmpty projectActions={makeActions({ projectId: "proj-2" })} />);

		expect(screen.getByTestId("board-empty-task-card")).not.toHaveClass("is-awake");
	});

	it("switches the orchestrator half to the live conversation state once an orchestrator exists", () => {
		const actions = makeActions({
			orchestrator: {
				id: "orch-1",
				workspaceId: "proj-1",
				workspaceName: "my-app",
				title: "Orchestrator",
				provider: "claude-code",
				kind: "orchestrator",
				status: "idle",
				updatedAt: "2026-12-02T20:00:00Z",
				prs: [],
			},
		});
		renderWithQuery(<ProjectBoardEmpty projectActions={actions} orchestratorStarted />);

		expect(screen.getByTestId("board-empty-stage")).toHaveClass("state-with");
		expect(screen.getByText("Your orchestrator is waiting for you")).toBeInTheDocument();
		expect(screen.getByTestId("board-empty-orchestrator-card")).toHaveAccessibleName(/Orchestrator/);
	});
});
