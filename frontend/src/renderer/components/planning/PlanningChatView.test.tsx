import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createEventTransport } from "../../lib/event-transport";
import { planningQueryRoot } from "../../lib/planning-query";
import { PlanningChatView } from "./PlanningChatView";

const { GET, surface, launched } = vi.hoisted(() => ({ GET: vi.fn(), surface: vi.fn(), launched: vi.fn() }));
vi.mock("../../lib/api-client", async (original) => ({
	...(await original<typeof import("../../lib/api-client")>()),
	apiClient: { GET },
	getApiBaseUrl: () => "http://127.0.0.1:3001",
	eventStreamBaseUrl: (baseUrl: string) => baseUrl,
	hasTrustedApiBaseUrl: () => true,
	subscribeApiBaseUrl: () => () => undefined,
}));
vi.mock("@tanstack/react-router", () => ({
	Link: ({ children, to, params, ...rest }: { children: ReactNode; to: string; params: Record<string, string> }) => (
		<a href={to.replace(/\$(\w+?)_?(?=\/|$)/g, (_match, name) => params[name])} {...rest}>{children}</a>
	),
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
vi.mock("./IdeaLaunchActions", () => ({
	IdeaLaunchActions: (props: { ideas: { id: string }[]; layout: string }) => {
		launched(props.ideas.map((idea) => idea.id), props.layout);
		return null;
	},
}));

const idea = (id: string, title: string, chatSessionId: string, status = "idea") =>
	({ id, title, summary: `about ${title}`, status, chatSessionId, projectId: "p1", createdAt: `2026-12-30T00:00:0${id.charCodeAt(0) % 10}Z` });

let ideas = [idea("a", "Dictado", "p1-1", "needs_you"), idea("b", "Buscar", "p1-1", "ready"), idea("c", "Otra", "p1-2")];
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
	ideas = [idea("a", "Dictado", "p1-1", "needs_you"), idea("b", "Buscar", "p1-1", "ready"), idea("c", "Otra", "p1-2")];
	session = { id: "p1-1", projectId: "p1", kind: "planner", mode: "chat", harness: "claude-code", status: "idle", isTerminated: false, createdAt: "2026-12-30T00:00:00Z", updatedAt: "2026-12-30T00:00:00Z", prs: [] };
	chats = [{ sessionId: "p1-1", status: "idle", implemented: false }];
	GET.mockImplementation(async (path: string) => {
		if (path === "/api/v1/sessions/{sessionId}") return { data: { session } };
		if (path === "/api/v1/projects/{projectId}/planning/ideas") return { data: { ideas } };
		if (path === "/api/v1/projects/{projectId}/planning/chats") return { data: { chats } };
		return { data: undefined };
	});
});

describe("PlanningChatView", () => {
	it("shows the usual chat in planning form beside this chat's ideas only", async () => {
		renderView();
		expect(await screen.findByText("chat p1-1")).toBeInTheDocument();
		expect(surface).toHaveBeenLastCalledWith(expect.objectContaining({ planning: true }));
		const panel = screen.getByRole("complementary", { name: "Ideas from this chat" });
		expect(await within(panel).findByText("Dictado")).toBeInTheDocument();
		expect(within(panel).getByText("2")).toBeInTheDocument();
		expect(within(panel).getByText("about Buscar")).toBeInTheDocument();
		expect(within(panel).getByText("Needs you")).toBeInTheDocument();
		expect(within(panel).getByText("Ready")).toBeInTheDocument();
		expect(within(panel).queryByText("Otra")).not.toBeInTheDocument();
		expect(within(panel).getAllByRole("link", { name: /View document/ })[0]).toHaveAttribute("href", "/projects/p1/planning/ideas/a");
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

	it("sizes the document link icon with its text", async () => {
		renderView();
		const [link] = await screen.findAllByRole("link", { name: /View document/ });
		expect(link.querySelector("svg")).not.toHaveClass("size-3.5");
	});

	it("lists the ideas in the order they came up", async () => {
		ideas = [idea("b", "Buscar", "p1-1"), idea("a", "Dictado", "p1-1")];
		renderView();
		await screen.findByText("Dictado");
		expect(screen.getAllByRole("heading", { level: 3 }).map((heading) => heading.textContent)).toEqual(["Dictado", "Buscar"]);
	});

	it("hands the buttons exactly the chosen ideas, with the keyboard too", async () => {
		const user = userEvent.setup();
		renderView();
		const first = await screen.findByRole("checkbox", { name: "Select Dictado" });
		expect(launched).toHaveBeenLastCalledWith([], "panel");
		await user.click(screen.getByRole("checkbox", { name: "Select Buscar" }));
		expect(launched).toHaveBeenLastCalledWith(["b"], "panel");
		expect(screen.getByText("1 idea selected")).toBeInTheDocument();
		first.focus();
		await user.keyboard(" ");
		expect(launched).toHaveBeenLastCalledWith(["a", "b"], "panel");
		expect(screen.getByText("2 ideas selected")).toBeInTheDocument();
		await user.keyboard(" ");
		expect(launched).toHaveBeenLastCalledWith(["b"], "panel");
	});

	it("updates while the agent saves", async () => {
		const client = renderView();
		await screen.findByText("Dictado");
		ideas = [...ideas, idea("d", "Atajos", "p1-1")];
		await client.invalidateQueries({ queryKey: planningQueryRoot });
		expect(await screen.findByText("Atajos")).toBeInTheDocument();
	});

	it("never says there are no ideas before a read has answered", () => {
		GET.mockImplementation(async (path: string) =>
			path === "/api/v1/sessions/{sessionId}" ? { data: { session } } : new Promise(() => {}),
		);
		renderView();
		return screen.findByRole("complementary").then((panel) => {
			expect(within(panel).getByRole("status")).toHaveTextContent("Loading…");
			expect(within(panel).queryByText("No ideas yet")).not.toBeInTheDocument();
			expect(within(panel).queryByText("0")).not.toBeInTheDocument();
		});
	});

	it("says the ideas could not be read and reads them again", async () => {
		const user = userEvent.setup();
		const answer = GET.getMockImplementation()!;
		let failing = true;
		GET.mockImplementation(async (path: string) =>
			failing && path.endsWith("/planning/ideas") ? { error: { code: "X", message: "nope" } } : answer(path),
		);
		renderView();
		const panel = await screen.findByRole("complementary");
		expect(await within(panel).findByRole("alert")).toHaveTextContent("Couldn’t load the ideas");
		failing = false;
		await user.click(within(panel).getByRole("button", { name: "Retry" }));
		expect(await within(panel).findByText("Dictado")).toBeInTheDocument();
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
