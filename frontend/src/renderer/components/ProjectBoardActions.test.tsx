import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { ProjectOrchestratorAction } from "../hooks/useProjectOrchestratorAction";
import { useUiStore } from "../stores/ui-store";
import type { WorkspaceSession } from "../types/workspace";
import { ProjectBoardActions } from "./ProjectBoardActions";
import { TooltipProvider } from "./ui/tooltip";

const { navigate } = vi.hoisted(() => ({ navigate: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
	...(await importOriginal<typeof import("@tanstack/react-router")>()),
	useNavigate: () => navigate,
}));
vi.mock("../hooks/useWorkflowPlanQuery", () => ({
	useSessionWorkflowPlanQuery: (sessionId: string) => ({ plan: sessionId === "proj-1-2" ? { issue: { number: 7 } } : null }),
}));

const actions: ProjectOrchestratorAction = {
	projectId: undefined,
	hostId: undefined,
	orchestrator: undefined,
	isSpawning: false,
	isProjectRestarting: false,
	isProvisioning: false,
	spawnError: "",
	canCreateAsTui: false,
	openNewTask: vi.fn(),
	openOrchestrator: vi.fn(),
};

describe("ProjectBoardActions", () => {
	it("keeps New task the one filled header action on a cloud board", () => {
		render(
			<TooltipProvider>
				<ProjectBoardActions actions={actions} cloud placement="header" />
			</TooltipProvider>,
		);
		expect(screen.getByRole("button", { name: "New task" })).toHaveClass("button-emphasis", "bg-(--piece)");
		expect(screen.getByRole("button", { name: /orchestrator/i })).toHaveClass("hover:bg-(--list-row-hover)");
		expect(screen.getByRole("button", { name: /orchestrator/i })).not.toHaveClass("button-emphasis");
		// Orchestrator leads, matching the session top bar.
		const buttons = screen.getAllByRole("button");
		expect(buttons.indexOf(screen.getByRole("button", { name: /orchestrator/i }))).toBeLessThan(buttons.indexOf(screen.getByRole("button", { name: "New task" })));
	});

	it("keeps New task the one filled header action on an empty local board", () => {
		render(
			<TooltipProvider>
				<ProjectBoardActions actions={actions} placement="header" quiet />
			</TooltipProvider>,
		);
		expect(screen.getByRole("button", { name: "New task" })).toHaveClass("button-emphasis", "bg-(--piece)");
		expect(screen.getByRole("button", { name: /orchestrator/i })).toHaveClass("hover:bg-(--list-row-hover)");
		expect(screen.getByRole("button", { name: /orchestrator/i })).not.toHaveClass("button-emphasis");
		// Orchestrator leads, matching the session top bar.
		const buttons = screen.getAllByRole("button");
		expect(buttons.indexOf(screen.getByRole("button", { name: /orchestrator/i }))).toBeLessThan(buttons.indexOf(screen.getByRole("button", { name: "New task" })));
	});

	it("lists several live orchestrators by name, then offers a new one", async () => {
		const user = userEvent.setup();
		const orchestrator = (id: string, title: string): WorkspaceSession => ({
			id, title, workspaceId: "proj-1", workspaceName: "Project", provider: "codex", kind: "orchestrator", status: "working", updatedAt: "2026-01-01T00:00:00Z", prs: [],
		});
		const orchestrators = [orchestrator("proj-1-1", "Stripe payments"), orchestrator("proj-1-2", "proj-1-2")];
		const openOrchestrator = vi.fn();
		render(
			<QueryClientProvider client={new QueryClient()}>
				<TooltipProvider>
					<ProjectBoardActions actions={{ ...actions, projectId: "proj-1", orchestrator: orchestrators[1], orchestrators, openOrchestrator }} placement="header" />
				</TooltipProvider>
			</QueryClientProvider>,
		);

		await user.click(screen.getByRole("button", { name: /orchestrator/i }));
		const items = screen.getAllByRole("menuitem");
		expect(items.map((item) => item.textContent)).toEqual(["Stripe payments", "Orchestrator#7", "New orchestrator"]);
		await user.click(items[0]!);
		expect(navigate).toHaveBeenCalledWith({ to: "/projects/$projectId/sessions/$sessionId", params: { projectId: "proj-1", sessionId: "proj-1-1" } });
		expect(openOrchestrator).not.toHaveBeenCalled();

		await user.click(screen.getByRole("button", { name: /orchestrator/i }));
		await user.click(screen.getByRole("menuitem", { name: "New orchestrator" }));
		expect(useUiStore.getState().newOrchestratorRequest).toMatchObject({ projectId: "proj-1" });
	});
});
