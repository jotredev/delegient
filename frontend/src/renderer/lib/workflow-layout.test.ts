import { describe, expect, it } from "vitest";
import { workflowDemoPlan, type WorkflowPlan } from "../dev/workflow-demo-fixture";
import { buildWorkflowGraph, mapId, type MapOrientation, type WorkflowGraph } from "./workflow-graph";
import {
	BUS_GAP,
	COLUMN_GAP,
	LINK_Y,
	NODE_WIDTH,
	PAD,
	RETURN_ROW_GAP,
	ROW_GAP,
	VERTICAL_GAP,
	layoutWorkflow,
	sizeSignature,
	type Size,
} from "./workflow-layout";

function sizesFor(graph: WorkflowGraph, heights: Partial<Record<string, number>> = {}): Record<string, Size> {
	return Object.fromEntries(
		graph.nodes.map((n) => [
			n.id,
			{ width: NODE_WIDTH[n.type], height: heights[n.id] ?? (n.type === "reviewer" ? 80 : n.type === "end" ? 56 : 100) },
		]),
	);
}

function layout(plan: WorkflowPlan, orientation: MapOrientation = "horizontal", heights: Partial<Record<string, number>> = {}) {
	const graph = buildWorkflowGraph(plan, orientation);
	return { graph, result: layoutWorkflow(graph, sizesFor(graph, heights), orientation) };
}

describe("layoutWorkflow horizontal", () => {
	it("places the six columns left to right", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"));
		const p = result.positions;
		const w = p[mapId.worker("node-41")];
		const r = p[mapId.reviewer("node-41")];
		expect(p.issue.x).toBe(PAD);
		expect(w.x).toBe(PAD + NODE_WIDTH.issue + BUS_GAP);
		expect(r.x).toBe(w.x + NODE_WIDTH.worker + COLUMN_GAP);
		expect(p.final.x).toBe(r.x + NODE_WIDTH.reviewer + BUS_GAP);
		expect(p.sync.x).toBe(p.final.x + NODE_WIDTH.final + COLUMN_GAP);
		expect(p.end.x).toBe(p.sync.x + NODE_WIDTH.sync + COLUMN_GAP);
		expect(result.bounds.width).toBe(p.end.x + NODE_WIDTH.end + PAD);
	});

	it("stacks workers with the row gap", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"));
		const ys = ["node-41", "node-42", "node-43", "node-44"].map((id) => result.positions[mapId.worker(id)].y);
		expect(ys[1] - ys[0]).toBe(100 + ROW_GAP);
		expect(ys[2] - ys[1]).toBe(100 + ROW_GAP);
	});

	it("gives every row one top and one height, the taller card's", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"), "horizontal", { [mapId.worker("node-42")]: 170 });
		for (const [id, height] of [["node-41", 100], ["node-42", 170], ["node-43", 100], ["node-44", 100]] as const) {
			expect(result.positions[mapId.reviewer(id)].y).toBe(result.positions[mapId.worker(id)].y);
			expect(result.heights[mapId.worker(id)]).toBe(height);
			expect(result.heights[mapId.reviewer(id)]).toBe(height);
		}
	});

	it("puts each bus in the middle of its gap", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"));
		const p = result.positions;
		expect(result.bus.plan).toBe((p.issue.x + NODE_WIDTH.issue + p[mapId.worker("node-41")].x) / 2);
		expect(result.bus.merge).toBe((p[mapId.reviewer("node-41")].x + NODE_WIDTH.reviewer + p.final.x) / 2);
	});

	it("leaves room under a worker with a return edge", () => {
		const { result } = layout(workflowDemoPlan("midflight", "s1"));
		const y43 = result.positions[mapId.worker("node-43")].y;
		const y44 = result.positions[mapId.worker("node-44")].y;
		expect(y44 - y43).toBe(100 + RETURN_ROW_GAP);
	});

	it("stands the single cards level with the first row", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"), "horizontal", { end: 52 });
		const top = result.positions[mapId.worker("node-41")].y;
		expect(top).toBe(PAD);
		for (const id of ["issue", "final", "sync"]) expect(result.positions[id].y).toBe(top);
		expect(result.positions.end.y + NODE_WIDTH.end / 2).toBe(top + LINK_Y);
	});

	it("same input gives the same positions", () => {
		const plan = workflowDemoPlan("midflight", "s1");
		expect(layout(plan).result).toEqual(layout(plan).result);
	});

	it("adding a worker moves no other node", () => {
		const plan = workflowDemoPlan("created", "s1");
		const extra = { ...plan.nodes[0], id: "node-45", position: 10, subIssue: { ...plan.nodes[0].subIssue, number: 45 }, dependsOn: [], dependencies: [] };
		const before = layout(plan).result.positions;
		const after = layout({ ...plan, nodes: [...plan.nodes, extra] }).result.positions;
		for (const id of ["node-41", "node-42", "node-43", "node-44"]) {
			expect(after[mapId.worker(id)]).toEqual(before[mapId.worker(id)]);
			expect(after[mapId.reviewer(id)]).toEqual(before[mapId.reviewer(id)]);
		}
		expect(after[mapId.worker("node-45")].y).toBeGreaterThan(before[mapId.worker("node-44")].y);
		expect(after.issue).toEqual(before.issue);
		expect(after.final).toEqual(before.final);
	});

	it("bounds include padding", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"));
		const bottom = result.positions[mapId.worker("node-44")].y + 100;
		expect(result.bounds.height).toBe(bottom + PAD);
	});
});

