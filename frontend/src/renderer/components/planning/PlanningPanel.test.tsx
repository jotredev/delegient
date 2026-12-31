// The planning column, the idea wall and the new chat, with the daemon's routes
// and the router stubbed.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@/components/ui/tooltip";

const h = vi.hoisted(() => ({
	pathname: "/projects/app/planning",
	chats: [] as Array<Record<string, unknown>>,
	ideas: [] as Array<Record<string, unknown>>,
	failReads: false,
	holdReads: false,
	navigate: vi.fn(),
	post: vi.fn(),
	del: vi.fn(),
	patch: vi.fn(),
	draft: vi.fn(),
}));

vi.mock("../../lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../lib/api-client")>()),
	apiClient: {
		GET: vi.fn(async (path: string) => {
			if (h.holdReads) await new Promise(() => {});
			if (h.failReads) return { error: { code: "INTERNAL", message: "boom" } };
			if (path.endsWith("/planning/chats")) return { data: { chats: h.chats } };
			if (path.endsWith("/planning/ideas")) return { data: { ideas: h.ideas } };
			return { data: undefined };
		}),
		POST: h.post,
		DELETE: h.del,
		PATCH: h.patch,
	},
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
	...(await importOriginal<typeof import("@tanstack/react-router")>()),
	useNavigate: () => h.navigate,
	useRouterState: ({ select }: { select: (state: { location: { pathname: string } }) => unknown }) =>
		select({ location: { pathname: h.pathname } }),
}));
vi.mock("../chat/ChatComposer", () => ({
	ChatComposer: ({ focusRef, settings }: { focusRef: { current: unknown }; settings: ReactNode }) => {
		focusRef.current = { setDraft: h.draft };
		return <div>{settings}</div>;
	},
}));
vi.mock("../chat/TurnSettingsBar", () => ({
	TurnSettingsBar: ({ agentSwitch, showApprovalMode }: { agentSwitch: { agents: Array<{ id: string }> }; showApprovalMode: boolean }) => (
		<div data-testid="turn-settings" data-approval={String(showApprovalMode)}>
			{agentSwitch.agents.map((agent) => agent.id).join(",")}
		</div>
	),
}));
vi.mock("../../hooks/useAgentReadinessQuery", () => ({ useAgentReadinessQuery: () => ({ data: undefined }) }));
vi.mock("../../hooks/useWorkspaceQuery", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../hooks/useWorkspaceQuery")>()),
	useWorkspaceQuery: () => ({ data: [{ id: "app", name: "app" }] }),
}));
vi.mock("../settings/MobileDevicesSection", () => ({
	fetchDevices: async () => [],
	isPhone: () => true,
	mobileDevicesQueryKey: ["mobile-devices"],
}));

import { IdeasWall } from "./IdeasWall";
import { PlanningChatList } from "./PlanningChatList";
import { PlanningNewChat } from "./PlanningNewChat";

const chat = (sessionId: string, title: string, extra: Record<string, unknown> = {}) => ({
	sessionId,
	title,
	projectId: "app",
	status: "idle",
	closed: false,
	awaitingAnswer: false,
	ideaCount: 1,
	updatedAt: "2026-12-30T15:00:00Z",
	...extra,
});

const idea = (id: string, extra: Record<string, unknown> = {}) => ({
	id,
	projectId: "app",
	title: id,
	summary: "",
	status: "idea",
	questions: [],
	chatTitle: "",
	updatedAt: "2026-12-30T15:00:00Z",
	...extra,
});

function show(node: ReactNode) {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
	return render(
		<QueryClientProvider client={client}>
			<TooltipProvider>{node}</TooltipProvider>
		</QueryClientProvider>,
	);
}

beforeEach(() => {
	h.pathname = "/projects/app/planning";
	h.chats = [];
	h.ideas = [];
	h.failReads = false;
	h.holdReads = false;
	h.navigate.mockReset();
	h.draft.mockReset();
	h.post.mockReset().mockResolvedValue({ data: {} });
	h.del.mockReset().mockResolvedValue({ data: {} });
	h.patch.mockReset().mockResolvedValue({ data: {} });
});

