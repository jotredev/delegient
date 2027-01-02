// The planning column, the idea wall and the new chat, with the daemon's routes
// and the router stubbed.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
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
	from: vi.fn(),
	reducedMotion: false,
	failIdeas: false,
	planningDocument: vi.fn(async (_request: unknown) => ({ done: true })),
}));
vi.mock("../../lib/bridge", async (importOriginal) => {
	const actual = await importOriginal<typeof import("../../lib/bridge")>();
	return { ...actual, aoBridge: { ...actual.aoBridge, planningDocument: h.planningDocument } };
});
vi.mock("gsap", () => ({
	default: {
		context: (build: () => void) => {
			build();
			return { revert: () => {} };
		},
		from: h.from,
	},
}));
vi.mock("motion/react", async (importOriginal) => ({
	...(await importOriginal<typeof import("motion/react")>()),
	useReducedMotion: () => h.reducedMotion,
}));

vi.mock("../../lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../lib/api-client")>()),
	apiClient: {
		GET: vi.fn(async (path: string) => {
			if (h.holdReads) await new Promise(() => {});
			if (h.failReads) return { error: { code: "INTERNAL", message: "boom" } };
			if (path.endsWith("/planning/chats")) return { data: { chats: h.chats } };
			if (path === "/api/v1/planning/ideas/{ideaId}") return { data: { idea: { title: "Open", document: "# Open plan" } } };
			if (path.endsWith("/planning/ideas")) {
				if (h.failIdeas) return { error: { code: "INTERNAL", message: "boom" } };
				return { data: { ideas: h.ideas } };
			}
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

import { useUiStore } from "../../stores/ui-store";
import { IdeasWall } from "./IdeasWall";
import { PlanningChatList } from "./PlanningChatList";
import { PlanningNewChat } from "./PlanningNewChat";

const chat = (sessionId: string, title: string, extra: Record<string, unknown> = {}) => ({
	sessionId,
	title,
	projectId: "app",
	harness: "claude-code",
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
	issue: null,
	launches: [],
	updatedAt: "2026-12-30T15:00:00Z",
	...extra,
});

function show(node: ReactNode) {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
	const view = render(
		<QueryClientProvider client={client}>
			<TooltipProvider>{node}</TooltipProvider>
		</QueryClientProvider>,
	);
	return { ...view, client };
}

beforeEach(() => {
	h.pathname = "/projects/app/planning";
	h.chats = [];
	h.ideas = [];
	h.failReads = false;
	h.holdReads = false;
	h.navigate.mockReset();
	h.draft.mockReset();
	h.from.mockReset();
	h.reducedMotion = false;
	h.failIdeas = false;
	h.planningDocument.mockClear();
	h.post.mockReset().mockResolvedValue({ data: {} });
	h.del.mockReset().mockResolvedValue({ data: {} });
	h.patch.mockReset().mockResolvedValue({ data: {} });
});

describe("planning column", () => {
	const three = [chat("s1", "First"), chat("s2", "Second"), chat("s3", "Third")];
	const plan = (id: string, chatSessionId: string, status = "idea", createdAt = "2026-12-30T15:00:00Z") =>
		idea(id, { chatSessionId, status, createdAt, pendingQuestions: status === "needs_you" ? 1 : 0, version: 3 });

	const list = async () => {
		const region = await screen.findByRole("region", { name: "Conversations" });
		await within(region).findByRole("button", { name: /^First/ });
		return region;
	};
	const toggle = (title: string) => screen.getByRole("button", { name: new RegExp(`^Plans of ${title}`) });

	it("shows the logo of the chat's agent, also after it changes", async () => {
		h.chats = [chat("s1", "First", { harness: "claude-code" })];
		show(<PlanningChatList projectId="app" />);
		const row = within(await list()).getByRole("button", { name: /^First/ });
		expect(row).toHaveAccessibleName(/Chat with Claude Code/);
		const claude = row.querySelector("img")?.getAttribute("src");
		h.chats = [chat("s1", "First", { harness: "codex" })];
		show(<PlanningChatList projectId="app" />);
		const again = (await screen.findAllByRole("button", { name: /Chat with Codex/ }))[0];
		expect(again.querySelector("img")?.getAttribute("src")).not.toBe(claude);
	});

	it("opens a chat with its plans, folds them with the arrow and keeps one unfolded", async () => {
		h.chats = three;
		h.ideas = [plan("Later", "s1", "ready", "2026-12-30T16:00:00Z"), plan("Sooner", "s1"), plan("Other", "s2"), plan("Loose", "")];
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		const region = await list();
		await user.click(within(region).getByRole("button", { name: /^First/ }));
		expect(h.navigate).toHaveBeenCalledWith({ to: "/projects/$projectId/planning/chats/$sessionId", params: { projectId: "app", sessionId: "s1" } });
		expect(screen.getByRole("heading", { name: "Plans in this conversation" })).toBeVisible();
		const plans = within(screen.getByRole("list", { name: "Plans in this conversation" })).getAllByRole("listitem");
		expect(plans.map((item) => item.textContent)).toEqual([expect.stringContaining("Sooner"), expect.stringContaining("Later")]);
		expect(screen.queryByText("Loose")).not.toBeInTheDocument();

		h.navigate.mockReset();
		await user.click(toggle("Second"));
		expect(h.navigate).not.toHaveBeenCalled();
		expect(screen.getByRole("heading", { name: "Plan in this conversation" })).toBeVisible();
		expect(screen.queryByText("Sooner")).not.toBeInTheDocument();
		expect(toggle("Second")).toHaveAttribute("aria-expanded", "true");
		await user.click(toggle("Second"));
		expect(screen.queryByText("Other")).not.toBeInTheDocument();
		// A chat with no plans has nothing to unfold.
		expect(screen.queryByRole("button", { name: /^Plans of Third/ })).not.toBeInTheDocument();

		await user.click(toggle("First"));
		await user.click(screen.getByRole("button", { name: /^Sooner/ }));
		expect(h.navigate).toHaveBeenCalledWith({ to: "/projects/$projectId/planning/ideas/$ideaId", params: { projectId: "app", ideaId: "Sooner" } });
	});

	it("tells the six states apart by shape and says them", async () => {
		h.chats = [chat("s1", "First")];
		const states = { idea: "To define", ready: "Ready", running: "In progress", paused: "Paused", done: "Implemented", needs_you: "Needs you" };
		h.ideas = Object.keys(states).map((status) => plan(status, "s1", status));
		h.pathname = "/projects/app/planning/chats/s1";
		show(<PlanningChatList projectId="app" />);
		await list();
		const shapes: Record<string, string> = {};
		for (const [status, label] of Object.entries(states)) {
			const row = await screen.findByRole("button", { name: new RegExp(`^${status}.*${label}`) });
			const mark = row.querySelector("[data-plan-status]");
			shapes[status] = [mark?.querySelector("svg") ? "?" : "", mark?.querySelectorAll("[data-step=on]").length, mark?.querySelectorAll("[data-step=filling]").length, mark?.querySelectorAll("[data-step=hollow]").length].join();
		}
		expect(shapes.idea).toBe(",1,0,0");
		expect(shapes.ready).toBe(",2,0,0");
		expect(shapes.running).toBe(",2,1,0");
		expect(shapes.paused).toBe(",0,0,2");
		expect(shapes.done).toBe(",3,0,0");
		expect(shapes.needs_you).toBe("?,0,0,0");
		// Folded, the question takes the plan icon's place.
		await userEvent.setup().click(toggle("First"));
		expect(toggle("First").querySelector("[data-needs-you]")).not.toBeNull();
		expect(toggle("First")).toHaveAccessibleName(/needs you/i);
	});

	it("never shows the filling step of a plan in progress as full", () => {
		const css = readFileSync("src/renderer/styles.css", "utf8");
		const rules = css.slice(css.indexOf(".plan-step-filling {"));
		const levels = [...rules.matchAll(/scale: 1 ([\d.]+);/g)].map((match) => Number(match[1]));
		expect(levels).toHaveLength(3);
		expect(Math.max(...levels)).toBeLessThanOrEqual(0.6);
	});

	it("offers only rename and delete for an implemented plan, and view and download for the rest", async () => {
		h.chats = [chat("s1", "First")];
		h.ideas = [plan("Open", "s1"), plan("Built", "s1", "done")];
		h.pathname = "/projects/app/planning/chats/s1";
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		await list();
		const items = async (title: string) => {
			await user.click(await screen.findByRole("button", { name: `Options for ${title}` }));
			const names = screen.getAllByRole("menuitem").map((item) => item.textContent);
			await user.keyboard("{Escape}");
			return names;
		};
		expect(await items("Open")).toEqual(["View document", "Download .md", "Create issue"]);
		expect(await items("Built")).toEqual(["Rename", "Delete"]);

		await user.click(screen.getByRole("button", { name: "Options for Built" }));
		await user.click(screen.getByRole("menuitem", { name: "Rename" }));
		const field = await screen.findByRole("textbox", { name: "Plan name" });
		await user.clear(field);
		await user.type(field, "Shipped{Enter}");
		await waitFor(() =>
			expect(h.patch).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}", { params: { path: { ideaId: "Built" } }, body: { version: 3, title: "Shipped" } }),
		);
	});

	const issue = { provider: "github", repo: "o/r", number: 7, url: "https://github.com/o/r/issues/7", closedAt: null };
	const launched = (target: "orchestrator" | "worker") => ({
		launches: [{ id: "l", target, sessionId: "app-9", integratedAt: null, createdAt: "2026-12-30T15:00:00Z" }],
	});
	const preview = { data: { provider: "github", repo: "o/r", results: [{ ideaId: "Open", title: "Open", fingerprint: "f1" }] } };
	const showPlan = async (status: string, extra: Record<string, unknown> = {}) => {
		h.chats = [chat("s1", "First")];
		h.ideas = [{ ...plan("Open", "s1", status), ...extra }];
		h.pathname = "/projects/app/planning/chats/s1";
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		return { user, options: await screen.findByRole("button", { name: "Options for Open" }) };
	};
	const always = ["View document", "Download .md"];

	it.each([
		["idea", {}, ["Create issue"]],
		["needs_you", {}, ["Create issue"]],
		["idea", { issue }, []],
		["ready", {}, ["Create issue", "Launch with orchestrator", "Launch with a worker"]],
		["ready", { issue }, ["Launch with orchestrator", "Launch with a worker"]],
		["queued", { issue }, []],
		["running", launched("orchestrator"), ["View orchestrator"]],
		["running", launched("worker"), ["View worker"]],
		["paused", {}, []],
	])("offers what a %s plan allows: %j", async (status, extra, actions) => {
		h.post.mockResolvedValue(preview);
		const { user, options } = await showPlan(status, extra);
		await user.click(options);
		const menu = await screen.findByRole("menu");
		expect(within(menu).getAllByRole("menuitem").map((item) => item.textContent)).toEqual([...always, ...actions]);
		expect(within(menu).queryByText("Queued") !== null).toBe(status === "queued");
	});

	it("launches from the menu with the keyboard, confirming outside it", async () => {
		h.post.mockImplementation(async (path: string, options: { body: { preview?: boolean } }) => {
			if (path.endsWith("/planning/launch")) return { data: { target: "worker", sessionId: "app-9" } };
			return options.body.preview ? preview : { data: { ...preview.data, results: [{ ideaId: "Open", title: "Open", issue }] } };
		});
		const { user, options } = await showPlan("ready");
		options.focus();
		await user.keyboard("{Enter}");
		const item = await screen.findByRole("menuitem", { name: "Launch with a worker" });
		item.focus();
		await user.keyboard("{Enter}");
		const dialog = await screen.findByRole("dialog", { name: "Create the issue and launch?" });
		expect(screen.queryByRole("menu")).not.toBeInTheDocument();
		await user.click(within(dialog).getByRole("button", { name: "Create and launch" }));
		await waitFor(() =>
			expect(h.navigate).toHaveBeenCalledWith({ to: "/projects/$projectId/sessions/$sessionId", params: { projectId: "app", sessionId: "app-9" } }),
		);
	});

	it("disables the worker with its reason where no issue can be opened", async () => {
		h.post.mockResolvedValue({ error: { code: "PLANNING_NO_TRACKER", message: "raw" } });
		const { user, options } = await showPlan("ready");
		await user.click(options);
		const worker = await screen.findByRole("menuitem", { name: /^Launch with a worker/ });
		expect(worker).toHaveAttribute("aria-disabled", "true");
		expect(worker).toHaveTextContent("This project has no issue tracker.");
		expect(screen.getByRole("menuitem", { name: "Launch with orchestrator" })).not.toHaveAttribute("aria-disabled");
	});

	it("shows a failure of a menu action outside the closed menu", async () => {
		h.post.mockResolvedValue({ error: { code: "PLANNING_NO_TRACKER", message: "raw" } });
		const { user, options } = await showPlan("idea");
		await user.click(options);
		await user.click(await screen.findByRole("menuitem", { name: "Create issue" }));
		await waitFor(() => expect(useUiStore.getState().globalToast).toMatchObject({ title: "This project has no issue tracker." }));
	});

	it("offers only rename and delete once every plan of a chat is implemented", async () => {
		h.chats = [chat("s1", "First", { implemented: true, closed: true, status: "closed" }), chat("s2", "Second", { closed: true, status: "closed" })];
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		await list();
		const items = async (title: string) => {
			await user.click(screen.getByRole("button", { name: `Options for ${title}` }));
			const names = screen.getAllByRole("menuitem").map((item) => item.textContent);
			await user.keyboard("{Escape}");
			return names;
		};
		expect(await items("First")).toEqual(["Rename chat", "Delete chat"]);
		expect(await items("Second")).toEqual(["Rename chat", "Resume chat", "Delete chat"]);
	});

	it("downloads a plan from its row through the document bridge", async () => {
		h.chats = [chat("s1", "First")];
		h.ideas = [plan("Open", "s1")];
		h.pathname = "/projects/app/planning/chats/s1";
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		await user.click(await screen.findByRole("button", { name: "Options for Open" }));
		await user.click(screen.getByRole("menuitem", { name: "Download .md" }));
		await waitFor(() => expect(h.planningDocument).toHaveBeenCalledWith({ action: "save", ideaId: "Open", title: "Open", content: "# Open plan" }));
	});

	const deleteFromRow = async (user: ReturnType<typeof userEvent.setup>, confirm: "Delete" | "Cancel") => {
		await user.click(await screen.findByRole("button", { name: "Options for Built" }));
		await user.click(screen.getByRole("menuitem", { name: "Delete" }));
		const dialog = await screen.findByRole("dialog", { name: /Delete “Built”/ });
		await user.click(within(dialog).getByRole("button", { name: confirm }));
	};

	it("deletes a plan from its row only after confirming, and stays on the chat", async () => {
		h.chats = [chat("s1", "First")];
		h.ideas = [plan("Built", "s1", "done")];
		h.pathname = "/projects/app/planning/chats/s1";
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		await deleteFromRow(user, "Cancel");
		expect(h.del).not.toHaveBeenCalled();
		await deleteFromRow(user, "Delete");
		await waitFor(() => expect(h.del).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}", { params: { path: { ideaId: "Built" } } }));
		await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
		expect(h.navigate).not.toHaveBeenCalled();
	});

	it("leaves the document of a plan it deletes, for its chat", async () => {
		h.chats = [chat("s1", "First")];
		h.ideas = [plan("Built", "s1", "done")];
		h.pathname = "/projects/app/planning/ideas/Built";
		// The list refreshes before the delete settles, so the row is gone by then.
		h.del.mockImplementation(async () => {
			h.ideas = [];
			return { data: {} };
		});
		show(<PlanningChatList projectId="app" />);
		await deleteFromRow(userEvent.setup(), "Delete");
		await waitFor(() =>
			expect(h.navigate).toHaveBeenCalledWith({ to: "/projects/$projectId/planning/chats/$sessionId", params: { projectId: "app", sessionId: "s1" } }),
		);
	});

	it("says the plans failed to load instead of showing chats without plans", async () => {
		h.chats = [chat("s1", "First", { ideaCount: 2, awaitingAnswer: true })];
		h.failIdeas = true;
		show(<PlanningChatList projectId="app" />);
		await list();
		expect(await screen.findByRole("alert")).toHaveTextContent("Couldn’t load the plans");
		expect(toggle("First")).toHaveTextContent("2");
		expect(toggle("First")).toHaveAccessibleName(/needs you/i);
		expect(toggle("First")).toBeDisabled();
		h.failIdeas = false;
		h.ideas = [plan("Only", "s1")];
		await userEvent.setup().click(screen.getByRole("button", { name: "Retry" }));
		await waitFor(() => expect(toggle("First")).toBeEnabled());
		expect(screen.queryByRole("alert")).not.toBeInTheDocument();
	});

	it("keeps the plans it had when a later load fails", async () => {
		h.chats = [chat("s1", "First")];
		h.ideas = [plan("Only", "s1")];
		h.pathname = "/projects/app/planning/chats/s1";
		const { client } = show(<PlanningChatList projectId="app" />);
		await screen.findByRole("button", { name: /^Only/ });
		h.failIdeas = true;
		await client.invalidateQueries();
		expect(await screen.findByRole("alert")).toHaveTextContent("Couldn’t load the plans");
		expect(screen.getByRole("button", { name: /^Only/ })).toBeInTheDocument();
	});

	it("lays the options over what they replace, so the name keeps the room and hovering moves nothing", async () => {
		h.chats = [chat("s1", "First"), chat("s2", "Empty")];
		h.ideas = [plan("Only", "s1")];
		h.pathname = "/projects/app/planning/chats/s1";
		show(<PlanningChatList projectId="app" />);
		for (const name of ["Options for First", "Options for Only"]) {
			const options = await screen.findByRole("button", { name });
			// Over the row, not in it; and out of the pointer's way while unseen.
			expect(options).toHaveClass("absolute", "opacity-0", "pointer-events-none");
			expect(options).toHaveClass("group-hover/row:opacity-100", "group-hover/row:pointer-events-auto");
			expect(options).toHaveClass("group-data-[focus-visible-within]/row:opacity-100", "aria-expanded:opacity-100", "z-10");
		}
		// The count and the steps fade under them; the arrow stays.
		const toggle = screen.getByRole("button", { name: /^Plans of First/ });
		for (const fade of [
			toggle.querySelector("[data-row-fade]"),
			screen.getByRole("button", { name: /^Only/ }).querySelector("[data-row-fade]"),
		]) {
			expect(fade).toHaveClass("group-hover/row:opacity-0", "group-data-[focus-visible-within]/row:opacity-0");
			expect(fade).toHaveClass("group-hover/row:pointer-events-none", "group-data-[menu-open]/row:opacity-0");
		}
		expect(toggle.querySelectorAll("[data-row-fade] svg")).toHaveLength(1);
		expect(toggle.querySelectorAll("svg")).toHaveLength(2);
		// With no plans there is nothing to lie over: only the options keep room.
		const alone = screen.getByRole("button", { name: "Options for Empty" });
		expect(alone).toHaveClass("opacity-0", "pointer-events-none");
		expect(alone).not.toHaveClass("absolute");
	});

	it("unfolds the plans with a disclosure, not an action button", async () => {
		h.chats = [chat("s1", "First")];
		h.ideas = [plan("Only", "s1")];
		h.pathname = "/projects/app/planning/chats/s1";
		show(<PlanningChatList projectId="app" />);
		const toggle = await screen.findByRole("button", { name: /^Plans of First/ });
		expect(toggle).toHaveAttribute("aria-expanded", "true");
		// No press scaling and no fill that stays on while unfolded.
		expect(toggle.className).not.toMatch(/active:scale|aria-expanded:|group\/button/);
		expect(toggle).toHaveClass("focus-visible:outline-2");
	});

	it("marks the row while its menu is open, without group-has selectors", async () => {
		h.chats = [chat("s1", "First")];
		h.ideas = [plan("Only", "s1")];
		h.pathname = "/projects/app/planning/chats/s1";
		const user = userEvent.setup();
		show(<PlanningChatList projectId="app" />);
		for (const name of ["Options for First", "Options for Only"]) {
			const options = await screen.findByRole("button", { name });
			const row = options.closest("[class*='group/row']")!;
			expect(row).not.toHaveAttribute("data-menu-open");
			expect(row.innerHTML + row.className).not.toContain("group-has-");
			await user.click(options);
			expect(row).toHaveAttribute("data-menu-open", "true");
			await user.keyboard("{Escape}");
			await waitFor(() => expect(row).not.toHaveAttribute("data-menu-open"));
		}
	});

	it("reaches the unseen options by keyboard", async () => {
		h.chats = [chat("s1", "First")];
		h.ideas = [plan("Only", "s1")];
		h.pathname = "/projects/app/planning/chats/s1";
		const user = userEvent.setup();
		show(<PlanningChatList projectId="app" />);
		const name = await screen.findByRole("button", { name: /^First/ });
		name.focus();
		await user.tab();
		expect(screen.getByRole("button", { name: "Options for First" })).toHaveFocus();
	});

	it("sets Delete apart from the other actions in every menu", async () => {
		h.chats = [chat("s1", "First"), chat("s2", "Second", { implemented: true, closed: true, status: "closed" })];
		h.ideas = [plan("Built", "s1", "done")];
		h.pathname = "/projects/app/planning/chats/s1";
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		await list();
		for (const name of ["Options for Built", "Options for First", "Options for Second"]) {
			await user.click(await screen.findByRole("button", { name }));
			const remove = screen.getByRole("menuitem", { name: /^Delete/ });
			expect(remove.previousElementSibling, name).toHaveAttribute("role", "separator");
			expect(screen.getAllByRole("separator"), name).toHaveLength(1);
			await user.keyboard("{Escape}");
		}
	});

	it("leaves no empty row for a new chat, and one list for every state", async () => {
		h.chats = [chat("s1", "First"), chat("s2", "Second", { closed: true, status: "closed" })];
		h.pathname = "/projects/app/planning/new";
		show(<PlanningChatList projectId="app" />);
		const region = await list();
		expect(within(region).getAllByRole("listitem")).toHaveLength(2);
		expect(screen.queryByText("New chat", { selector: "li *" })).not.toBeInTheDocument();
		expect(screen.getAllByRole("region")).toHaveLength(1);
	});

	it("shows that the agent is working", async () => {
		h.chats = [chat("s1", "First", { status: "working" })];
		show(<PlanningChatList projectId="app" />);
		await list();
		expect(screen.getByRole("img", { name: "Working" })).toBeInTheDocument();
	});

	it("animates the plans in, and not with reduced motion", async () => {
		h.chats = [chat("s1", "First")];
		h.ideas = [plan("Only", "s1")];
		const user = userEvent.setup();
		h.reducedMotion = true;
		const still = show(<PlanningChatList projectId="app" />);
		await list();
		await user.click(await screen.findByRole("button", { name: /^Plans of First/ }));
		expect(h.from).not.toHaveBeenCalled();
		still.unmount();

		h.reducedMotion = false;
		show(<PlanningChatList projectId="app" />);
		await list();
		await user.click(await screen.findByRole("button", { name: /^Plans of First/ }));
		expect(h.from).toHaveBeenCalled();
	});

	it("is usable from the keyboard, with a name and help on the icon button", async () => {
		h.chats = three;
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		await list();
		await user.tab();
		expect(screen.getByRole("button", { name: /New chat/ })).toHaveFocus();
		await user.keyboard("{Enter}");
		expect(h.navigate).toHaveBeenCalledWith({ to: "/projects/$projectId/planning/new", params: { projectId: "app" } });
		await user.tab();
		await user.tab();
		await user.tab();
		expect(screen.getByRole("button", { name: "Options for First" })).toHaveFocus();
		expect(await screen.findByRole("tooltip")).toHaveTextContent("Options");
	});

	it("renames a chat from its menu and lists the new name", async () => {
		h.chats = [chat("s1", "First")];
		h.patch.mockImplementation(async () => {
			h.chats = [chat("s1", "Pricing")];
			return { data: {} };
		});
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		await user.click(await screen.findByRole("button", { name: "Options for First" }));
		await user.click(screen.getByRole("menuitem", { name: "Rename chat" }));
		const field = await screen.findByRole("textbox", { name: "Chat name" });
		await user.clear(field);
		await user.type(field, "Pricing{Enter}");
		expect(h.patch).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}", { params: { path: { sessionId: "s1" } }, body: { displayName: "Pricing" } });
		await screen.findByRole("button", { name: /Pricing.*Chat with/ });
	});

	it("says plans are kept before deleting a chat", async () => {
		h.chats = [chat("s1", "First", { closed: true, status: "closed" })];
		show(<PlanningChatList projectId="app" />);
		const user = userEvent.setup();
		await user.click(await screen.findByRole("button", { name: "Options for First" }));
		await user.click(screen.getByRole("menuitem", { name: "Delete chat" }));
		const dialog = await screen.findByRole("dialog", { name: "Delete “First”?" });
		expect(dialog).toHaveTextContent("Its plans are kept.");
		expect(h.del).not.toHaveBeenCalled();
		await user.click(within(dialog).getByRole("button", { name: "Delete" }));
		await waitFor(() => expect(h.del).toHaveBeenCalledWith("/api/v1/sessions/{sessionId}", { params: { path: { sessionId: "s1" } } }));
	});

	it("shows loading, then an empty list", async () => {
		h.holdReads = true;
		const { unmount } = show(<PlanningChatList projectId="app" />);
		expect(screen.getByRole("status")).toHaveTextContent("Loading…");
		unmount();
		h.holdReads = false;
		show(<PlanningChatList projectId="app" />);
		expect(await screen.findByText("No chats yet")).toBeInTheDocument();
		expect(screen.getByRole("button", { name: /All plans/ })).toHaveTextContent("0");
	});

	it("offers to retry when the chats cannot be read", async () => {
		h.failReads = true;
		show(<PlanningChatList projectId="app" />);
		expect(await screen.findByRole("alert")).toHaveTextContent("Couldn’t load the chats");
		h.failReads = false;
		h.chats = [chat("s1", "First")];
		await userEvent.setup().click(screen.getByRole("button", { name: "Retry" }));
		await screen.findByRole("button", { name: /^First/ });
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
