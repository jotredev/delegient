import { describe, expect, it } from "vitest";
import { workflowDemoPlan } from "../dev/workflow-demo-fixture";
import { buildWorkflowGraph, mapId } from "./workflow-graph";
import { NODE_WIDTH, layoutWorkflow, type Size } from "./workflow-layout";
import { nextNodeInDirection } from "./workflow-keynav";

function setup() {
	const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
	const sizes: Record<string, Size> = Object.fromEntries(graph.nodes.map((n) => [n.id, { width: NODE_WIDTH[n.type], height: n.type === "reviewer" ? 80 : n.type === "end" ? 52 : 100 }]));
	const { positions } = layoutWorkflow(graph, sizes, "horizontal");
	return { positions, sizes };
}

describe("nextNodeInDirection", () => {
	it("moves right from a worker to its reviewer", () => {
		const { positions, sizes } = setup();
		expect(nextNodeInDirection(positions, sizes, mapId.worker("node-42"), "right")).toBe(mapId.reviewer("node-42"));
	});

	it("moves down between workers and back up", () => {
		const { positions, sizes } = setup();
		expect(nextNodeInDirection(positions, sizes, mapId.worker("node-41"), "down")).toBe(mapId.worker("node-42"));
		expect(nextNodeInDirection(positions, sizes, mapId.worker("node-42"), "up")).toBe(mapId.worker("node-41"));
	});

	it("moves left from a worker to the issue", () => {
		const { positions, sizes } = setup();
		expect(nextNodeInDirection(positions, sizes, mapId.worker("node-41"), "left")).toBe("issue");
	});

	it("returns null at the edge", () => {
		const { positions, sizes } = setup();
		expect(nextNodeInDirection(positions, sizes, "issue", "left")).toBeNull();
		expect(nextNodeInDirection(positions, sizes, "end", "right")).toBeNull();
		expect(nextNodeInDirection(positions, sizes, mapId.worker("node-41"), "up")).toBeNull();
	});

	it("ties resolve deterministically", () => {
		const positions = { a: { x: 0, y: 0 }, c: { x: 100, y: -20 }, b: { x: 100, y: 20 } };
		const sizes = { a: { width: 10, height: 10 }, b: { width: 10, height: 10 }, c: { width: 10, height: 10 } };
		expect(nextNodeInDirection(positions, sizes, "a", "right")).toBe("b");
		expect(nextNodeInDirection(positions, sizes, "a", "right")).toBe("b");
	});

	it("returns null for an unknown node", () => {
		const { positions, sizes } = setup();
		expect(nextNodeInDirection(positions, sizes, "nope", "right")).toBeNull();
	});
});
