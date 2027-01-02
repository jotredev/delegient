import type { components } from "../../api/schema";
import { issuePillView, reviewerCardStatus, reviewerCardView, workerPillView, type StateView } from "./workflow-presentation";
import { ciState, ciStateView } from "./workflow-ci";

export type WorkflowPlan = components["schemas"]["WorkflowPlan"];
export type MapOrientation = "horizontal" | "vertical";
export type WorkflowNode = components["schemas"]["WorkflowNodeResponse"];
export type WorkflowReviewer = components["schemas"]["WorkflowReviewerResponse"];
export type MapNodeKind = "issue" | "worker" | "reviewer" | "ci" | "final" | "sync" | "end";

export type WaitingChip = {
	nodeId: string;
	mapId: string;
	number: number;
	state: WorkflowNode["state"];
	/** The dependency node's derived status, the same one its own card prints. Empty when it has no session. */
	displayStatus: string;
	integrated: boolean;
};

export type MapNodeData =
	| { kind: "issue"; plan: WorkflowPlan }
	| { kind: "worker"; plan: WorkflowPlan; node: WorkflowNode; waitingOn: WaitingChip[] }
	| { kind: "reviewer"; plan: WorkflowPlan; reviewer: WorkflowReviewer }
	| { kind: "final"; plan: WorkflowPlan }
	| { kind: "ci"; plan: WorkflowPlan }
	| { kind: "sync"; plan: WorkflowPlan; node: WorkflowNode | null }
	| { kind: "end"; plan: WorkflowPlan };

export type MapEdgeKind = "plan" | "review" | "merge" | "tail";
export type MapEdgeData = { kind: MapEdgeKind; integrated: boolean; pulse: "none" | "working"; /** The final review asked for changes: its line is red. */ changes?: boolean; /** The work is not in yet. */ dashed?: boolean };

export type MapNode = { id: string; type: MapNodeKind; data: MapNodeData; position: { x: number; y: number } };
export type MapEdge = {
	id: string;
	source: string;
	target: string;
	sourceHandle: string;
	targetHandle: string;
	type: "workflow";
	data: MapEdgeData;
};
export type WorkflowGraph = { nodes: MapNode[]; edges: MapEdge[] };

export const mapId = {
	issue: "issue" as const,
	worker: (id: string) => `worker:${id}`,
	/** The one review, of the final PR. */
	review: "review" as const,
	/** The CI of the final PR. */
	ci: "ci" as const,
	final: "final" as const,
	sync: "sync" as const,
	end: "end" as const,
};

const NO_REVIEW: WorkflowReviewer = {
	reviewId: "",
	agent: "",
	rounds: [],
	ruleChecksAvailable: false,
	failedAttempts: 0,
	state: "waiting_pr",
	status: "no_pr",
	correctionRound: 0,
	correctionLimit: 0,
};

/** The plan's one reviewer lane; a plan without one reads as never requested. */
export function finalReviewOf(plan: Pick<WorkflowPlan, "finalReview">): WorkflowReviewer {
	return plan.finalReview ?? NO_REVIEW;
}

function compareNodes(a: WorkflowNode, b: WorkflowNode): number {
	return a.position - b.position || a.id.localeCompare(b.id);
}

