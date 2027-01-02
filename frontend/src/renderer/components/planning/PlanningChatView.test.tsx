import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createEventTransport } from "../../lib/event-transport";
import { PlanningChatView } from "./PlanningChatView";

const { GET, surface } = vi.hoisted(() => ({ GET: vi.fn(), surface: vi.fn() }));
vi.mock("../../lib/api-client", async (original) => ({
	...(await original<typeof import("../../lib/api-client")>()),
	apiClient: { GET },
	getApiBaseUrl: () => "http://127.0.0.1:3001",
	eventStreamBaseUrl: (baseUrl: string) => baseUrl,
	hasTrustedApiBaseUrl: () => true,
	subscribeApiBaseUrl: () => () => undefined,
}));
vi.mock("../chat/SessionChatSurface", () => ({
	SessionChatSurface: (props: { session: { id: string; title: string; provisionState?: string; isTerminated?: boolean }; planning?: boolean }) => {
		surface(props);
		const { id, title, provisionState, isTerminated } = props.session;
		return (
			<>
				<div>chat {id}</div>
				<div data-testid="state">{`${provisionState} ${isTerminated ? "closed" : "open"} ${title}`}</div>
			</>
		);
	},
}));
let session: Record<string, unknown>;
let chats: Array<Record<string, unknown>>;

function renderView() {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
	render(
		<QueryClientProvider client={client}>
			<PlanningChatView projectId="p1" sessionId="p1-1" />
		</QueryClientProvider>,
	);
	return client;
}

beforeEach(() => {
	vi.clearAllMocks();
	session = { id: "p1-1", projectId: "p1", kind: "planner", mode: "chat", harness: "claude-code", status: "idle", isTerminated: false, createdAt: "2026-12-30T00:00:00Z", updatedAt: "2026-12-30T00:00:00Z", prs: [] };
	chats = [{ sessionId: "p1-1", status: "idle", implemented: false }];
	GET.mockImplementation(async (path: string) => {
		if (path === "/api/v1/sessions/{sessionId}") return { data: { session } };
		if (path === "/api/v1/projects/{projectId}/planning/chats") return { data: { chats } };
		return { data: undefined };
	});
});

describe("PlanningChatView", () => {
	it("shows only the usual chat in planning form, with no plans panel beside it", async () => {
		renderView();
		expect(await screen.findByText("chat p1-1")).toBeInTheDocument();
		await act(async () => {});
		expect(surface).toHaveBeenLastCalledWith(expect.objectContaining({ planning: true }));
		expect(screen.queryByRole("complementary")).not.toBeInTheDocument();
		expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
	});

	it.each([
		{ status: "idle", implemented: true, hidden: true },
		{ status: "closed", implemented: true, hidden: true },
		// The response in progress is seen to its end first.
		{ status: "working", implemented: true, hidden: false },
		{ status: "needs_you", implemented: true, hidden: false },
		{ status: "closed", implemented: false, hidden: false },
	])("drops the composer of an implemented chat: $status, implemented $implemented", async ({ status, implemented, hidden }) => {
		chats = [{ sessionId: "p1-1", status, implemented }];
		renderView();
		await screen.findByText("chat p1-1");
		await act(async () => {});
		expect(surface).toHaveBeenLastCalledWith(expect.objectContaining({ hideComposer: hidden }));
	});

	it("opens a closed chat to read and resume", async () => {
		session = { ...session, status: "terminated", isTerminated: true };
		renderView();
		expect(await screen.findByText("chat p1-1")).toBeInTheDocument();
		expect(surface.mock.lastCall?.[0].session.isTerminated).toBe(true);
	});

	it("refuses a session that is not this project's planning chat", async () => {
		session = { ...session, kind: "worker" };
		renderView();
		expect(await screen.findByRole("alert")).toBeInTheDocument();
		expect(screen.queryByText("chat p1-1")).not.toBeInTheDocument();
	});
});

class EventSourceStub {
	static last: EventSourceStub;
	readyState = 0;
	onopen: (() => void) | null = null;
	onerror: (() => void) | null = null;
	onmessage: (() => void) | null = null;
	handlers = new Map<string, (event: Event) => void>();
	constructor() {
		EventSourceStub.last = this;
	}
	addEventListener(type: string, listener: (event: Event) => void) {
		this.handlers.set(type, listener);
	}
	close() {}
}

describe("PlanningChatView follows its session", () => {
	let disconnect: () => void;
	const state = () => screen.getByTestId("state");
	const change = async (patch: Record<string, unknown>) => {
		session = { ...session, ...patch };
		await act(async () => {
			const data = JSON.stringify({ type: "session_updated", sessionId: "p1-1", payload: { id: "p1-1", activity: "idle" } });
			EventSourceStub.last.handlers.get("session_updated")?.({ type: "session_updated", data } as unknown as Event);
		});
	};
	const open = async (initial: Record<string, unknown> = {}) => {
		session = { ...session, displayName: "Nuevo chat", provisionState: "ready", ...initial };
		const client = renderView();
		disconnect = createEventTransport(client).connect();
		await screen.findByText("chat p1-1");
	};

	beforeEach(() => {
		(globalThis as unknown as { EventSource: unknown }).EventSource = EventSourceStub;
	});
	afterEach(() => {
		disconnect();
		delete (globalThis as unknown as { EventSource?: unknown }).EventSource;
	});

	it.each(["ready", "failed"])("leaves provisioning when the session turns %s", async (provisionState) => {
		await open({ provisionState: "provisioning" });
		expect(state()).toHaveTextContent("provisioning open");
		await change({ provisionState });
		await vi.waitFor(() => expect(state()).toHaveTextContent(`${provisionState} open`));
	});

	it("shows the chat closing and resuming", async () => {
		await open();
		await change({ isTerminated: true, status: "terminated" });
		await vi.waitFor(() => expect(state()).toHaveTextContent("ready closed"));
		await change({ isTerminated: false, status: "idle" });
		await vi.waitFor(() => expect(state()).toHaveTextContent("ready open"));
	});

	it("shows the name the chat was given from the column", async () => {
		await open();
		await change({ displayName: "Dictado por voz" });
		await vi.waitFor(() => expect(state()).toHaveTextContent("Dictado por voz"));
	});

	it("reads the session again when the event stream reconnects", async () => {
		await open({ isTerminated: true, status: "terminated" });
		session = { ...session, isTerminated: false, status: "idle" };
		await act(async () => EventSourceStub.last.onopen?.());
		await vi.waitFor(() => expect(state()).toHaveTextContent("ready open"));
	});
});
