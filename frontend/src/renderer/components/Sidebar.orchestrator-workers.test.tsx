// The orchestrator's chevron and its workers, driven by the daemon's events:
// the real event transport, workspace query and sidebar, with the daemon's
// HTTP reads and event stream stubbed.
import { focusManager, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@/components/ui/tooltip";
import { SidebarProvider } from "@/components/ui/sidebar";

const h = vi.hoisted(() => ({
	sessions: [] as Array<Record<string, unknown>>,
	activeProjectId: undefined as string | undefined,
	failSessions: false,
	/** Holds every later sessions read until released. */
	held: undefined as Promise<void> | undefined,
}));

vi.mock("../lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("../lib/api-client")>()),
	hasTrustedApiBaseUrl: () => true,
	getApiBaseUrl: () => "http://127.0.0.1:3001",
	eventStreamBaseUrl: (baseUrl: string) => baseUrl,
	subscribeApiBaseUrl: () => () => undefined,
	apiClient: {
		GET: vi.fn(async (path: string) => {
			if (path === "/api/v1/projects") {
				return { data: { projects: ["alpha", "beta"].map((id) => ({ id, name: id, path: `/${id}`, kind: "single_repo" })) } };
			}
			if (path === "/api/v1/sessions") {
				await h.held;
				if (h.failSessions) return { error: { code: "INTERNAL", message: "boom" } };
				return { data: { sessions: [...h.sessions] } };
			}
			return { data: undefined };
		}),
		POST: vi.fn(async () => ({ data: {} })),
	},
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
	...(await importOriginal<typeof import("@tanstack/react-router")>()),
	useNavigate: () => vi.fn(),
	useParams: () => ({ projectId: h.activeProjectId }),
	useRouterState: ({ select }: { select: (state: { location: { pathname: string } }) => unknown }) =>
		select({ location: { pathname: "/" } }),
}));
vi.mock("../hooks/useCloudGate", () => ({ useCloudGate: () => ({ buildEnabled: false, cloudEnabled: false, localEnabled: true }) }));

import { useWorkspaceQuery, workspaceQueryKey } from "../hooks/useWorkspaceQuery";
import { apiClient } from "../lib/api-client";
import { createEventTransport } from "../lib/event-transport";
import { useSidebarOrderStore } from "../stores/sidebar-order-store";
import { Sidebar } from "./Sidebar";

class EventSourceStub {
	static instances: EventSourceStub[] = [];
	handlers = new Map<string, (event: unknown) => void>();
	readyState = 1;
	onopen: (() => void) | null = null;
	onerror: (() => void) | null = null;
	onmessage: (() => void) | null = null;
	constructor(readonly url: string) {
		EventSourceStub.instances.push(this);
	}
	addEventListener(type: string, listener: (event: unknown) => void) {
		this.handlers.set(type, listener);
	}
	close() {}
}

/** One frame as the daemon's stream sends it. */
function emit(type: string, data: Record<string, unknown>) {
	const source = EventSourceStub.instances.find((candidate) => candidate.url.includes("/api/v1/events"));
	act(() => source?.handlers.get(type)?.({ type, data: JSON.stringify({ seq: 1, type, ...data }) }));
}

const record = (id: string, kind: "orchestrator" | "worker", extra: Record<string, unknown> = {}) => ({
	id,
	projectId: "alpha",
	kind,
	displayName: id,
	harness: "claude-code",
	status: "idle",
	activity: { state: "idle" },
	isTerminated: false,
	createdAt: "2026-12-30T15:00:00Z",
	updatedAt: "2026-12-30T15:00:00Z",
	prs: [],
	...extra,
});

function born(id: string, orchestratorSessionId: string) {
	h.sessions.push(record(id, "worker", { orchestratorSessionId }));
	emit("session_created", { projectId: "alpha", sessionId: id, payload: { id, activity: "idle", isTerminated: false } });
}

