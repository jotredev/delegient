import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, test, vi } from "vitest";
import { TooltipProvider } from "@/components/ui/tooltip";
import { useUiStore } from "../stores/ui-store";
import type { WorkspaceSession, WorkspaceSummary } from "../types/workspace";
import { ArchiveModalHost, requestDeleteOrchestrator } from "./ArchiveModalHost";

const h = vi.hoisted(() => ({
	DELETE: vi.fn(),
	GET: vi.fn(),
	navigate: vi.fn(),
	pathname: "/projects/p1",
	workspaces: [] as unknown[],
}));

vi.mock("../lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("../lib/api-client")>()),
	apiClient: { DELETE: h.DELETE, GET: h.GET },
}));
vi.mock("../hooks/useWorkspaceQuery", async (importOriginal) => ({
	...(await importOriginal<typeof import("../hooks/useWorkspaceQuery")>()),
	useWorkspaceQuery: () => ({ data: h.workspaces }),
	useRemoteHostWorkspacesQuery: () => ({ data: undefined }),
}));
vi.mock("../hooks/useHostConnection", () => ({ useConnectedHosts: () => [] }));
vi.mock("../hooks/useSettings", () => ({ useSettings: () => ({ settings: undefined }) }));
vi.mock("@tanstack/react-router", () => ({
	useNavigate: () => h.navigate,
	useRouter: () => ({ state: { location: { pathname: h.pathname } }, subscribe: () => () => {} }),
}));

const session = (overrides: Partial<WorkspaceSession>): WorkspaceSession => ({
	id: "p1-1",
	workspaceId: "p1",
	workspaceName: "Project",
	title: "Planner",
	provider: "claude-code",
	kind: "orchestrator",
	status: "idle",
	updatedAt: "2026-12-01T00:00:00Z",
	prs: [],
	...overrides,
}) as WorkspaceSession;

const project = (sessions: WorkspaceSession[]) => [{ id: "p1", name: "Project", path: "/p1", sessions } as WorkspaceSummary];

function renderHost() {
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<ArchiveModalHost />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

beforeEach(() => {
	h.DELETE.mockReset().mockResolvedValue({ data: { ok: true } });
	h.GET.mockReset().mockResolvedValue({ data: { active: 0, limit: null, entries: [] } });
	h.navigate.mockReset();
	h.pathname = "/projects/p1";
	h.workspaces = project([]);
	act(() => useUiStore.getState().closeArchive());
});

const confirmButton = () => screen.getByRole("button", { name: "Confirm, delete orchestrator" });

test("cancelling the confirmation deletes nothing", async () => {
	renderHost();
	act(() => requestDeleteOrchestrator(session({})));
	await userEvent.click(await screen.findByRole("button", { name: "Cancel" }));
	expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
	expect(h.DELETE).not.toHaveBeenCalled();
});

test("names the orchestrator and says what is deleted, stopped, left working and cancelled", async () => {
	const orchestrator = session({ status: "working" });
	h.workspaces = project([
		orchestrator,
		session({ id: "p1-2", kind: "worker", orchestratorSessionId: "p1-1", status: "working" }),
		session({ id: "p1-3", kind: "worker", orchestratorSessionId: "p1-1", isTerminated: true, status: "terminated" }),
		session({ id: "p1-4", kind: "worker", orchestratorSessionId: "other" }),
	]);
	h.GET.mockResolvedValue({ data: { active: 1, limit: 1, entries: [{ id: 1, requestedBy: "p1-1" }, { id: 2, requestedBy: "p1-1" }, { id: 3, requestedBy: "other" }] } });
	renderHost();
	act(() => requestDeleteOrchestrator(orchestrator));
	const dialog = await screen.findByRole("dialog");
	expect(dialog).toHaveAccessibleName("Delete “Planner”?");
	expect(dialog).toHaveTextContent("Its conversation is deleted for good");
	expect(dialog).toHaveTextContent("It is working and will be stopped.");
	expect(dialog).toHaveTextContent("1 active worker keeps working and stays on the Board.");
	await waitFor(() => expect(dialog).toHaveTextContent("2 queued tasks that have not started are cancelled."));
});

test("says nothing about stopping, workers or tasks when there are none", async () => {
	renderHost();
	act(() => requestDeleteOrchestrator(session({})));
	const dialog = await screen.findByRole("dialog");
	expect(dialog).not.toHaveTextContent("will be stopped");
	expect(dialog).not.toHaveTextContent("active worker");
	expect(dialog).not.toHaveTextContent("queued task");
});

test("confirming stops and deletes in one request and leaves the open orchestrator for the project", async () => {
	h.pathname = "/projects/p1/sessions/p1-1";
	renderHost();
	act(() => requestDeleteOrchestrator(session({})));
	await screen.findByRole("dialog");
	await userEvent.click(confirmButton());
	expect(h.DELETE).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}", {
		params: { path: { sessionId: "p1-1" }, query: { stop: true, cleanup: true, keepArtifacts: true } },
	});
	await waitFor(() => expect(h.navigate).toHaveBeenCalledWith({ to: "/projects/$projectId", params: { projectId: "p1" } }));
	expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

