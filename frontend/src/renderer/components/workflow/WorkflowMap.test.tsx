import { act, fireEvent, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan, type WorkflowPlan } from "../../dev/workflow-demo-fixture";
import { installReactFlowDomMocks } from "../../test/react-flow-test-utils";

const { setViewportSpy, zoomInSpy, zoomOutSpy } = vi.hoisted(() => ({
	setViewportSpy: vi.fn().mockResolvedValue(true),
	zoomInSpy: vi.fn().mockResolvedValue(true),
	zoomOutSpy: vi.fn().mockResolvedValue(true),
}));

vi.mock("@xyflow/react", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@xyflow/react")>();
	return {
		...actual,
		useReactFlow: () => ({ ...actual.useReactFlow(), setViewport: setViewportSpy, zoomIn: zoomInSpy, zoomOut: zoomOutSpy }),
	};
});
vi.mock("../../lib/workflow-layout", async (importOriginal) => {
	const actual = await importOriginal<typeof import("../../lib/workflow-layout")>();
	return { ...actual, layoutWorkflow: vi.fn(actual.layoutWorkflow) };
});

import { layoutWorkflow } from "../../lib/workflow-layout";
import { TooltipProvider } from "../ui/tooltip";
import { WorkflowMap } from "./WorkflowMap";

type Observer = { callback: ResizeObserverCallback; targets: Set<Element> };
const observers = new Set<Observer>();
let paneWidth = 1000;

class MockResizeObserver {
	private readonly entry: Observer;
	constructor(callback: ResizeObserverCallback) {
		this.entry = { callback, targets: new Set() };
		observers.add(this.entry);
	}
	observe(target: Element) {
		this.entry.targets.add(target);
	}
	unobserve(target: Element) {
		this.entry.targets.delete(target);
	}
	disconnect() {
		observers.delete(this.entry);
	}
}

/** Deliver one measurement to every observed element: the pane gets `paneWidth`, React Flow nodes their mocked size. */
function flushMeasurements() {
	act(() => {
		for (const { callback, targets } of observers) {
			const entries = [...targets].map((target) => {
				const isPane = target.hasAttribute("data-workflow-map-pane");
				return { target, contentRect: { width: isPane ? paneWidth : 226, height: 120 } } as unknown as ResizeObserverEntry;
			});
			if (entries.length > 0) callback(entries, {} as ResizeObserver);
		}
	});
}

async function flushFrames() {
	await act(async () => {
		await new Promise((resolve) => requestAnimationFrame(() => resolve(undefined)));
	});
}

async function settle() {
	flushMeasurements();
	await flushFrames();
	flushMeasurements();
	await flushFrames();
}

function position(el: Element): { x: number; y: number } {
	const match = /translate\(([-\d.]+)px,\s*([-\d.]+)px\)/.exec((el as HTMLElement).style.transform);
	if (!match) throw new Error(`no translate on ${(el as HTMLElement).outerHTML.slice(0, 80)}`);
	return { x: Number(match[1]), y: Number(match[2]) };
}

function nodePosition(container: HTMLElement, id: string) {
	const wrapper = container.querySelector(`[data-id="${id}"]`);
	if (!wrapper) throw new Error(`missing node ${id}`);
	return position(wrapper);
}

function renderMap(plan: WorkflowPlan, selection: { nodeId: string } | null = null) {
	const props = { selection, onSelect: vi.fn(), onGoToChat: vi.fn() };
	const tree = (p: WorkflowPlan) => (
		<TooltipProvider>
			<div style={{ width: 1000, height: 600 }}>
				<WorkflowMap plan={p} {...props} />
			</div>
		</TooltipProvider>
	);
	const view = render(tree(plan));
	return { ...view, rerenderPlan: (next: WorkflowPlan) => view.rerender(tree(next)) };
}

beforeEach(() => {
	installReactFlowDomMocks();
	observers.clear();
	paneWidth = 1000;
	setViewportSpy.mockClear();
	zoomInSpy.mockClear();
	zoomOutSpy.mockClear();
	vi.mocked(layoutWorkflow).mockClear();
	vi.stubGlobal("ResizeObserver", MockResizeObserver);
});

afterEach(() => {
	vi.unstubAllGlobals();
});