function terminate(id: string) {
	h.sessions = h.sessions.map((session) => (session.id === id ? { ...session, isTerminated: true, status: "terminated" } : session));
	emit("session_updated", { projectId: "alpha", sessionId: id, payload: { id, activity: "exited", isTerminated: true } });
}

/** A permanent delete arrives as an update that names no session. */
function remove(id: string) {
	h.sessions = h.sessions.filter((session) => session.id !== id);
	emit("session_updated", { projectId: "alpha", payload: { deletedSessionId: id } });
}

function Shell() {
	const { data } = useWorkspaceQuery();
	const noop = async () => undefined;
	return (
		<Sidebar
			workspaces={data ?? []}
			onCloneProject={noop}
			onCreateProject={noop}
			onInitializeProject={noop}
			onRemoveProject={noop}
			onCreateRemoteProject={noop}
			onInitializeRemoteProject={noop}
		/>
	);
}

let disconnect = () => {};

function start(openProjects = ["alpha"]) {
	window.localStorage.setItem("ao.sidebar.expanded-projects", JSON.stringify(openProjects));
	const client = new QueryClient({ defaultOptions: { queries: { retry: false, networkMode: "always" } } });
	disconnect = createEventTransport(client).connect();
	render(
		<QueryClientProvider client={client}>
			<TooltipProvider>
				<SidebarProvider>
					<Shell />
				</SidebarProvider>
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return client;
}

const chevron = () => screen.findByRole("button", { name: "Toggle lead workers" });
const workerRow = (id: string) => screen.findByRole("button", { name: `Open ${id}` });

async function openLead() {
	await userEvent.click(await chevron());
}

beforeEach(() => {
	window.localStorage.clear();
	useSidebarOrderStore.setState({ expandedOrchestratorIds: [], orchestratorIdsWithWorkers: [] });
	h.sessions = [record("alpha-1", "orchestrator", { displayName: "lead" })];
	h.activeProjectId = undefined;
	h.failSessions = false;
	h.held = undefined;
	EventSourceStub.instances = [];
	vi.stubGlobal("EventSource", EventSourceStub);
});

afterEach(() => {
	disconnect();
	focusManager.setFocused(undefined);
	vi.unstubAllGlobals();
});

describe("orchestrator chevron", () => {
	it("is there for a new orchestrator, which says it has no workers yet", async () => {
		start();

		expect(await chevron()).toHaveAttribute("aria-expanded", "false");
		await openLead();

		expect(await chevron()).toHaveAttribute("aria-expanded", "true");
		const line = await screen.findByText("No workers yet");
		expect(line.closest("button, a")).toBeNull();
	});

	it("is reached and used with the keyboard", async () => {
		const user = userEvent.setup();
		start();
		const button = await chevron();

		for (let tabs = 0; tabs < 40 && document.activeElement !== button; tabs += 1) await user.tab();
		expect(button).toHaveFocus();

		await user.keyboard("{Enter}");
		expect(await screen.findByText("No workers yet")).toBeInTheDocument();
		await user.keyboard(" ");
		expect(screen.queryByText("No workers yet")).not.toBeInTheDocument();
	});

	it.each([
		["with the window in front", { openProjects: ["alpha"], activeProjectId: "alpha", focused: true }],
		["with the window in the background", { openProjects: ["alpha"], activeProjectId: "alpha", focused: false }],
		["with another project open", { openProjects: ["alpha", "beta"], activeProjectId: "beta", focused: true }],
	])("shows a worker as it is born %s", async (_case, { openProjects, activeProjectId, focused }) => {
		h.activeProjectId = activeProjectId;
		start(openProjects);
		await openLead();
		focusManager.setFocused(focused);

		born("first", "alpha-1");

		expect(await workerRow("first")).toBeInTheDocument();
		expect(screen.queryByText("No workers yet")).not.toBeInTheDocument();
	});

	it("says no worker is working once the last one ends, and shows the queued one that follows", async () => {
		start();
		await openLead();
		born("first", "alpha-1");
		await workerRow("first");

		terminate("first");
		expect(await screen.findByText("No worker is working")).toBeInTheDocument();
		expect(await chevron()).toBeInTheDocument();

		// The queue starts the next one by itself: the same event, nobody asking.
		focusManager.setFocused(false);
		born("queued", "alpha-1");

		expect(await workerRow("queued")).toBeInTheDocument();
		expect(screen.queryByText("No worker is working")).not.toBeInTheDocument();
	});

	it("still says so after the last worker is deleted", async () => {
		start();
		await openLead();
		born("first", "alpha-1");
		await workerRow("first");

		remove("first");

		expect(await screen.findByText("No worker is working")).toBeInTheDocument();
		await waitFor(() => expect(screen.queryByRole("button", { name: "Open first" })).not.toBeInTheDocument());
		expect(JSON.parse(window.localStorage.getItem("ao.sidebar.orchestrators-with-workers") ?? "null")).toEqual(["alpha-1"]);
	});

	it("says so for workers that ended before this window saw them", async () => {
		h.sessions.push(record("old", "worker", { orchestratorSessionId: "alpha-1", isTerminated: true, status: "terminated" }));
		start();

		await openLead();

		expect(await screen.findByText("No worker is working")).toBeInTheDocument();
	});

	it("shows a worker born while the orchestrator was closed", async () => {
		start();
		await chevron();

		born("first", "alpha-1");
		await openLead();

		expect(await workerRow("first")).toBeInTheDocument();
		expect(screen.queryByText("No workers yet")).not.toBeInTheDocument();
	});

	it("asks again when opened, so a list that fell behind never reads as empty", async () => {
		start();
		await chevron();
		// A worker the daemon has and no event announced.
		h.sessions.push(record("missed", "worker", { orchestratorSessionId: "alpha-1" }));
		let release = () => {};
		h.held = new Promise<void>((resolve) => (release = resolve));

		await openLead();
		expect(screen.queryByText("No workers yet")).not.toBeInTheDocument();
		expect(screen.queryByText("No worker is working")).not.toBeInTheDocument();
		release();

		expect(await workerRow("missed")).toBeInTheDocument();
		expect(screen.queryByText("No workers yet")).not.toBeInTheDocument();
	});

	it("reads the lists once for five open orchestrators", async () => {
		const ids = [1, 2, 3, 4, 5].map((n) => `alpha-${n}`);
		h.sessions = ids.map((id) => record(id, "orchestrator", { displayName: id }));
		useSidebarOrderStore.setState({ expandedOrchestratorIds: ids });
		const client = start();
		await waitFor(() => expect(screen.getAllByText("No workers yet")).toHaveLength(5));
		const get = vi.mocked(apiClient.GET);
		get.mockClear();

		await act(() => client.invalidateQueries({ queryKey: workspaceQueryKey }));
		await act(() => new Promise((resolve) => setTimeout(resolve, 50)));

		const asked = (get.mock.calls as unknown as Array<[string]>).map(([path]) => path).filter((path) => path === "/api/v1/projects" || path === "/api/v1/sessions");
		expect(asked.sort()).toEqual(["/api/v1/projects", "/api/v1/sessions"]);
	});

	it("says nothing about workers when the daemon cannot be asked", async () => {
		start();
		await chevron();
		h.failSessions = true;

		await openLead();
		await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
		expect(screen.queryByText("No workers yet")).not.toBeInTheDocument();
		expect(screen.queryByText("No worker is working")).not.toBeInTheDocument();

		// The next event finds the daemon back and settles it.
		h.failSessions = false;
		emit("session_updated", { projectId: "alpha", payload: { deletedSessionId: "gone" } });
		expect(await screen.findByText("No workers yet")).toBeInTheDocument();
	});
});
