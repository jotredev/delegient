import type { components } from "../../api/schema";
import type { WorkflowNode, WorkflowPlan } from "./workflow-graph";

export type PlanNode = WorkflowNode;
export type PrCheck = components["schemas"]["SessionPRCheck"];

export type GateCondition = { id: "ci" | "review" | "conflicts" | "checksRan"; ok: boolean | null };
export type IntegrationGate = {
	/** `noPr` while the worker has no pull request; `no` only for conflicts, which need a person or the worker. */
	verdict: "yes" | "notYet" | "no" | "noPr";
	conditions: GateCondition[];
	/** The conditions that are false right now, in display order. */
	missing: GateCondition["id"][];
};

/**
 * «Can it be integrated into the issue branch?» from the daemon's own facts (`pr.integrable`).
 * The three conditions are always listed; «the checks actually ran» only shows up when it is false,
 * because a green CI that never ran proves nothing.
 */
export function integrationGate(node: PlanNode): IntegrationGate {
	const facts = node.pr?.integrable;
	if (!node.pr || !facts) return { verdict: "noPr", conditions: [], missing: [] };
	const conditions: GateCondition[] = [
		{ id: "ci", ok: facts.ci },
		{ id: "review", ok: facts.approved },
		{ id: "conflicts", ok: facts.noConflicts },
	];
	if (!facts.checksRan) conditions.push({ id: "checksRan", ok: false });
	const missing = conditions.filter((c) => c.ok === false).map((c) => c.id);
	const verdict = missing.length === 0 ? "yes" : facts.noConflicts ? "notYet" : "no";
	return { verdict, conditions, missing };
}

/** The nodes that list `nodeId` in their `dependsOn` (direct dependants only). */
export function unblockedBy(plan: WorkflowPlan, nodeId: string): PlanNode[] {
	return plan.nodes.filter((n) => n.dependsOn.includes(nodeId));
}

export type WorkerOrder = { waitedFor: PlanNode[]; waitsFor: PlanNode[]; unblocks: PlanNode[] };

/** Where a worker sits among the others: what it already had integrated, what it still waits for, who waits for it. */
export function orderAmongWorkers(plan: WorkflowPlan, node: PlanNode): WorkerOrder {
	const byId = new Map(plan.nodes.map((n) => [n.id, n]));
	const waitedFor: PlanNode[] = [];
	const waitsFor: PlanNode[] = [];
	for (const dep of node.dependencies) {
		const target = byId.get(dep.nodeId);
		if (!target) continue;
		(dep.integrated ? waitedFor : waitsFor).push(target);
	}
	return { waitedFor, waitsFor, unblocks: unblockedBy(plan, node.id) };
}

export function summarizeChecks(checks: readonly PrCheck[]): { passed: number; total: number } {
	return { passed: checks.filter((c) => c.status === "passed").length, total: checks.length };
}
