import { describe, expect, it } from "vitest";
import { workflowDemoPlan, type WorkflowPlan } from "../dev/workflow-demo-fixture";
import { buildWorkflowGraph, mapId, type MapOrientation, type WorkflowGraph } from "./workflow-graph";
import {
	COLUMN_GAP,
	NODE_WIDTH,
	PAD,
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
			{ width: NODE_WIDTH[n.type], height: heights[n.id] ?? (n.type === "end" ? 56 : 100) },
		]),
	);
}

function layout(plan: WorkflowPlan, orientation: MapOrientation = "horizontal", heights: Partial<Record<string, number>> = {}) {
	const graph = buildWorkflowGraph(plan, orientation);
	return { graph, result: layoutWorkflow(graph, sizesFor(graph, heights), orientation) };
}

describe("layoutWorkflow horizontal", () => {
	it("places the columns left to right: issue, workers, final PR, reviewer, sync, end", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"));
		const p = result.positions;
		const w = p[mapId.worker("node-41")];
		expect(p.issue.x).toBe(PAD);
		expect(w.x).toBe(PAD + NODE_WIDTH.issue + COLUMN_GAP);
		expect(p.final.x).toBe(w.x + NODE_WIDTH.worker + COLUMN_GAP);
		expect(p[mapId.review].x).toBe(p.final.x + NODE_WIDTH.final + COLUMN_GAP);
		expect(p.sync.x).toBe(p[mapId.review].x + NODE_WIDTH.reviewer + COLUMN_GAP);
		expect(p.end.x).toBe(p.sync.x + NODE_WIDTH.sync + COLUMN_GAP);
		expect(result.bounds.width).toBe(p.end.x + NODE_WIDTH.end + PAD);
	});

	it("stacks workers with the row gap", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"));
		const ys = ["node-41", "node-42", "node-43", "node-44"].map((id) => result.positions[mapId.worker(id)].y);
		expect(ys[1] - ys[0]).toBe(100 + ROW_GAP);
		expect(ys[2] - ys[1]).toBe(100 + ROW_GAP);
	});

	it("centres the single cards on the worker stack, sharing one middle line", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"), "horizontal", { end: 52 });
		const top = result.positions[mapId.worker("node-41")].y;
		const bottom = result.positions[mapId.worker("node-44")].y + 100;
		const mid = (top + bottom) / 2;
		for (const id of ["issue", "final", "sync"]) expect(result.positions[id].y + 50).toBeCloseTo(mid);
		// The review and the CI share a column, stacked around that line.
		expect(result.positions.ci.x).toBe(result.positions.review.x);
		expect(result.positions.review.y + 100 + ROW_GAP).toBe(result.positions.ci.y);
		expect((result.positions.review.y + result.positions.ci.y + 100) / 2).toBeCloseTo(mid);
		expect(result.positions.end.y + NODE_WIDTH.end / 2).toBeCloseTo(mid);
	});

	it("keeps the links level at the middle of each card when one changes height", () => {
		const plan = workflowDemoPlan("created", "s1");
		const heights: Partial<Record<string, number>> = { issue: 160, final: 90, [mapId.review]: 210, sync: 130, end: 70 };
		const { result } = layout(plan, "horizontal", heights);
		const middle = (id: string, height: number) => result.positions[id].y + height / 2;
		const level = middle("issue", 160);
		expect(middle("final", 90)).toBeCloseTo(level);
		expect((result.positions.review.y + result.positions.ci.y + 100) / 2).toBeCloseTo(level);
		expect(middle("sync", 130)).toBeCloseTo(level);
		expect(result.positions.end.y + NODE_WIDTH.end / 2).toBeCloseTo(level);
	});

	it("moves everything down when a single card is taller than the stack", () => {
		const plan = workflowDemoPlan("created", "s1");
		const { result } = layout({ ...plan, nodes: plan.nodes.slice(0, 1) }, "horizontal", { issue: 400 });
		expect(Math.min(...Object.values(result.positions).map((p) => p.y))).toBe(PAD);
	});

	it("same input gives the same positions", () => {
		const plan = workflowDemoPlan("midflight", "s1");
		expect(layout(plan).result).toEqual(layout(plan).result);
	});

	it("adding a worker only moves the nodes below it and re-centres the single cards", () => {
		const plan = workflowDemoPlan("created", "s1");
		const extra = { ...plan.nodes[0], id: "node-45", position: 10, subIssue: { ...plan.nodes[0].subIssue, number: 45 }, dependsOn: [], dependencies: [] };
		const before = layout(plan).result.positions;
		const after = layout({ ...plan, nodes: [...plan.nodes, extra] }).result.positions;
		for (const id of ["node-41", "node-42", "node-43", "node-44"]) {
			expect(after[mapId.worker(id)]).toEqual(before[mapId.worker(id)]);
		}
		expect(after[mapId.worker("node-45")].y).toBeGreaterThan(before[mapId.worker("node-44")].y);
		expect(after.issue.y).toBeGreaterThan(before.issue.y);
		expect(after.final.y).toBeGreaterThan(before.final.y);
	});

	it("bounds include padding", () => {
		const { result } = layout(workflowDemoPlan("created", "s1"));
		const bottom = result.positions[mapId.worker("node-44")].y + 100;
		expect(result.bounds.height).toBe(bottom + PAD);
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
		expect(p[mapId.review].x).toBe(36);
		expect(p.final.x).toBe(36);
		expect(p[mapId.review].y).toBe(p.final.y + 100 + VERTICAL_GAP);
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
