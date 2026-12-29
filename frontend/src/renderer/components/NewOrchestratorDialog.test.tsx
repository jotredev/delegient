import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useUiStore } from "../stores/ui-store";
import { NewOrchestratorDialog } from "./NewOrchestratorDialog";

const { navigate, post } = vi.hoisted(() => ({ navigate: vi.fn(), post: vi.fn() }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
	...(await importOriginal<typeof import("@tanstack/react-router")>()),
	useNavigate: () => navigate,
}));
vi.mock("../lib/host-clients", () => ({ clientForSessionHost: () => ({ POST: post }) }));
vi.mock("../hooks/useWorkspaceQuery", async (importOriginal) => ({
	...(await importOriginal<typeof import("../hooks/useWorkspaceQuery")>()),
	useCloudProjectsQuery: () => ({ data: [] }),
}));

function open() {
	render(<QueryClientProvider client={new QueryClient()}><NewOrchestratorDialog /></QueryClientProvider>);
	act(() => useUiStore.getState().requestNewOrchestrator("proj-1"));
}

describe("NewOrchestratorDialog", () => {
	beforeEach(() => {
		navigate.mockReset();
		post.mockReset().mockResolvedValue({ data: { orchestrator: { id: "proj-1-9" } }, response: { status: 201 } });
		useUiStore.setState({ newOrchestratorRequest: null });
	});

	it("creates a named orchestrator on Enter and opens its chat", async () => {
		const user = userEvent.setup();
		open();
		const field = screen.getByRole("textbox", { name: "Name" });
		expect(field).toHaveFocus();
		expect(field).toHaveAttribute("maxlength", "100");
		const create = screen.getByRole("button", { name: "Create" });
		expect(create).toBeDisabled();
		await user.type(field, "   {Enter}");
		expect(post).not.toHaveBeenCalled();
		await user.type(field, "Stripe payments ");
		expect(create).toBeEnabled();
		await user.keyboard("{Enter}");

		await waitFor(() => expect(navigate).toHaveBeenCalledWith({
			to: "/projects/$projectId/sessions/$sessionId",
			params: { projectId: "proj-1", sessionId: "proj-1-9" },
		}));
		expect(post).toHaveBeenCalledExactlyOnceWith("/api/v1/orchestrators", { body: { projectId: "proj-1", new: true, name: "Stripe payments" } });
		expect(screen.queryByRole("dialog")).toBeNull();
	});

	it("cancels on Escape without creating anything", async () => {
		const user = userEvent.setup();
		open();
		await user.keyboard("{Escape}");
		expect(screen.queryByRole("dialog")).toBeNull();
		expect(post).not.toHaveBeenCalled();
	});

	it("keeps the dialog open and shows the daemon's error", async () => {
		post.mockResolvedValue({ error: { message: "the daemon said no" }, response: { status: 500 } });
		const user = userEvent.setup();
		open();
		await user.type(screen.getByRole("textbox", { name: "Name" }), "Payments{Enter}");
		expect(await screen.findByRole("alert")).toHaveTextContent("the daemon said no");
		expect(screen.getByRole("dialog")).toBeInTheDocument();
		expect(navigate).not.toHaveBeenCalled();
	});
});