describe("planning column", () => {
	const three = [chat("s1", "First"), chat("s2", "Second"), chat("s3", "Third")];

	it("adds a fourth chat first and selected, without closing the open ones", async () => {
		h.chats = three;
		h.pathname = "/projects/app/planning/new";
		show(<PlanningChatList projectId="app" />);
		const list = await screen.findByRole("region", { name: "Your chats" });
		await within(list).findByRole("button", { name: /^First/ });
		const rows = within(list).getAllByRole("listitem");
		expect(rows).toHaveLength(4);
		expect(rows[0]).toHaveTextContent("New chat");
		expect(within(rows[0]).getByRole("button", { name: /New chat/ })).toHaveAttribute("aria-current", "page");
		expect(screen.queryByRole("region", { name: "Closed" })).not.toBeInTheDocument();
		expect(h.post).not.toHaveBeenCalled();
	});

	it("is usable from the keyboard, with a name and help on the icon button", async () => {
		h.chats = [chat("s1", "First")];
		const user = userEvent.setup();
		show(<PlanningChatList projectId="app" />);
		const options = await screen.findByRole("button", { name: "Options for First" });
		await user.tab();
		expect(screen.getByRole("button", { name: "New chat" })).toHaveFocus();
		await user.tab();
		await user.tab();
		expect(screen.getByRole("button", { name: /^First/ })).toHaveFocus();
		await user.tab();
		expect(options).toHaveFocus();
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Options");
	});

	it("renames a chat from its menu and lists the new name", async () => {
		h.chats = [chat("s1", "First")];
		h.patch.mockImplementation(async (_path, { body }) => {
			h.chats = [chat("s1", body.displayName)];
			return { data: {} };
		});
		const user = userEvent.setup();
		show(<PlanningChatList projectId="app" />);
		await user.click(await screen.findByRole("button", { name: "Options for First" }));
		await user.click(await screen.findByRole("menuitem", { name: "Rename" }));
		const field = screen.getByRole("textbox", { name: "Chat name" });
		await user.clear(field);
		await user.type(field, "Voice notes{Enter}");
		expect(h.patch).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}", { params: { path: { sessionId: "s1" } }, body: { displayName: "Voice notes" } });
		expect(await screen.findByRole("button", { name: /^Voice notes/ })).toBeInTheDocument();
		expect(screen.queryByRole("button", { name: /^First/ })).not.toBeInTheDocument();
	});

	it("says ideas are kept before deleting a chat", async () => {
		h.chats = [chat("s1", "First", { closed: true, status: "closed" })];
		const user = userEvent.setup();
		show(<PlanningChatList projectId="app" />);
		await user.click(await screen.findByRole("button", { name: "Options for First" }));
		await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
		const dialog = await screen.findByRole("dialog");
		expect(dialog).toHaveTextContent(/ideas/i);
		expect(h.del).not.toHaveBeenCalled();
		await user.click(within(dialog).getByRole("button", { name: "Delete" }));
		await waitFor(() => expect(h.del).toHaveBeenCalledTimes(1));
		// Already closed: nothing to stop first.
		expect(h.post).not.toHaveBeenCalled();
	});

	it("shows loading, then an empty list", async () => {
		h.holdReads = true;
		const { unmount } = show(<PlanningChatList projectId="app" />);
		expect(screen.getByRole("status")).toHaveTextContent("Loading");
		unmount();
		h.holdReads = false;
		show(<PlanningChatList projectId="app" />);
		expect(await screen.findByText("No chats yet")).toBeInTheDocument();
	});

	it("offers to retry when the chats cannot be read", async () => {
		h.failReads = true;
		const user = userEvent.setup();
		show(<PlanningChatList projectId="app" />);
		const alert = await screen.findByRole("alert");
		h.failReads = false;
		h.chats = [chat("s1", "First")];
		await user.click(within(alert).getByRole("button", { name: "Retry" }));
		expect(await screen.findByRole("button", { name: /^First/ })).toBeInTheDocument();
	});
});