test("stays on the page when the deleted orchestrator was not open", async () => {
	h.pathname = "/projects/p1/sessions/p1-12";
	renderHost();
	act(() => requestDeleteOrchestrator(session({})));
	await screen.findByRole("dialog");
	await userEvent.click(confirmButton());
	await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
	expect(h.navigate).not.toHaveBeenCalled();
});

test("explains uncommitted changes and keeps the confirmation open", async () => {
	h.DELETE.mockResolvedValue({ error: { code: "ORCHESTRATOR_WORKSPACE_DIRTY", message: "daemon text" } });
	renderHost();
	act(() => requestDeleteOrchestrator(session({})));
	await screen.findByRole("dialog");
	await userEvent.click(confirmButton());
	expect(await screen.findByText(/Its folder has uncommitted changes/)).toBeInTheDocument();
	expect(screen.getByRole("dialog")).toBeInTheDocument();
});

test("says where the orchestrator is after another failure, so the delete can be retried", async () => {
	h.DELETE.mockResolvedValueOnce({ error: { code: "WORKSPACE_CLEANUP_REFUSED", message: "the worktree was kept" } });
	renderHost();
	act(() => requestDeleteOrchestrator(session({})));
	await screen.findByRole("dialog");
	await userEvent.click(confirmButton());
	expect(await screen.findByText(/it is in Archived sessions/)).toHaveTextContent("the worktree was kept");
	await userEvent.click(confirmButton());
	await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
});

test("lists an archived orchestrator in Archived sessions, to restore or delete", async () => {
	h.workspaces = project([session({ isTerminated: true, status: "terminated" }), session({ id: "p1-9", title: "Live lead" })]);
	renderHost();
	act(() => useUiStore.getState().openArchive({ projectId: "p1" }));
	expect(await screen.findByRole("button", { name: "Restore Planner" })).toBeInTheDocument();
	expect(screen.queryByText("Live lead")).not.toBeInTheDocument();
	await userEvent.click(screen.getByRole("button", { name: "Delete Planner permanently" }));
	await userEvent.click(await screen.findByRole("button", { name: "Confirm, delete orchestrator" }));
	expect(h.DELETE).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}", {
		params: { path: { sessionId: "p1-1" }, query: { stop: true, cleanup: true, keepArtifacts: true } },
	});
});

const withReport = () => session({ outputType: "artifact", artifactFiles: [{ path: "report.html", updatedAt: "2026-12-01T00:00:00Z" }] as never });

test("keeps the artifacts unless its box is checked, like deleting a worker", async () => {
	renderHost();
	act(() => requestDeleteOrchestrator(withReport()));
	const dialog = await screen.findByRole("dialog");
	expect(screen.getByRole("checkbox")).not.toBeChecked();
	expect(dialog).toHaveTextContent("stays on the Artifacts page");
	await userEvent.click(screen.getByRole("checkbox"));
	await userEvent.click(confirmButton());
	await waitFor(() => expect(h.DELETE).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}", {
		params: { path: { sessionId: "p1-1" }, query: { stop: true, cleanup: true } },
	}));
});

test("tells an archived orchestrator apart from an archived worker", async () => {
	h.workspaces = project([
		session({ isTerminated: true, status: "terminated" }),
		session({ id: "p1-2", kind: "worker", title: "Fix bug", isTerminated: true, status: "terminated" }),
	]);
	renderHost();
	act(() => useUiStore.getState().openArchive({ projectId: "p1" }));
	const cards = await screen.findAllByTestId("session-archive-card");
	const card = (title: string) => cards.find((candidate) => candidate.getAttribute("aria-label") === title)!;
	expect(card("Planner")).toHaveTextContent("Orchestrator");
	expect(card("Fix bug")).not.toHaveTextContent("Orchestrator");
});
