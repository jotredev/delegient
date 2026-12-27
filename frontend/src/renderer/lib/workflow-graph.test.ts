import { describe, expect, it } from "vitest";
import { workflowDemoPlan, type WorkflowPlan } from "../dev/workflow-demo-fixture";
import { activeNodeIds, buildWorkflowGraph, mapId, relatedNodeIds, type MapEdge } from "./workflow-graph";

const edge = (edges: MapEdge[], source: string, target: string) => edges.find((e) => e.source === source && e.target === target);

function withNode(plan: WorkflowPlan, number: number, patch: Partial<WorkflowPlan["nodes"][number]>): WorkflowPlan {
	return { ...plan, nodes: plan.nodes.map((n) => (n.subIssue.number === number ? { ...n, ...patch } : n)) };
}

describe("buildWorkflowGraph", () => {
	it("always draws the sync node, even when the plan is integrated or has no workers", () => {
		for (const scenario of ["created", "midflight", "done"] as const) {
			expect(buildWorkflowGraph(workflowDemoPlan(scenario, "s1"), "horizontal").nodes.some((n) => n.type === "sync")).toBe(true);
		}
		const empty = { ...workflowDemoPlan("created", "s1"), nodes: [] };
		expect(buildWorkflowGraph(empty, "vertical").nodes.map((n) => n.type)).toEqual(["issue", "final", "sync", "end"]);
	});

	it("created plan has issue, one worker and one reviewer per sub-issue, final, sync ghost and end", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("created", "s1"), "horizontal");
		const types = graph.nodes.map((n) => n.type);
		expect(types.filter((t) => t === "issue")).toHaveLength(1);
		expect(types.filter((t) => t === "worker")).toHaveLength(4);
		expect(types.filter((t) => t === "reviewer")).toHaveLength(4);
		expect(types.filter((t) => t === "final")).toHaveLength(1);
		expect(types.filter((t) => t === "end")).toHaveLength(1);
		const sync = graph.nodes.find((n) => n.type === "sync");
		expect(sync?.data).toMatchObject({ kind: "sync", node: null });
	});

	it("every sub-issue hangs from the issue, none from another worker", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		const planEdges = graph.edges.filter((e) => e.data.kind === "plan");
		expect(planEdges.map((e) => e.target).sort()).toEqual(
			graph.nodes.filter((n) => n.type === "worker").map((n) => n.id).sort(),
		);
		expect(planEdges.every((e) => e.source === "issue")).toBe(true);
	});

	it("orders workers by position then id", () => {
		const plan = workflowDemoPlan("created", "s1");
		const shuffled = { ...plan, nodes: [...plan.nodes].reverse() };
		const workers = buildWorkflowGraph(shuffled, "horizontal").nodes.filter((n) => n.type === "worker");
		expect(workers.map((n) => n.id)).toEqual(plan.nodes.map((n) => mapId.worker(n.id)));
	});

	it("e2e node gets a synthesized waiting_pr reviewer", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		const reviewer = graph.nodes.find((n) => n.id === mapId.reviewer("node-44"));
		expect(reviewer?.data).toMatchObject({
			kind: "reviewer",
			synthesized: true,
			reviewer: { reviewId: "", agent: "", rounds: [], ruleChecksAvailable: false, failedAttempts: 0, state: "waiting_pr", status: "no_pr" },
		});
	});

	it("reviewer approved + worker integrated makes the merge edge integrated", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		expect(edge(graph.edges, mapId.reviewer("node-41"), "final")?.data).toMatchObject({ kind: "merge", integrated: true });
		expect(edge(graph.edges, mapId.reviewer("node-42"), "final")?.data.integrated).toBe(false);
	});

	it("changes_requested with a fixing worker adds a return edge only in horizontal", () => {
		const plan = workflowDemoPlan("midflight", "s1");
		const horizontal = buildWorkflowGraph(plan, "horizontal");
		const ret = edge(horizontal.edges, mapId.reviewer("node-43"), mapId.worker("node-43"));
		expect(ret?.data.kind).toBe("return");
		expect(ret).toMatchObject({ sourceHandle: "ret-out", targetHandle: "ret-in" });
		expect(horizontal.nodes.find((n) => n.id === mapId.worker("node-43"))?.data).toMatchObject({ returned: true });
		const vertical = buildWorkflowGraph(plan, "vertical");
		expect(vertical.edges.some((e) => e.data.kind === "return")).toBe(false);
	});

	it("working worker pulses on its plan edge", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		expect(edge(graph.edges, "issue", mapId.worker("node-42"))?.data.pulse).toBe("working");
		expect(edge(graph.edges, "issue", mapId.worker("node-41"))?.data.pulse).toBe("none");
	});

	it("a fixing worker does not pulse its plan edge, and its return edge knows the worker number", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		expect(edge(graph.edges, "issue", mapId.worker("node-43"))?.data.pulse).toBe("none");
		expect(edge(graph.edges, mapId.reviewer("node-43"), mapId.worker("node-43"))?.data.workerNumber).toBe(43);
	});

	it("fixing worker pulses the return edge", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		expect(edge(graph.edges, mapId.reviewer("node-43"), mapId.worker("node-43"))?.data.pulse).toBe("return");
	});

	it("a reviewing reviewer pulses the review edge", () => {
		const base = workflowDemoPlan("midflight", "s1");
		const plan = withNode(base, 42, {
			state: "in_review",
			reviewer: { agent: "codex", reviewId: "r", rounds: [], ruleChecksAvailable: true, failedAttempts: 0, state: "reviewing", status: "reviewing" },
		});
		const graph = buildWorkflowGraph(plan, "horizontal");
		expect(edge(graph.edges, mapId.worker("node-42"), mapId.reviewer("node-42"))?.data.pulse).toBe("working");
	});

	it("waitingOn lists dependencies with integrated flags", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		const worker = graph.nodes.find((n) => n.id === mapId.worker("node-44"));
		if (worker?.data.kind !== "worker") throw new Error("not a worker");
		expect(worker.data.waitingOn.map((c) => [c.number, c.integrated, c.mapId])).toEqual([
			[41, true, mapId.worker("node-41")],
			[42, false, mapId.worker("node-42")],
			[43, false, mapId.worker("node-43")],
		]);
	});

	it("relatedNodeIds includes neighbours, waited-on and dependents", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		const related = relatedNodeIds(graph, mapId.worker("node-43"));
		expect(related.has(mapId.worker("node-43"))).toBe(true);
		expect(related.has("issue")).toBe(true);
		expect(related.has(mapId.reviewer("node-43"))).toBe(true);
		expect(related.has(mapId.worker("node-41"))).toBe(true); // waited on
		expect(related.has(mapId.worker("node-44"))).toBe(true); // dependent
		expect(related.has(mapId.worker("node-42"))).toBe(false);
	});

	it("finalPr null still yields a final node", () => {
		const plan = { ...workflowDemoPlan("created", "s1"), finalPr: null };
		expect(buildWorkflowGraph(plan, "horizontal").nodes.some((n) => n.type === "final")).toBe(true);
	});

	it("sync node of the plan replaces the ghost and is not a worker", () => {
		const base = workflowDemoPlan("midflight", "s1");
		const syncNode = { ...base.nodes[0], id: "node-sync", kind: "sync" as const, position: 99, reviewer: null, dependsOn: [], dependencies: [] };
		const graph = buildWorkflowGraph({ ...base, nodes: [...base.nodes, syncNode] }, "horizontal");
		const syncs = graph.nodes.filter((n) => n.type === "sync");
		expect(syncs).toHaveLength(1);
		expect(syncs[0].data).toMatchObject({ kind: "sync", node: { id: "node-sync" } });
		expect(graph.nodes.filter((n) => n.type === "worker")).toHaveLength(4);
	});

	it("tail edges are integrated when the plan is integrated", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("done", "s1"), "horizontal");
		expect(edge(graph.edges, "final", "sync")?.data).toMatchObject({ kind: "tail", integrated: true });
		expect(edge(graph.edges, "sync", "end")?.data.integrated).toBe(true);
		const mid = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "horizontal");
		expect(edge(mid.edges, "final", "sync")?.data.integrated).toBe(false);
	});

	it("vertical orientation uses spine and rail handles", () => {
		const graph = buildWorkflowGraph(workflowDemoPlan("midflight", "s1"), "vertical");
		const plan = edge(graph.edges, "issue", mapId.worker("node-41"));
		expect(plan).toMatchObject({ sourceHandle: "out-spine", targetHandle: "in" });
		const merge = edge(graph.edges, mapId.reviewer("node-41"), "final");
		expect(merge).toMatchObject({ sourceHandle: "out-rail", targetHandle: "in-rail" });
	});

	it("is stable: same input, deep-equal output", () => {
		const plan = workflowDemoPlan("midflight", "s1");
		expect(buildWorkflowGraph(plan, "horizontal")).toEqual(buildWorkflowGraph(plan, "horizontal"));
	});
});

describe("activeNodeIds", () => {
	it("lists the cards at work and null when nothing is active", () => {
		const graph = (scenario: "created" | "midflight" | "done") => buildWorkflowGraph(workflowDemoPlan(scenario, "s1"), "horizontal");
		expect([...(activeNodeIds(graph("midflight")) ?? [])].sort()).toEqual(["worker:node-42", "worker:node-43"]);
		expect(activeNodeIds(graph("created"))).toBeNull();
		expect(activeNodeIds(graph("done"))).toBeNull();
	});

	it("counts a plan that is syncing through the sync ghost, and an orchestrator waiting on the person", () => {
		const base = workflowDemoPlan("done", "s1");
		const syncing = buildWorkflowGraph({ ...base, status: "syncing" }, "horizontal");
		expect(activeNodeIds(syncing)?.has("sync")).toBe(true);
		const waiting = buildWorkflowGraph({ ...base, orchestratorWaiting: true }, "horizontal");
		expect(activeNodeIds(waiting)?.has("issue")).toBe(true);
	});
});
