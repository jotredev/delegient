// Ordering the idea wall by dragging. jsdom has no layout: the wall gets a
// width, each card a height, and a card sits where the wall's styles put it.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@/components/ui/tooltip";

const h = vi.hoisted(() => ({
	ideas: [] as Array<Record<string, unknown>>,
	navigate: vi.fn(),
	post: vi.fn(),
	put: vi.fn(),
	toast: vi.fn(),
}));

vi.mock("../../lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../lib/api-client")>()),
	apiClient: {
		GET: vi.fn(async () => ({ data: { ideas: h.ideas } })),
		POST: h.post,
		PUT: h.put,
		DELETE: vi.fn(async () => ({ data: {} })),
		PATCH: vi.fn(async () => ({ data: {} })),
	},
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
	...(await importOriginal<typeof import("@tanstack/react-router")>()),
	useNavigate: () => h.navigate,
}));
vi.mock("../../stores/ui-store", () => ({ useUiStore: { getState: () => ({ showGlobalToast: h.toast }) } }));
vi.mock("./IdeaLaunchActions", () => ({
	IdeaLaunchActions: () => (
		<>
			<button type="button">Create issue</button>
			<button type="button">Launch</button>
		</>
	),
}));

import { IdeasWall } from "./IdeasWall";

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

const animate = vi.fn(() => ({ cancel: () => {}, onfinish: null, finished: Promise.resolve() }));
let reduced = false;

/** One column unless a test widens the wall. */
let wallWidth = 240;
let resized: () => void = () => {};
/** 90px, unless a title says how tall it is. */
const heights: Record<string, number> = {};
const isCard = (element: Element) => element.hasAttribute("data-idea-id");
const columnWidth = () => {
	const columns = Math.max(1, Math.floor((wallWidth + 12) / 252));
	return (wallWidth - (columns - 1) * 12) / columns;
};
const left = (card: HTMLElement) => Number(/^calc\((\d+) \*/.exec(card.style.left)?.[1] ?? 0) * (columnWidth() + 12);
const top = (card: HTMLElement) => parseFloat(card.style.top) || 0;
const height = (card: Element) => heights[card.getAttribute("data-idea-id")!] ?? 90;

beforeEach(() => {
	h.ideas = [idea("A"), idea("B"), idea("C")];
	h.navigate.mockReset();
	h.post.mockReset().mockResolvedValue({ data: {} });
	h.toast.mockReset();
	animate.mockClear();
	reduced = false;
	wallWidth = 240;
	for (const id of Object.keys(heights)) delete heights[id];
	vi.stubGlobal(
		"ResizeObserver",
		class {
			constructor(callback: () => void) {
				resized = callback;
			}
			observe() {}
			unobserve() {}
			disconnect() {}
		},
	);
	// The daemon saves what it is told.
	h.put.mockReset().mockImplementation(async (_path, { params, body }) => {
		const moved = h.ideas.find((candidate) => candidate.id === params.path.ideaId)!;
		const rest = h.ideas.filter((candidate) => candidate !== moved);
		const anchor = rest.findIndex((candidate) => candidate.id === (body.afterIdeaId ?? body.beforeIdeaId));
		rest.splice(body.afterIdeaId ? anchor + 1 : anchor, 0, moved);
		h.ideas = rest;
		return { data: undefined };
	});
	window.matchMedia = vi.fn((query: string) => ({
		matches: reduced && query.includes("reduced-motion"),
		media: query,
		addEventListener: () => {},
		removeEventListener: () => {},
		addListener: () => {},
		removeListener: () => {},
		onchange: null,
		dispatchEvent: () => false,
	}));
	HTMLElement.prototype.animate = animate as unknown as typeof HTMLElement.prototype.animate;
	Object.defineProperties(HTMLElement.prototype, {
		clientWidth: { configurable: true, get: () => wallWidth },
		offsetLeft: {
			configurable: true,
			get(this: HTMLElement) {
				return left(this);
			},
		},
		offsetTop: {
			configurable: true,
			get(this: HTMLElement) {
				return top(this);
			},
		},
		offsetHeight: {
			configurable: true,
			get(this: HTMLElement) {
				return isCard(this) ? height(this) : 0;
			},
		},
	});
	vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
		if (!isCard(this)) return new DOMRect();
		const card = this as HTMLElement;
		return new DOMRect(left(card), top(card), columnWidth(), height(card));
	});
});

