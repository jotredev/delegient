import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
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

	// An orchestrator's workers show on its own Board tab, not on this screen.
	it.each([false, true])("does not promise that workers will show up here (orchestrator started: %s)", (started) => {
		renderWithQuery(<ProjectBoardEmpty actions={null} orchestratorStarted={started} />);
		expect(screen.getByTestId("project-board-empty")).not.toHaveTextContent(/\bhere\b/);
	});

	it("uses the shared folder cards for project actions", async () => {
		const actions = makeActions();
		renderWithQuery(<ProjectBoardEmpty projectActions={actions} />);

		expect(screen.getByTestId("board-empty-stage")).toBeInTheDocument();
		for (const [id, source] of [["board-empty-orchestrator-card", "orchestrator"], ["board-empty-task-card", "direct-task"]]) {
			const card = screen.getByTestId(id);
			expect(card).toHaveClass("project-source-tile");
			expect(card.querySelector(`[data-source="${source}"] .folder-illustration`)).toBeInTheDocument();
		}
		expect(screen.getByText("Direct the project with the orchestrator")).toBeInTheDocument();
		expect(screen.getByText("Direct task")).toBeInTheDocument();

		await userEvent.click(screen.getByRole("button", { name: "Spawn orchestrator agent" }));
		expect(actions.openOrchestrator).toHaveBeenCalledTimes(1);

		await userEvent.click(screen.getByRole("button", { name: "New task" }));
		expect(actions.openNewTask).toHaveBeenCalledTimes(1);
	});

	it("preserves the different availability of the two actions while spawning an orchestrator", () => {
		renderWithQuery(<ProjectBoardEmpty projectActions={makeActions({ isSpawning: true })} />);
		const orchestrator = screen.getByRole("button", { name: "Spawn orchestrator agent" });
		expect(orchestrator).toBeDisabled();
		expect(orchestrator).toHaveAttribute("aria-busy", "true");
		expect(screen.getByRole("button", { name: "New task" })).toBeEnabled();
	});

	it("keeps the resume action on the shared folder card when an orchestrator exists", () => {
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

		expect(screen.getByText("Your orchestrator is waiting for you")).toBeInTheDocument();
		expect(screen.getByTestId("board-empty-orchestrator-card")).toHaveAccessibleName(/Orchestrator/);
	});
});