describe("layoutWorkflow rows with a reviewer taller than its worker", () => {
	// Short workers next to failed reviewers with four lines of denials and earlier rounds, two in a row.
	const tall = { [mapId.reviewer("node-43")]: 210, [mapId.reviewer("node-44")]: 210 };

	it.each(["horizontal", "vertical"] as const)("never overlaps the cards of two rows (%s)", (orientation) => {
		const { result } = layout(workflowDemoPlan("created", "s1"), orientation, tall);
		const top = (id: string) => result.positions[id].y;
		for (const [above, below] of [["node-42", "node-43"], ["node-43", "node-44"]]) {
			const aboveBottom = top(mapId.reviewer(above)) + (tall[mapId.reviewer(above)] ?? 80);
			expect(top(mapId.reviewer(below))).toBeGreaterThanOrEqual(aboveBottom);
			expect(top(mapId.worker(below))).toBeGreaterThanOrEqual(aboveBottom);
		}
		// The end circle sits a little higher than the cards, still inside the map's padding.
		expect(Math.min(...Object.values(result.positions).map((p) => p.y))).toBeGreaterThanOrEqual(PAD + LINK_Y - NODE_WIDTH.end / 2);
	});

	it("stretches the worker to its taller reviewer, top aligned", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"), "horizontal", tall);
		for (const id of ["node-43", "node-44"]) {
			expect(result.positions[mapId.reviewer(id)].y).toBe(result.positions[mapId.worker(id)].y);
			expect(result.heights[mapId.worker(id)]).toBe(210);
		}
		expect(result.positions[mapId.worker("node-44")].y - result.positions[mapId.worker("node-43")].y).toBe(210 + ROW_GAP);
	});

	it("leaves the return gap under the taller card, also in the last row", () => {
		const plan = workflowDemoPlan("midflight", "s1");
		const { result } = layout(plan, "horizontal", tall);
		const bottom43 = result.positions[mapId.reviewer("node-43")].y + 210;
		expect(result.positions[mapId.reviewer("node-44")].y).toBe(bottom43 + RETURN_ROW_GAP);
		const last = layout({ ...plan, nodes: plan.nodes.slice(0, 3) }, "horizontal", tall).result;
		expect(last.bounds.height).toBe(last.positions[mapId.reviewer("node-43")].y + 210 + RETURN_ROW_GAP + PAD);
	});

	it("moves nothing while every reviewer fits within its worker", () => {
		const plan = workflowDemoPlan("midflight", "s1");
		const asTall = Object.fromEntries(plan.nodes.map((n) => [mapId.reviewer(n.id), 100]));
		const short = layout(plan).result;
		const equal = layout(plan, "horizontal", asTall).result;
		expect(equal.bounds).toEqual(short.bounds);
		for (const [id, position] of Object.entries(short.positions)) {
			if (!id.startsWith("reviewer:")) expect(equal.positions[id]).toEqual(position);
		}
	});
});

describe("layoutWorkflow vertical", () => {
	it("stacks nodes top to bottom with spine offsets", () => {
		const { graph, result } = layout(workflowDemoPlan("created", "s1"), "vertical");
		const p = result.positions;
		const order = graph.nodes.map((n) => n.id);
		for (let i = 1; i < order.length; i++) {
			expect(p[order[i]].y).toBeGreaterThan(p[order[i - 1]].y);
		}
		expect(p.issue.x).toBe(8);
		expect(p[mapId.worker("node-41")].x).toBe(36);
		expect(p[mapId.reviewer("node-41")].x).toBe(64);
		expect(p.final.x).toBe(36);
		const w = p[mapId.worker("node-41")];
		expect(p[mapId.reviewer("node-41")].y).toBe(w.y + 100 + VERTICAL_GAP);
	});

	it("bounds include padding and the rail", () => {
		const { graph, result } = layout(workflowDemoPlan("created", "s1"), "vertical");
		const maxRight = Math.max(...graph.nodes.map((n) => result.positions[n.id].x + NODE_WIDTH[n.type]));
		expect(result.railX).toBe(maxRight + 8);
		expect(result.bounds.width).toBe(result.railX + PAD);
		expect(result.bounds.height).toBe(result.positions.end.y + 56 + PAD);
	});
});

describe("sizeSignature", () => {
	it("ignores node data but changes with a measured height", () => {
		const plan = workflowDemoPlan("created", "s1");
		const graph = buildWorkflowGraph(plan, "horizontal");
		const sizes = sizesFor(graph);
		const base = sizeSignature(graph, sizes);
		const other = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		expect(sizeSignature(other, sizesFor(other))).toBe(base);
		expect(sizeSignature(graph, { ...sizes, [mapId.worker("node-41")]: { width: 226, height: 140 } })).not.toBe(base);
	});

	it("changes when the node set changes", () => {
		const plan = workflowDemoPlan("created", "s1");
		const a = buildWorkflowGraph(plan, "horizontal");
		const b = buildWorkflowGraph({ ...plan, nodes: plan.nodes.slice(0, 3) }, "horizontal");
		expect(sizeSignature(a, sizesFor(a))).not.toBe(sizeSignature(b, sizesFor(b)));
	});
});