afterEach(async () => {
	// Put down anything still carried, and let dnd-kit stop swallowing clicks.
	if (document.querySelector("[data-drag-ghost]")) await press("Escape");
	await new Promise((resolve) => setTimeout(resolve, 60));
	cleanup();
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
	for (const name of ["clientWidth", "offsetLeft", "offsetTop", "offsetHeight", "animate"]) Reflect.deleteProperty(HTMLElement.prototype, name);
});

function show() {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
	render(
		<QueryClientProvider client={client}>
			<TooltipProvider>
				<IdeasWall projectId="app" />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return { client, user: userEvent.setup() };
}

const card = (title: string) => screen.getByRole("group", { name: title });
const order = () =>
	screen
		.getAllByRole("group")
		.filter((element) => element.hasAttribute("data-idea-id"))
		.map((element) => element.getAttribute("data-idea-id"))
		.join(" ");
const announced = () => document.querySelector("[aria-live='assertive']")!.textContent;
// dnd-kit starts listening for keys on the next tick.
const tick = () => act(() => new Promise((resolve) => setTimeout(resolve, 0)));

async function press(key: string) {
	fireEvent.keyDown(document.activeElement!, { code: key, key: key === "Space" ? " " : key });
	await tick();
}

async function carry(title: string, ...keys: string[]) {
	card(title).focus();
	for (const key of ["Space", ...keys]) await press(key);
}

const pointer = (type: "pointerdown" | "pointermove" | "pointerup", target: Element | Document, y: number, x = 100) =>
	fireEvent(target, Object.assign(new MouseEvent(type, { bubbles: true, cancelable: true, clientX: x, clientY: y, button: 0 }), { isPrimary: true }));

const seven = ["1", "2", "3", "4", "5", "6", "7"];
const tall: Record<string, number> = { "1": 300, "2": 100, "3": 120, "4": 80, "5": 200, "6": 90, "7": 110 };
/** Every card's column and top, in priority order. */
const places = () =>
	[...document.querySelectorAll<HTMLElement>("[data-idea-id]")].map(
		(element) => `${element.dataset.ideaId}@${Math.round(left(element) / (columnWidth() + 12))}:${top(element)}`,
	);

describe("the wall reads by rows", () => {
	beforeEach(() => {
		h.ideas = seven.map((id) => idea(id));
		Object.assign(heights, tall);
	});

	it.each([
		[1, 240, ["1@0:0", "2@0:312", "3@0:424", "4@0:556", "5@0:648", "6@0:860", "7@0:962"]],
		[2, 492, ["1@0:0", "2@1:0", "3@0:312", "4@1:112", "5@0:444", "6@1:204", "7@0:656"]],
		[3, 744, ["1@0:0", "2@1:0", "3@2:0", "4@0:312", "5@1:112", "6@2:132", "7@0:404"]],
	])("deals seven ideas to %i columns in turn, whatever their heights", async (_columns, width, expected) => {
		wallWidth = width;
		show();
		await screen.findByRole("group", { name: "7" });
		expect(places()).toEqual(expected);
		expect(order()).toBe("1 2 3 4 5 6 7");
	});

	it("deals again when the width changes, keeping the order", async () => {
		wallWidth = 744;
		show();
		await screen.findByRole("group", { name: "7" });
		wallWidth = 492;
		act(() => resized());
		await waitFor(() => expect(places()[2]).toBe("3@0:312"));
		expect(order()).toBe("1 2 3 4 5 6 7");
	});

	it("moves by one sideways and by a row up and down", async () => {
		wallWidth = 744;
		show();
		await screen.findByRole("group", { name: "7" });
		await carry("7", "ArrowUp");
		expect(order()).toBe("1 2 3 7 4 5 6");
		await press("ArrowLeft");
		expect(order()).toBe("1 2 7 3 4 5 6");
		await press("ArrowDown");
		expect(order()).toBe("1 2 3 4 5 7 6");
		expect(announced()).toBe("“7” moved to position 6 of 7.");
		await press("ArrowRight");
		expect(order()).toBe("1 2 3 4 5 6 7");
	});

	it("leaves the order on screen after a drag from one column to another", async () => {
		wallWidth = 492;
		show();
		await screen.findByRole("group", { name: "7" });
		// Lift 1 at the head of the first column and rest it at the head of the second.
		pointer("pointerdown", card("1"), 40, 100);
		pointer("pointermove", document, 50, 110);
		await tick();
		pointer("pointermove", document, 40, 370);
		expect(order()).toBe("2 1 3 4 5 6 7");
		// The gap is under the pointer, and resting there changes nothing more.
		expect(places()[1]).toBe("1@1:0");
		pointer("pointermove", document, 41, 371);
		expect(order()).toBe("2 1 3 4 5 6 7");
		const seen = places();
		pointer("pointerup", document, 41, 371);
		await waitFor(() => expect(h.put).toHaveBeenCalledTimes(1));
		expect(h.put.mock.calls[0][1].body).toEqual({ afterIdeaId: "2" });
		expect(places()).toEqual(seen);
	});

	it("deals the done ideas the same way", async () => {
		wallWidth = 492;
		h.ideas = seven.map((id) => idea(id, { status: "done" }));
		const { user } = show();
		await user.click(await screen.findByRole("button", { name: /done/i }));
		expect(places().slice(0, 4)).toEqual(["1@0:0", "2@1:0", "3@0:312", "4@1:112"]);
	});
});

describe("ordering ideas with the keyboard", () => {
	it("lifts, moves and drops with focus on the card, announcing each step", async () => {
		show();
		await screen.findByRole("group", { name: "C" });
		expect(card("C")).toHaveAttribute("aria-roledescription", "Sortable idea");
		expect(card("C")).toHaveAccessibleDescription(/press Space/);
		await carry("C");
		expect(announced()).toBe("Picked up “C”, position 3 of 3.");
		await press("ArrowUp");
		await press("ArrowUp");
		expect(announced()).toBe("“C” moved to position 1 of 3.");
		expect(order()).toBe("C A B");
		expect(h.put).not.toHaveBeenCalled();
		await press("Space");
		expect(announced()).toBe("“C” dropped at position 1 of 3.");
		expect(card("C")).toHaveFocus();
		await waitFor(() =>
			expect(h.put).toHaveBeenCalledWith("/api/v1/planning/ideas/{ideaId}/position", {
				params: { path: { ideaId: "C" } },
				body: { beforeIdeaId: "A" },
			}),
		);
		expect(h.put).toHaveBeenCalledTimes(1);
		expect(order()).toBe("C A B");
	});

	it("goes back on Escape and saves nothing", async () => {
		show();
		await screen.findByRole("group", { name: "A" });
		await carry("A", "ArrowDown");
		expect(order()).toBe("B A C");
		await press("Escape");
		expect(order()).toBe("A B C");
		expect(announced()).toBe("Cancelled. “A” is back at position 1 of 3.");
		expect(h.put).not.toHaveBeenCalled();
	});

	it("leaves Enter to the card's buttons", async () => {
		const { user } = show();
		const open = await screen.findByRole("button", { name: "Open the document of A" });
		open.focus();
		await user.keyboard("{Enter}");
		expect(h.navigate).toHaveBeenCalledTimes(1);
		expect(announced()).toBe("");
	});
});

describe("dragging ideas with the pointer", () => {
	it("moves the others out of the way while carried and saves on release", async () => {
		show();
		await screen.findByRole("group", { name: "A" });
		pointer("pointerdown", card("A"), 40);
		pointer("pointermove", document, 60);
		await tick();
		pointer("pointermove", window.document, 240);
		expect(order()).toBe("B C A");
		pointer("pointerup", document, 240);
		await waitFor(() => expect(h.put).toHaveBeenCalledTimes(1));
		expect(h.put.mock.calls[0][1]).toEqual({ params: { path: { ideaId: "A" } }, body: { afterIdeaId: "C" } });
		expect(order()).toBe("B C A");
	});

	it("still opens, answers and shows the menu on a press that does not move", async () => {
		h.ideas = [idea("A", { status: "needs_you", questions: [{ id: "q1", text: "Where?", options: ["Here"] }] }), idea("B")];
		const { user } = show();
		await user.click(await screen.findByRole("button", { name: "Open the document of A" }));
		expect(h.navigate).toHaveBeenCalledTimes(1);
		await user.click(screen.getByRole("button", { name: "Here" }));
		expect(h.post).toHaveBeenCalledTimes(1);
		await user.click(screen.getByRole("button", { name: "Options for B" }));
		expect(await screen.findByRole("menuitem", { name: "Mark as done" })).toBeInTheDocument();
		// The menu is drawn outside the card: pressing in it never picks the card up.
		pointer("pointerdown", screen.getByRole("menu"), 140);
		pointer("pointermove", document, 20);
		await tick();
		expect(document.querySelector("[data-drag-ghost]")).toBeNull();
		expect(h.put).not.toHaveBeenCalled();
	});

	it("never picks a card up from one of its buttons, even if the pointer slips", async () => {
		h.ideas = [idea("A", { status: "ready", questions: [{ id: "q1", text: "Where?", options: ["Here"] }] }), idea("B")];
		show();
		await screen.findByRole("group", { name: "A" });
		for (const name of ["Here", "Open the document of A", "Options for A", "Create issue", "Launch"]) {
			pointer("pointerdown", screen.getByRole("button", { name }), 40);
			pointer("pointermove", document, 240);
			await tick();
			expect(document.querySelector("[data-drag-ghost]"), name).toBeNull();
			pointer("pointerup", document, 240);
		}
		expect(h.put).not.toHaveBeenCalled();
	});

	it("leaves a drag inside a text field to the text", async () => {
		h.ideas = [idea("A", { status: "needs_you", questions: [{ id: "q1", text: "Why?", options: [] }] }), idea("B")];
		show();
		const field = await screen.findByRole("textbox");
		pointer("pointerdown", field, 40);
		pointer("pointermove", document, 140);
		await tick();
		expect(document.querySelector("[data-drag-ghost]")).toBeNull();
	});

	it("keeps going when ideas appear, change or are deleted mid-drag", async () => {
		const { client } = show();
		await screen.findByRole("group", { name: "A" });
		pointer("pointerdown", card("C"), 240);
		pointer("pointermove", document, 220);
		await tick();
		pointer("pointermove", document, 40);
		expect(order()).toBe("C A B");
		h.ideas = [idea("A"), idea("C", { title: "C", summary: "edited" }), idea("D")];
		await act(() => client.invalidateQueries());
		await waitFor(() => expect(order()).toBe("C A D"));
		pointer("pointerup", document, 40);
		await waitFor(() => expect(h.put).toHaveBeenCalledTimes(1));
		expect(h.put.mock.calls[0][1].body).toEqual({ beforeIdeaId: "A" });
		expect(h.toast).not.toHaveBeenCalled();
	});

	it("saves nothing when the carried idea is deleted", async () => {
		const { client } = show();
		await screen.findByRole("group", { name: "A" });
		await carry("C", "ArrowUp");
		h.ideas = [idea("A"), idea("B")];
		await act(() => client.invalidateQueries());
		await waitFor(() => expect(order()).toBe("A B"));
		await press("Space");
		expect(h.put).not.toHaveBeenCalled();
	});
});

describe("filters", () => {
	it("keeps a queued plan under In progress", async () => {
		h.ideas = [idea("waiting", { status: "queued" }), idea("working", { status: "running" }), idea("rest")];
		const { user } = show();
		await user.click(await screen.findByRole("radio", { name: /In progress/ }));
		expect(order()).toBe("waiting working");
		expect(screen.getByRole("radio", { name: /In progress/ })).toHaveTextContent("2");
	});
});

describe("saving the order", () => {
	it("orders what a filter shows, next to a visible idea", async () => {
		h.ideas = [idea("A", { status: "ready" }), idea("hidden"), idea("B", { status: "ready" })];
		const { user } = show();
		await user.click(await screen.findByRole("radio", { name: /Ready/ }));
		await carry("B", "ArrowUp", "Space");
		await waitFor(() => expect(h.put).toHaveBeenCalledTimes(1));
		expect(h.put.mock.calls[0][1].body).toEqual({ beforeIdeaId: "A" });
		await user.click(screen.getByRole("radio", { name: /All/ }));
		expect(order()).toBe("B A hidden");
	});

	it("saves one change after another and never moves a card on confirmation", async () => {
		const saves: Array<() => void> = [];
		const save = h.put.getMockImplementation()!;
		h.put.mockImplementation((path, init) => new Promise((resolve) => saves.push(() => resolve(save(path, init)))));
		const { client } = show();
		await screen.findByRole("group", { name: "A" });
		await carry("C", "ArrowUp", "ArrowUp", "Space");
		await carry("B", "ArrowUp", "Space");
		expect(order()).toBe("C B A");
		expect(saves).toHaveLength(1);
		// A read before either save lands still has the old order.
		await act(() => client.invalidateQueries());
		expect(order()).toBe("C B A");
		const nodes = [card("C"), card("B"), card("A")];
		animate.mockClear();
		await act(async () => saves[0]());
		await waitFor(() => expect(saves).toHaveLength(2));
		expect(order()).toBe("C B A");
		await act(async () => saves[1]());
		await waitFor(() => expect(client.isFetching()).toBe(0));
		await tick();
		expect(order()).toBe("C B A");
		expect([card("C"), card("B"), card("A")]).toEqual(nodes);
		expect(animate).not.toHaveBeenCalled();
	});

	it("puts the card back and says so when the save fails", async () => {
		h.put.mockResolvedValue({ error: { code: "INTERNAL", message: "boom" } });
		show();
		await screen.findByRole("group", { name: "A" });
		await carry("C", "ArrowUp", "ArrowUp", "Space");
		await waitFor(() => expect(h.toast).toHaveBeenCalledWith("Could not save the order."));
		await waitFor(() => expect(order()).toBe("A B C"));
	});

	it("keeps the second change when the first one fails", async () => {
		const save = h.put.getMockImplementation()!;
		h.put.mockImplementationOnce(async () => ({ error: { code: "INTERNAL", message: "boom" } })).mockImplementation(save);
		show();
		await screen.findByRole("group", { name: "A" });
		await carry("C", "ArrowUp", "ArrowUp", "Space");
		await carry("B", "ArrowUp", "Space");
		await waitFor(() => expect(h.put).toHaveBeenCalledTimes(2));
		// What the daemon holds: only B moved, before A.
		await waitFor(() => expect(order()).toBe("B A C"));
		expect(h.toast).toHaveBeenCalledTimes(1);
	});
});

describe("motion", () => {
	it("glides the cards that change place", async () => {
		show();
		await screen.findByRole("group", { name: "A" });
		await carry("A", "ArrowDown");
		expect(animate).toHaveBeenCalledWith(
			[{ transform: "translate(0px, -102px)" }, { transform: "translate(0px, 0px)" }],
			expect.objectContaining({ duration: 220 }),
		);
	});

	it("reorders without any animation when the system asks to reduce motion", async () => {
		reduced = true;
		show();
		await screen.findByRole("group", { name: "A" });
		await carry("A", "ArrowDown");
		expect(order()).toBe("B A C");
		expect(within(document.body.querySelector<HTMLElement>("[data-drag-ghost]")!).getByText("A")).toBeInTheDocument();
		await press("Space");
		await waitFor(() => expect(h.put).toHaveBeenCalledTimes(1));
		expect(animate).not.toHaveBeenCalled();
	});
});
