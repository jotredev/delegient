import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { planningQueryRoot } from "../../lib/planning-query";
import { PlanningChatView } from "./PlanningChatView";

const { GET, surface, launched } = vi.hoisted(() => ({ GET: vi.fn(), surface: vi.fn(), launched: vi.fn() }));
vi.mock("../../lib/api-client", async (original) => ({
	...(await original<typeof import("../../lib/api-client")>()),
	apiClient: { GET },
}));
vi.mock("@tanstack/react-router", () => ({
	Link: ({ children, to, params, ...rest }: { children: ReactNode; to: string; params: Record<string, string> }) => (
		<a href={to.replace(/\$(\w+?)_?(?=\/|$)/g, (_match, name) => params[name])} {...rest}>{children}</a>
	),
}));
vi.mock("../chat/SessionChatSurface", () => ({
	SessionChatSurface: (props: { session: { id: string; status: string }; planning?: boolean }) => {
		surface(props);
		return <div>chat {props.session.id}</div>;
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
	GET.mockImplementation(async (path: string) => {
		if (path === "/api/v1/sessions/{sessionId}") return { data: { session } };
		if (path === "/api/v1/projects/{projectId}/planning/ideas") return { data: { ideas } };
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
