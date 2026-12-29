import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { navigateMock, getMock, postMock, patchMock, deleteMock } = vi.hoisted(() => ({
	navigateMock: vi.fn(),
	getMock: vi.fn(),
	postMock: vi.fn(),
	patchMock: vi.fn(),
	deleteMock: vi.fn(),
}));

const project = { id: "p1", name: "delegient", kind: "single_repo", path: "/Users/ana/Desktop/delegient", sessions: [] };

vi.mock("@tanstack/react-router", () => ({
	useNavigate: () => navigateMock,
	useParams: () => ({ projectId: "p1" }),
	useRouter: () => ({ subscribe: () => () => {} }),
}));

vi.mock("../hooks/useWorkspaceQuery", () => ({
	workspaceQueryKey: ["workspaces"],
	remoteWorkspaceQueryKey: (hostId: string) => ["remote-workspaces", hostId],
	workspaceQueryKeyForHost: () => ["workspaces"],
	cloudSessionsQueryKey: ["cloud-sessions"],
	useWorkspaceQuery: () => ({ data: [project], isError: false, isSuccess: true }),
	useRemoteProjectQuery: () => ({ data: undefined, isError: false, isSuccess: false }),
	useRemoteHostWorkspacesQuery: () => ({ data: undefined, isError: false, isSuccess: false }),
	useCloudProjectsQuery: () => ({ data: undefined }),
	useWorkspaceScope: () => ({ data: { project }, isError: false }),
}));

vi.mock("./ProjectImportOffer", () => ({ ProjectImportOffer: () => null }));
vi.mock("./TerminalPane", () => ({
	TerminalPane: ({ terminalTarget }: { terminalTarget: { handleId: string } }) => <div data-testid="pty">{terminalTarget.handleId}</div>,
}));

vi.mock("../lib/api-client", () => ({
	apiClient: { GET: (...args: unknown[]) => getMock(...args), POST: (...args: unknown[]) => postMock(...args), PATCH: (...args: unknown[]) => patchMock(...args), DELETE: (...args: unknown[]) => deleteMock(...args) },
	apiErrorCode: () => undefined,
	apiErrorMessage: (_error: unknown, fallback: string) => fallback,
	hasTrustedApiBaseUrl: () => true,
	getApiBaseUrl: () => "http://127.0.0.1:3001",
	subscribeApiBaseUrl: () => () => undefined,
}));

import { useProjectShellRequests } from "../hooks/useProjectShellRequests";
import { useUiStore } from "../stores/ui-store";
import { SessionsBoard } from "./SessionsBoard";
import { TooltipProvider } from "./ui/tooltip";

type Shell = { handleId: string; projectId: string; title: string; workingDir: string; createdAt: string };
let shells: Shell[] = [];

function Harness() {
	useProjectShellRequests([project as never]);
	return <SessionsBoard projectId="p1" />;
}

function renderApp() {
	const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	render(
		<QueryClientProvider client={queryClient}>
			<TooltipProvider>
				<Harness />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

const openTerminal = () => act(async () => useUiStore.getState().requestProjectShell("p1"));
const tab = (name: string) => screen.getByRole("tab", { name });

beforeEach(() => {
	shells = [];
	useUiStore.setState({ projectShellRequest: null, projectTerminal: null });
	navigateMock.mockReset();
	getMock.mockReset().mockImplementation(async (url: string) => {
		if (url === "/api/v1/shell-terminals") return { data: { shellTerminals: [...shells] } };
		if (url === "/api/v1/projects/{id}") return { data: { status: "ok", project: { ...project, currentBranch: "main" } } };
		return { data: {} };
	});
	postMock.mockReset().mockImplementation(async (_url: string, { body }: { body: { title: string; projectId: string; sessionId?: string } }) => {
		const shell = { handleId: `shellterm-${shells.length + 1}`, projectId: body.projectId, title: body.title, workingDir: project.path, createdAt: "2026-12-28T00:00:00Z" };
		shells.push(shell);
		return { data: { shellTerminal: shell } };
	});
	patchMock.mockReset().mockImplementation(async (_url: string, { params, body }: { params: { path: { handleId: string } }; body: { title: string } }) => {
		const shell = shells.find((candidate) => candidate.handleId === params.path.handleId)!;
		shell.title = body.title;
		return { data: { shellTerminal: { ...shell } } };
	});
	deleteMock.mockReset().mockImplementation(async (_url: string, { params }: { params: { path: { handleId: string } } }) => {
		shells = shells.filter((shell) => shell.handleId !== params.path.handleId);
		return {};
	});
});

describe("project terminals", () => {
	it("opens the board route with a new shell tab in the project folder", async () => {
		renderApp();
		expect(screen.queryByRole("tab")).not.toBeInTheDocument();

		await openTerminal();

		await waitFor(() => expect(screen.getByTestId("pty")).toHaveTextContent("shellterm-1"));
		expect(navigateMock).toHaveBeenCalledWith({ to: "/projects/$projectId", params: { projectId: "p1" } });
		const body = postMock.mock.calls[0]![1].body;
		expect(body).toMatchObject({ projectId: "p1", title: "Terminal 1" });
		expect(body.sessionId).toBeUndefined();
		expect(tab("Terminal")).toHaveAttribute("aria-selected", "true");
		const header = screen.getByTestId("project-terminal-header");
		expect(header).toHaveTextContent("~/Desktop/delegient");
		await waitFor(() => expect(header).toHaveTextContent("main"));
	});

	it("adds Terminal 2 with ＋ and returns to the board from its tab, keeping the shells", async () => {
		const user = userEvent.setup();
		renderApp();
		await openTerminal();
		await screen.findByRole("tab", { name: "Terminal" });

		await user.click(screen.getByRole("button", { name: "New terminal" }));
		await waitFor(() => expect(screen.getByTestId("pty")).toHaveTextContent("shellterm-2"));
		expect(tab("Terminal 2")).toHaveAttribute("aria-selected", "true");

		await user.click(tab("Board"));
		expect(screen.queryByTestId("project-terminal")).not.toBeInTheDocument();
		expect(tab("Board")).toHaveAttribute("aria-selected", "true");
		expect(tab("Terminal 2")).toBeInTheDocument();
		expect(deleteMock).not.toHaveBeenCalled();
	});

	it("renames a tab on double-click and closes it, ending the shell", async () => {
		const user = userEvent.setup();
		renderApp();
		await openTerminal();
		await waitFor(() => expect(screen.getByTestId("pty")).toHaveTextContent("shellterm-1"));

		fireEvent.doubleClick(tab("Terminal"));
		const input = screen.getByRole("textbox", { name: "Rename terminal Terminal" });
		await user.clear(input);
		await user.type(input, "servers{Enter}");
		await screen.findByRole("tab", { name: "servers" });

		await user.click(screen.getByRole("button", { name: "Close terminal servers" }));
		await waitFor(() => expect(deleteMock).toHaveBeenCalled());
		expect(screen.queryByRole("tab")).not.toBeInTheDocument();
		expect(screen.getByTestId("board-topbar-label")).toBeInTheDocument();
	});
});