describe("idea wall", () => {
	const asking = idea("Voice", {
		status: "needs_you",
		questions: [{ id: "q1", text: "Where does it run?", options: ["Locally", "In the cloud"] }],
	});

	it("sends an answer once and removes the question", async () => {
		h.ideas = [asking];
		let finish: (value: unknown) => void = () => {};
		h.post.mockImplementation(() => new Promise((resolve) => (finish = resolve)));
		const user = userEvent.setup();
		show(<IdeasWall projectId="app" />);
		const option = await screen.findByRole("button", { name: "Locally" });
		await user.click(option);
		await user.click(option);
		expect(h.post).toHaveBeenCalledTimes(1);
		expect(h.post).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}/questions/{questionId}/answer", {
			params: { path: { ideaId: "Voice", questionId: "q1" } },
			body: { answer: "Locally" },
		});
		finish({ data: { idea: asking } });
		await waitFor(() => expect(screen.queryByText("Where does it run?")).not.toBeInTheDocument());
	});

	it("shows a long choice in full and answers with it", async () => {
		const long = "Locally when a model is installed and, if not, in the cloud after telling the person first";
		h.ideas = [idea("Voice", { status: "needs_you", questions: [{ id: "q1", text: "Where does it run?", options: [long] }] })];
		const user = userEvent.setup();
		show(<IdeasWall projectId="app" />);
		const option = await screen.findByRole("button", { name: long });
		expect(option).toHaveTextContent(long);
		expect(option).not.toHaveClass("truncate", "whitespace-nowrap");
		await user.click(option);
		expect(h.post).toHaveBeenCalledWith(expect.stringContaining("/answer"), expect.objectContaining({ body: { answer: long } }));
	});

	it("hides done ideas behind a button and filters the rest", async () => {
		h.ideas = [idea("Open one"), idea("Ready one", { status: "ready" }), idea("Finished one", { status: "done", doneAt: "2026-12-30T15:00:00Z" })];
		const user = userEvent.setup();
		show(<IdeasWall projectId="app" />);
		await screen.findByRole("article", { name: "Open one" });
		expect(screen.queryByRole("article", { name: "Finished one" })).not.toBeInTheDocument();
		await user.click(screen.getByRole("button", { name: "Show 1 done" }));
		expect(screen.getByRole("article", { name: "Finished one" })).toBeInTheDocument();
		await user.click(screen.getByText("Ready", { selector: "button, button *" }));
		expect(screen.queryByRole("article", { name: "Open one" })).not.toBeInTheDocument();
		expect(screen.getByRole("article", { name: "Ready one" })).toBeInTheDocument();
	});

	it("names every icon button of a card and asks before deleting it", async () => {
		h.ideas = [idea("Voice")];
		const user = userEvent.setup();
		show(<IdeasWall projectId="app" />);
		const card = await screen.findByRole("article", { name: "Voice" });
		const open = within(card).getByRole("button", { name: "Open the document of Voice" });
		open.focus();
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Open document");
		await user.click(within(card).getByRole("button", { name: "Options for Voice" }));
		await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
		expect(await screen.findByRole("dialog")).toBeInTheDocument();
		expect(h.del).not.toHaveBeenCalled();
	});

	it("keeps long texts inside the card", async () => {
		const long = "supercalifragilistic".repeat(20);
		h.ideas = [idea(long, { summary: long })];
		show(<IdeasWall projectId="app" />);
		const card = await screen.findByRole("article", { name: long });
		expect(within(card).getByRole("heading")).toHaveClass("break-words");
		expect(within(card).getAllByText(long)[1]).toHaveClass("line-clamp-5", "break-words");
	});

	it("shows loading, empty and failed states", async () => {
		h.holdReads = true;
		const loading = show(<IdeasWall projectId="app" />);
		expect(screen.getByRole("status")).toHaveTextContent("Loading");
		loading.unmount();
		h.holdReads = false;
		const empty = show(<IdeasWall projectId="app" />);
		expect(await screen.findByText("No ideas yet")).toBeInTheDocument();
		empty.unmount();
		h.failReads = true;
		show(<IdeasWall projectId="app" />);
		expect(await screen.findByRole("alert")).toHaveTextContent("Couldn’t load the ideas");
	});
});

describe("new planning chat", () => {
	it("offers two agents, is read-only and creates nothing until the first message", async () => {
		const user = userEvent.setup();
		show(<PlanningNewChat projectId="app" />);
		expect(screen.getByTestId("turn-settings")).toHaveTextContent("claude-code,codex");
		expect(screen.getByTestId("turn-settings")).toHaveAttribute("data-approval", "false");
		expect(screen.getByText("Doesn't change your code")).toBeInTheDocument();
		const suggestions = [/improve/i, /issue/i, /problem/i, /question/i].map((name) => screen.getByRole("button", { name }));
		for (const suggestion of suggestions) await user.click(suggestion);
		expect(h.draft).toHaveBeenCalledTimes(4);
		expect(h.post).not.toHaveBeenCalled();
	});
});