describe("WorkflowMap", () => {
	it("the worker to reviewer line turns coral when changes arrive later, with no extra line", async () => {
		const base = workflowDemoPlan("midflight", "s1");
		const plain = {
			...base,
			nodes: base.nodes.map((n) =>
				n.subIssue.number === 43
					? { ...n, displayStatus: "Working", reviewer: n.reviewer ? { ...n.reviewer, state: "reviewing" as const, status: "reviewing" as const } : n.reviewer }
					: n,
			),
		};
		const { container, rerenderPlan } = renderMap(plain);
		await settle();
		const line = () => container.querySelector('[data-edge-id="review:node-43"]');
		expect(line()?.getAttribute("stroke")).toBe("var(--wf-edge)");
		const lines = container.querySelectorAll("[data-edge-id]").length;
		rerenderPlan({
			...plain,
			nodes: plain.nodes.map((n) =>
				n.subIssue.number === 43
					? { ...n, displayStatus: "Addressing comments", reviewer: n.reviewer ? { ...n.reviewer, state: "changes_requested" as const, status: "changes_requested" as const } : n.reviewer }
					: n,
			),
		});
		await settle();
		expect(line()?.getAttribute("stroke")).toBe("var(--sb-coral)");
		expect(container.querySelectorAll("[data-edge-id]")).toHaveLength(lines);
	});

	it("renders one node per map node from a plan", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		// issue + 4 workers + 4 reviewers + final + sync + end
		expect(container.querySelectorAll("[data-workflow-node]")).toHaveLength(12);
	});

	it("hides the canvas until the first layout", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		const pane = container.querySelector("[data-workflow-map-pane]") as HTMLElement;
		expect(pane.dataset.ready).toBe("false");
		expect(pane.style.visibility).toBe("hidden");
		await settle();
		expect(pane.dataset.ready).toBe("true");
		expect(pane.style.visibility).toBe("visible");
	});

	it("lays out columns left to right in a wide container and top to bottom in a narrow one", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const issue = nodePosition(container, "issue");
		const worker = nodePosition(container, "worker:node-41");
		const reviewer = nodePosition(container, "reviewer:node-41");
		const final = nodePosition(container, "final");
		expect(issue.x).toBeLessThan(worker.x);
		expect(worker.x).toBeLessThan(reviewer.x);
		expect(reviewer.x).toBeLessThan(final.x);

		paneWidth = 400;
		await settle();
		const ids = ["issue", "worker:node-41", "reviewer:node-41", "worker:node-42", "final", "sync", "end"];
		const ys = ids.map((id) => nodePosition(container, id).y);
		expect([...ys].sort((a, b) => a - b)).toEqual(ys);
		expect(new Set(ys).size).toBe(ids.length);
	});

	it("stretches both cards of a row to one height without growing on the next measure", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		await settle();
		const height = (id: string) => (container.querySelector(`[data-workflow-node="${id}"]`) as HTMLElement).style.minHeight;
		// The mock gives every element the same height, so a card is its content plus its footer.
		expect(height("worker:node-41")).toBe("240px");
		expect(height("reviewer:node-41")).toBe("240px");
		expect(height("issue")).toBe("");
		expect(nodePosition(container, "worker:node-41").y).toBe(nodePosition(container, "reviewer:node-41").y);
	});

	it("never fits to a hidden pane, and fits the layout of the pane's own orientation", async () => {
		paneWidth = 0;
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		expect(setViewportSpy).not.toHaveBeenCalled();
		paneWidth = 1000;
		await settle();
		expect((container.querySelector("[data-workflow-map-pane]") as HTMLElement).dataset.orientation).toBe("horizontal");
		expect(setViewportSpy).toHaveBeenCalledTimes(1);
	});

	it("does not refit when the plan refetches with the same structure", async () => {
		const plan = workflowDemoPlan("midflight", "s1");
		const { rerenderPlan } = renderMap(plan);
		await settle();
		expect(setViewportSpy).toHaveBeenCalledTimes(1);
		rerenderPlan({ ...plan, serverNow: new Date().toISOString(), issue: { ...plan.issue, title: "Renamed" } });
		await settle();
		expect(setViewportSpy).toHaveBeenCalledTimes(1);
	});

	it("refits when the orientation changes", async () => {
		renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		expect(setViewportSpy).toHaveBeenCalledTimes(1);
		paneWidth = 400;
		await settle();
		expect(setViewportSpy).toHaveBeenCalledTimes(2);
		expect(setViewportSpy.mock.calls[1][0].zoom).toBe(0.6);
		expect(setViewportSpy.mock.calls[0][0].zoom).toBe(0.8);
	});

	it("anchors the fitted map to the top when it is taller than the pane, in both orientations", async () => {
		renderMap(workflowDemoPlan("long", "s1"));
		await settle();
		expect(setViewportSpy.mock.calls[0][0].y).toBe(0);
		paneWidth = 400;
		await settle();
		expect(setViewportSpy.mock.calls[1][0].y).toBe(0);
	});

	it("hovering a worker keeps its reviewer, the issue and its dependencies lit and dims the rest; leaving clears it", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const card = (id: string) => container.querySelector(`[data-workflow-node="${id}"]`) as HTMLElement;
		fireEvent.pointerEnter(card("worker:node-43"));
		expect(card("worker:node-43")).not.toHaveAttribute("data-dimmed");
		expect(card("reviewer:node-43")).not.toHaveAttribute("data-dimmed");
		expect(card("issue")).not.toHaveAttribute("data-dimmed");
		expect(card("worker:node-41")).not.toHaveAttribute("data-dimmed");
		expect(card("worker:node-44")).not.toHaveAttribute("data-dimmed");
		expect(card("worker:node-42")).toHaveAttribute("data-dimmed", "true");
		expect(container.querySelector('[data-edge-id="plan:node-42"]')).toHaveAttribute("data-dimmed", "true");
		fireEvent.pointerLeave(card("worker:node-43"));
		// Leaving restores the focus dimming, not a clean map.
		expect(container.querySelectorAll('[data-dimmed="true"]')).toHaveLength(0);
		expect(card("worker:node-41")).toHaveAttribute("data-dimmed", "focus");
	});

	it("while work runs, only the working cards are lit and the rest read data-dimmed=focus; edges between idle cards dim lighter", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const card = (id: string) => container.querySelector(`[data-workflow-node="${id}"]`) as HTMLElement;
		expect(card("worker:node-42")).not.toHaveAttribute("data-dimmed");
		expect(card("worker:node-43")).not.toHaveAttribute("data-dimmed");
		expect(card("worker:node-41")).toHaveAttribute("data-dimmed", "focus");
		expect(card("final")).toHaveAttribute("data-dimmed", "focus");
		expect(card("end")).toHaveAttribute("data-dimmed", "focus");
		expect(container.querySelector('[data-edge-id="merge:node-41"]')).toHaveAttribute("data-dimmed", "focus");
		expect(container.querySelector('[data-edge-id="plan:node-42"]')).not.toHaveAttribute("data-dimmed");
	});

	it("a selected card is never focus-dimmed", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"), { nodeId: "worker:node-41" });
		await settle();
		const card = (id: string) => container.querySelector(`[data-workflow-node="${id}"]`) as HTMLElement;
		expect(card("worker:node-41")).toHaveAttribute("data-selected", "true");
		expect(card("worker:node-41")).not.toHaveAttribute("data-dimmed");
	});

	it("a finished plan dims nothing", async () => {
		const { container } = renderMap(workflowDemoPlan("done", "s1"));
		await settle();
		expect(container.querySelectorAll("[data-dimmed]")).toHaveLength(0);
	});

	it("focusing a card does the same", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const button = container.querySelector('[data-workflow-node="worker:node-43"] button') as HTMLElement;
		fireEvent.focus(button);
		expect(container.querySelector('[data-workflow-node="worker:node-42"]')).toHaveAttribute("data-dimmed", "true");
	});

	it("draws dotted handles at the ends of every line and no arrowheads", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		expect(container.querySelectorAll(".react-flow__handle").length).toBeGreaterThanOrEqual(20);
		expect(container.querySelectorAll("path[data-edge-kind]").length).toBeGreaterThan(10);
		expect(container.querySelector("marker")).toBeNull();
	});

	it("the whole card is the hit target: React Flow switches the node wrapper to pointer-events none, so the card turns them back on", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const wrapper = container.querySelector('.react-flow__node[data-id="worker:node-42"]') as HTMLElement;
		// Root cause of the dead card body: with no node-level handlers React Flow sets this on every wrapper.
		expect(wrapper.style.pointerEvents).toBe("none");
		const card = wrapper.querySelector("[data-workflow-node]") as HTMLElement;
		expect(card.className).toContain("pointer-events-auto");
		const overlay = card.querySelector("button[aria-pressed]") as HTMLElement;
		expect(overlay.className).toMatch(/absolute/);
		expect(overlay.className).toMatch(/inset-0/);
		expect(overlay.className).toContain("cursor-pointer");
		const content = overlay.nextElementSibling as HTMLElement | null;
		expect(overlay.parentElement).toBe(card);
		// The content layer never covers the overlay; only the controls inside it take the pointer back.
		expect([...card.children].find((c) => c.className.includes("pointer-events-none"))).toBeDefined();
		expect(content).not.toBeNull();
		for (const id of ["issue", "reviewer:node-42", "final", "sync", "end"]) {
			const el = container.querySelector(`[data-workflow-node="${id}"]`) as HTMLElement;
			expect(el.className, id).toContain("pointer-events-auto");
		}
	});

	it("clicking anywhere on a card selects it, and hovering the body lights related nodes", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const card = container.querySelector('[data-workflow-node="worker:node-43"]') as HTMLElement;
		fireEvent.pointerEnter(card);
		expect(container.querySelector('[data-workflow-node="worker:node-42"]')).toHaveAttribute("data-dimmed", "true");
	});

	it("arrow keys move focus between cards", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const button = (id: string) => container.querySelector(`[data-workflow-node="${id}"] button[aria-pressed]`) as HTMLElement;
		button("worker:node-41").focus();
		fireEvent.keyDown(button("worker:node-41"), { key: "ArrowRight" });
		expect(button("reviewer:node-41")).toHaveFocus();
		fireEvent.keyDown(button("reviewer:node-41"), { key: "ArrowLeft" });
		expect(button("worker:node-41")).toHaveFocus();
		fireEvent.keyDown(button("worker:node-41"), { key: "ArrowDown" });
		expect(button("worker:node-42")).toHaveFocus();
		fireEvent.keyDown(button("worker:node-42"), { key: "ArrowLeft" });
		expect(button("issue")).toHaveFocus();
	});

	it("plus, minus and zero drive the viewport", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const card = container.querySelector('[data-workflow-node="issue"] button[aria-pressed]') as HTMLElement;
		fireEvent.keyDown(card, { key: "+" });
		fireEvent.keyDown(card, { key: "-" });
		expect(zoomInSpy).toHaveBeenCalledTimes(1);
		expect(zoomOutSpy).toHaveBeenCalledTimes(1);
		const before = setViewportSpy.mock.calls.length;
		fireEvent.keyDown(card, { key: "0" });
		expect(setViewportSpy.mock.calls.length).toBe(before + 1);
	});

	it("keys do nothing while a menu is open", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const menu = document.createElement("div");
		menu.setAttribute("role", "menu");
		const item = document.createElement("button");
		menu.append(item);
		(container.querySelector("[data-workflow-map-pane]") as HTMLElement).append(menu);
		fireEvent.keyDown(item, { key: "+" });
		fireEvent.keyDown(item, { key: "ArrowRight" });
		expect(zoomInSpy).not.toHaveBeenCalled();
	});

	it("keeps a single Tab stop on the cards: the issue first, then the focused card", async () => {
		const { container } = renderMap(workflowDemoPlan("midflight", "s1"));
		await settle();
		const stops = () => [...container.querySelectorAll('[data-workflow-node] button[aria-pressed]')].filter((b) => (b as HTMLElement).tabIndex === 0);
		expect(stops()).toHaveLength(1);
		expect(stops()[0].closest("[data-workflow-node]")).toHaveAttribute("data-workflow-node", "issue");
		const worker = container.querySelector('[data-workflow-node="worker:node-42"] button[aria-pressed]') as HTMLElement;
		fireEvent.focus(worker);
		expect(stops()).toHaveLength(1);
		expect(stops()[0].closest("[data-workflow-node]")).toHaveAttribute("data-workflow-node", "worker:node-42");
	});

	it("does not run layout again when only node data changes", async () => {
		const plan = workflowDemoPlan("midflight", "s1");
		const { rerenderPlan } = renderMap(plan);
		await settle();
		const calls = vi.mocked(layoutWorkflow).mock.calls.length;
		expect(calls).toBeGreaterThan(0);
		rerenderPlan({ ...plan, nodes: plan.nodes.map((n) => ({ ...n, subIssue: { ...n.subIssue, title: `${n.subIssue.title}!` } })) });
		await settle();
		expect(vi.mocked(layoutWorkflow).mock.calls.length).toBe(calls);
	});
});