export function buildWorkflowGraph(plan: WorkflowPlan, orientation: MapOrientation): WorkflowGraph {
	const vertical = orientation === "vertical";
	const sorted = [...plan.nodes].sort(compareNodes);
	const workers = sorted.filter((n) => n.kind !== "sync");
	const syncNode = sorted.find((n) => n.kind === "sync") ?? null;
	const numberOf = new Map(plan.nodes.map((n) => [n.id, n.subIssue.number]));
	const byId = new Map(plan.nodes.map((n) => [n.id, n]));
	const planIntegrated = plan.status === "integrated";

	const nodes: MapNode[] = [{ id: mapId.issue, type: "issue", data: { kind: "issue", plan }, position: { x: 0, y: 0 } }];
	const edges: MapEdge[] = [];
	const edge = (
		id: string,
		source: string,
		target: string,
		sourceHandle: string,
		targetHandle: string,
		data: MapEdgeData,
	) => edges.push({ id, source, target, sourceHandle, targetHandle, type: "workflow", data });

	for (const node of workers) {
		const workerId = mapId.worker(node.id);
		const working = node.displayStatus === "Working";

		nodes.push({
			id: workerId,
			type: "worker",
			position: { x: 0, y: 0 },
			data: {
				kind: "worker",
				plan,
				node,
				waitingOn: node.dependencies.map((dep) => ({
					nodeId: dep.nodeId,
					mapId: mapId.worker(dep.nodeId),
					number: numberOf.get(dep.nodeId) ?? 0,
					state: dep.state,
					displayStatus: byId.get(dep.nodeId)?.displayStatus ?? "",
					integrated: dep.integrated,
				})),
			},
		});
		edge(`plan:${node.id}`, mapId.issue, workerId, vertical ? "out-spine" : "out", "in", {
			kind: "plan",
			integrated: node.state === "integrated",
			pulse: working ? "working" : "none",
		});
		edge(`merge:${node.id}`, workerId, mapId.final, vertical ? "out-rail" : "out", vertical ? "in-rail" : "in", {
			kind: "merge",
			integrated: node.state === "integrated",
			dashed: node.state !== "integrated" && node.state !== "done",
			pulse: "none",
		});
	}

	nodes.push({ id: mapId.final, type: "final", data: { kind: "final", plan }, position: { x: 0, y: 0 } });
	const tail = { kind: "tail", integrated: planIntegrated, pulse: "none" } as const;
	const out = vertical ? "out-spine" : "out";
	const reviewer = finalReviewOf(plan);
	const merged = plan.finalPr?.state === "merged";
	nodes.push({ id: mapId.review, type: "reviewer", data: { kind: "reviewer", plan, reviewer }, position: { x: 0, y: 0 } });
	edge("review:final", mapId.final, mapId.review, out, "in", {
		kind: "review",
		integrated: merged,
		pulse: reviewer.status === "reviewing" ? "working" : "none",
		changes: !merged && reviewer.status === "changes_requested",
	});
	// The CI runs beside the review: both leave the final PR and meet at the sync.
	// Running and failing do not depend on the time.
	const ci = ciState(plan.finalPr, 0);
	nodes.push({ id: mapId.ci, type: "ci", data: { kind: "ci", plan }, position: { x: 0, y: 0 } });
	edge("review:ci", mapId.final, mapId.ci, out, "in", {
		kind: "review",
		integrated: merged,
		pulse: !merged && ci === "running" ? "working" : "none",
		changes: !merged && ci === "failed",
	});
	// The sync-with-main node is always drawn: a ghost card when the daemon has no `sync` node.
	nodes.push({ id: mapId.sync, type: "sync", data: { kind: "sync", plan, node: syncNode }, position: { x: 0, y: 0 } });
	edge("tail:review-sync", mapId.review, mapId.sync, out, "in", tail);
	edge("tail:ci-sync", mapId.ci, mapId.sync, out, "in", tail);
	edge("tail:sync-end", mapId.sync, mapId.end, out, "in", tail);
	nodes.push({ id: mapId.end, type: "end", data: { kind: "end", plan }, position: { x: 0, y: 0 } });

	return { nodes, edges };
}

/** The node, its neighbours through edges, what it waits on and what waits on it. */
export function relatedNodeIds(graph: WorkflowGraph, id: string): Set<string> {
	const related = new Set<string>([id]);
	for (const e of graph.edges) {
		if (e.source === id) related.add(e.target);
		if (e.target === id) related.add(e.source);
	}
	for (const node of graph.nodes) {
		if (node.data.kind !== "worker") continue;
		if (node.id === id) {
			for (const chip of node.data.waitingOn) related.add(chip.mapId);
		} else if (node.data.waitingOn.some((chip) => chip.mapId === id)) {
			related.add(node.id);
		}
	}
	return related;
}

/**
 * The cards at work: workers, reviewers, the issue, and sync whose pill is spinning or waits on the
 * person. While any exist, the map lights them and dims the rest. Null when nothing is active, so
 * a finished or idle plan is never dimmed. The final PR never counts: its states are not work.
 */
export function activeNodeIds(graph: WorkflowGraph): Set<string> | null {
	const active = new Set<string>();
	for (const node of graph.nodes) {
		const data = node.data;
		let view: StateView | null = null;
		if (data.kind === "worker") view = workerPillView(data.node);
		else if (data.kind === "reviewer") view = reviewerCardView(reviewerCardStatus(data.reviewer, data.plan.finalPr?.state));
		else if (data.kind === "ci") view = { ...ciStateView(ciState(data.plan.finalPr, 0)).view, labelKey: "workflow.ci.card.title", spinning: ciState(data.plan.finalPr, 0) === "running", needsYou: false };
		else if (data.kind === "issue") view = issuePillView(data.plan);
		else if (data.kind === "sync") {
			if (data.node) view = workerPillView(data.node);
			else if (data.plan.status === "syncing") view = { tone: "working", labelKey: "workflow.sync.syncing", glyph: "spinner", spinning: true, needsYou: false };
		}
		if (view && (view.spinning || view.needsYou)) active.add(node.id);
	}
	return active.size > 0 ? active : null;
}
