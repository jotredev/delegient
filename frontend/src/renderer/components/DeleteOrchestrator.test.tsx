import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, test, vi } from "vitest";
import { TooltipProvider } from "@/components/ui/tooltip";
import { useUiStore } from "../stores/ui-store";
import type { WorkspaceSession, WorkspaceSummary } from "../types/workspace";
import { ArchiveModalHost, requestDeleteOrchestrator } from "./ArchiveModalHost";

const h = vi.hoisted(() => ({
	POST: vi.fn(),
	GET: vi.fn(),
	navigate: vi.fn(),
	pathname: "/projects/p1",
	workspaces: [] as unknown[],
}));

vi.mock("../lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("../lib/api-client")>()),
	apiClient: { POST: h.POST, GET: h.GET },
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

type Item = { key: string; cause: string; sessionId?: string; name: string; detail?: string };

const item = (cause: string, name: string, detail?: string): Item => ({ key: `${cause}:p1-2:${detail ?? ""}:`, cause, sessionId: "p1-2", name, detail });

/** What the daemon answers to the check. */
function checks(pending: Item[], extra: { workers?: number; keptHistories?: string[] } = {}) {
	h.GET.mockImplementation(async () => ({ data: { workers: extra.workers ?? 2, pending, keptHistories: extra.keptHistories ?? [] } }));
}

const posted = (body: { acknowledged: string[]; keepArtifacts?: boolean }) => ["/api/v1/sessions/{sessionId}/deletion", {
	params: { path: { sessionId: "p1-1" } },
	body,
}];

beforeEach(() => {
	h.POST.mockReset().mockResolvedValue({ data: { ok: true } });
	h.GET.mockReset();
	checks([]);
	h.navigate.mockReset();
	h.pathname = "/projects/p1";
	h.workspaces = project([]);
	act(() => useUiStore.getState().closeArchive());
});

const confirmButton = () => screen.getByRole("button", { name: /^(Confirm, delete orchestrator|Delete anyway)$/ });

async function openDialog(orchestrator = session({})) {
	renderHost();
	act(() => requestDeleteOrchestrator(orchestrator));
	const dialog = await screen.findByRole("dialog");
	await waitFor(() => expect(confirmButton()).toBeEnabled());
	return dialog;
}

test("with nothing pending, asks once with the name, the workers and the histories", async () => {
	h.pathname = "/projects/p1/sessions/p1-1";
	const dialog = await openDialog();
	expect(dialog).toHaveAccessibleName("Delete “Planner”?");
	expect(dialog).toHaveTextContent("2 workers");
	expect(dialog).toHaveTextContent("copies of the code and branches");
	expect(dialog).toHaveTextContent("Claude Code histories");
	expect(dialog).not.toHaveTextContent("Work will be lost");
	expect(confirmButton()).toHaveTextContent("Delete");
	await userEvent.click(confirmButton());
	expect(h.POST).toHaveBeenCalledWith(...posted({ acknowledged: [] }));
	await waitFor(() => expect(h.navigate).toHaveBeenCalledWith({ to: "/projects/$projectId", params: { projectId: "p1" } }));
	expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

test("stays on the page when the deleted orchestrator was not open", async () => {
	h.pathname = "/projects/p1/sessions/p1-12";
	await openDialog();
	await userEvent.click(confirmButton());
	await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
	expect(h.navigate).not.toHaveBeenCalled();
});

const everything = [
	item("working", "Fix bug"),
	item("waiting", "Add form"),
	item("unmerged", "Add form", "feat/form"),
	item("open_pr", "Add form", "#12"),
	item("dirty", "Fix bug"),
	{ key: "queued:4", cause: "queued", name: "#7" },
	item("unchecked", "Old task"),
];

test("lists by name everything that would be lost, and waiting is the default", async () => {
	checks(everything);
	const dialog = await openDialog();
	expect(dialog).toHaveAccessibleName("Work will be lost");
	for (const line of [
		"Fix bug: working now",
		"Add form: waiting for your answer",
		"Add form: branch feat/form is not integrated into main",
		"Add form: pull request #12 is not integrated into main",
		"Fix bug: uncommitted changes",
		"Queued task: #7",
		"Old task: could not be checked, so it counts as pending",
	]) expect(dialog).toHaveTextContent(line);
	expect(dialog).toHaveTextContent("can't be recovered");
	expect(dialog).toHaveTextContent("Claude Code histories");
	expect(screen.getByRole("button", { name: "Wait for it to finish" })).toHaveFocus();
	expect(confirmButton()).toHaveTextContent("Delete anyway");
	await userEvent.click(confirmButton());
	expect(h.POST).toHaveBeenCalledWith(...posted({ acknowledged: everything.map((entry) => entry.key) }));
});

test.each([
	["waiting", async () => userEvent.click(screen.getByRole("button", { name: "Wait for it to finish" }))],
	["Enter on the default button", async () => userEvent.keyboard("{Enter}")],
	["Escape", async () => userEvent.keyboard("{Escape}")],
	["the close button", async () => userEvent.click(screen.getByRole("button", { name: /close/i }))],
])("%s changes nothing", async (_name, leave) => {
	checks([item("working", "Fix bug")]);
	await openDialog();
	await leave();
	await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
	expect(h.POST).not.toHaveBeenCalled();
});

test("asks again when new work appeared after the confirmation was shown", async () => {
	checks([item("dirty", "Fix bug")]);
	await openDialog();
	const after = [item("dirty", "Fix bug"), item("working", "New one")];
	h.POST.mockImplementationOnce(async () => {
		checks(after);
		return { error: { code: "ORCHESTRATOR_WORK_CHANGED", message: "daemon text" } };
	});
	await userEvent.click(confirmButton());
	expect(await screen.findByText(/New work appeared/)).toBeInTheDocument();
	await waitFor(() => expect(screen.getByRole("dialog")).toHaveTextContent("New one: working now"));
	await userEvent.click(confirmButton());
	expect(h.POST).toHaveBeenLastCalledWith(...posted({ acknowledged: after.map((entry) => entry.key) }));
});

test("says what was missing after a failure, so the delete can be retried", async () => {
	h.POST.mockResolvedValueOnce({ error: { code: "ORCHESTRATOR_DELETE_INCOMPLETE", message: "Fix bug could not be deleted" } });
	await openDialog();
	await userEvent.click(confirmButton());
	expect(await screen.findByText(/it is in Archived sessions/)).toHaveTextContent("Fix bug could not be deleted");
	await waitFor(() => expect(confirmButton()).toBeEnabled());
	await userEvent.click(confirmButton());
	await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
});

const replaced = {
	code: "ORCHESTRATOR_REPLACED",
	message: "daemon text",
	details: { successorId: "p1-9", successorName: "Planner v2" },
};
const replacedText = "Another orchestrator, “Planner v2”, continues this conversation, so nothing was deleted. Deleting “Planner v2” deletes both.";

test("says who continues the chat of a replaced orchestrator when the check refuses it", async () => {
	h.GET.mockResolvedValue({ error: replaced });
	renderHost();
	act(() => requestDeleteOrchestrator(session({})));
	const dialog = await screen.findByRole("dialog");
	expect(await screen.findByText(replacedText)).toBeInTheDocument();
	expect(dialog).not.toHaveTextContent("daemon text");
	expect(dialog).not.toHaveTextContent("nothing can be deleted yet");
	expect(dialog).not.toHaveTextContent("Checking for pending work");
	expect(confirmButton()).toBeDisabled();
});

test("says who continues the chat when it was replaced before confirming", async () => {
	h.POST.mockResolvedValueOnce({ error: replaced });
	const dialog = await openDialog();
	await userEvent.click(confirmButton());
	expect(await screen.findByText(replacedText)).toBeInTheDocument();
	expect(dialog).not.toHaveTextContent("daemon text");
});

test("cannot delete while the pending work is unknown", async () => {
	h.GET.mockResolvedValue({ error: { code: "INTERNAL", message: "the database is busy" } });
	renderHost();
	act(() => requestDeleteOrchestrator(session({})));
	expect(await screen.findByText(/nothing can be deleted yet/)).toHaveTextContent("the database is busy");
	expect(confirmButton()).toBeDisabled();
});

test("names the histories that are kept", async () => {
	checks([], { keptHistories: ["/home/me/.claude/projects/-data-w/x.jsonl"] });
	const dialog = await openDialog();
	expect(dialog).toHaveTextContent("may not belong to these worktrees");
	expect(dialog).toHaveTextContent("/home/me/.claude/projects/-data-w/x.jsonl");
});

const report = (id: string, overrides: Partial<WorkspaceSession> = {}) =>
	session({ id, outputType: "artifact", artifactFiles: [{ path: "report.html", updatedAt: "2026-12-01T00:00:00Z" }] as never, ...overrides });

test("deletes the artifacts of the orchestrator and its workers unless asked to keep them", async () => {
	const orchestrator = report("p1-1");
	h.workspaces = project([orchestrator, report("p1-2", { kind: "worker", orchestratorSessionId: "p1-1", isTerminated: true }), report("p1-3", { kind: "worker" })]);
	await openDialog(orchestrator);
	expect(screen.getByRole("checkbox", { name: "Keep the 2 artifacts" })).not.toBeChecked();
	await userEvent.click(screen.getByRole("checkbox"));
	await userEvent.click(confirmButton());
	expect(h.POST).toHaveBeenCalledWith(...posted({ acknowledged: [], keepArtifacts: true }));
});

test("lists an archived orchestrator in Archived sessions, to restore or delete", async () => {
	h.workspaces = project([session({ isTerminated: true, status: "terminated" }), session({ id: "p1-9", title: "Live lead" })]);
	renderHost();
	act(() => useUiStore.getState().openArchive({ projectId: "p1" }));
	expect(await screen.findByRole("button", { name: "Restore Planner" })).toBeInTheDocument();
	expect(screen.queryByText("Live lead")).not.toBeInTheDocument();
	await userEvent.click(screen.getByRole("button", { name: "Delete Planner permanently" }));
	await waitFor(() => expect(confirmButton()).toBeEnabled());
	await userEvent.click(confirmButton());
	expect(h.POST).toHaveBeenCalledWith(...posted({ acknowledged: [] }));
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

test("says which branches were kept, where and why, until dismissed", async () => {
	useUiStore.getState().clearGlobalToast();
	h.POST.mockResolvedValue({ data: { ok: true, keptBranches: [
		{ branch: "feat/form", remote: true, reason: "unreachable", detail: "no network" },
		{ repo: "api", branch: "feat/form", reason: "in_use", detail: "p1-9" },
	] } });
	await openDialog();
	await userEvent.click(confirmButton());
	await waitFor(() => expect(useUiStore.getState().globalToast).not.toBeNull());
	const toast = useUiStore.getState().globalToast!;
	expect(toast.title).toBe("2 branches were not deleted");
	expect(toast.body).toBe([
		"feat/form (at the provider): the provider could not be reached (no network)",
		"api/feat/form: session p1-9 is using it",
	].join("\n"));
	expect(toast).toMatchObject({ durationMs: 0, dismissible: true });
});

test("says nothing about branches when all of them were deleted", async () => {
	useUiStore.getState().clearGlobalToast();
	h.POST.mockResolvedValue({ data: { ok: true, keptBranches: [] } });
	await openDialog();
	await userEvent.click(confirmButton());
	await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
	expect(useUiStore.getState().globalToast).toBeNull();
});
