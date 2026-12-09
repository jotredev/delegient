import { describe, expect, it } from "vitest";
import { workflowDemoPlan } from "../dev/workflow-demo-fixture";
import type { WorkflowNode } from "./workflow-graph";
import { integrationGate, orderAmongWorkers, summarizeChecks, unblockedBy } from "./workflow-panel-model";

const plan = workflowDemoPlan("midflight", "orch");
const node = (number: number) => plan.nodes.find((n) => n.subIssue.number === number) as WorkflowNode;
const withPr = (integrable: Partial<NonNullable<WorkflowNode["pr"]>["integrable"]>): WorkflowNode => {
	const base = node(43);
	return { ...base, pr: { ...(base.pr as NonNullable<WorkflowNode["pr"]>), integrable: { approved: true, checksRan: true, ci: true, noConflicts: true, ...integrable } } };
};

describe("integrationGate", () => {
	it("says noPr and lists no condition while the worker has no PR", () => {
		expect(integrationGate({ ...node(43), pr: null })).toEqual({ verdict: "noPr", conditions: [], missing: [] });
	});

	it("says yes when everything holds", () => {
		const gate = integrationGate(withPr({}));
		expect(gate.verdict).toBe("yes");
		expect(gate.conditions.map((c) => [c.id, c.ok])).toEqual([["ci", true], ["review", true], ["conflicts", true]]);
		expect(gate.missing).toEqual([]);
	});

	it("says notYet and names what is missing when the checks did not run", () => {
		const gate = integrationGate(withPr({ checksRan: false }));
		expect(gate.verdict).toBe("notYet");
		expect(gate.missing).toEqual(["checksRan"]);
	});

	it("says notYet while the reviewer has not approved", () => {
		const gate = integrationGate(withPr({ approved: false }));
		expect(gate.verdict).toBe("notYet");
		expect(gate.missing).toEqual(["review"]);
	});

	it("says no when there are conflicts", () => {
		const gate = integrationGate(withPr({ noConflicts: false, approved: false }));
		expect(gate.verdict).toBe("no");
		expect(gate.missing).toEqual(["review", "conflicts"]);
	});
});

describe("unblockedBy", () => {
	it("returns only the direct dependants", () => {
		expect(unblockedBy(plan, node(41).id).map((n) => n.subIssue.number)).toEqual([43, 44]);
		expect(unblockedBy(plan, node(44).id)).toEqual([]);
	});
});

describe("orderAmongWorkers", () => {
	it("splits what it waited for, still waits for and unblocks", () => {
		const done = orderAmongWorkers(plan, node(41));
		expect(done).toEqual({ waitedFor: [], waitsFor: [], unblocks: [43, 44].map((n) => node(n)) });
		const last = orderAmongWorkers(plan, node(44));
		expect(last.waitsFor.map((n) => n.subIssue.number)).toEqual([42, 43]);
		expect(last.waitedFor.map((n) => n.subIssue.number)).toEqual([41]);
		expect(last.unblocks).toEqual([]);
		const fixing = orderAmongWorkers(plan, node(43));
		expect(fixing.waitedFor.map((n) => n.subIssue.number)).toEqual([41]);
	});

	it("is empty for a worker that depends on nobody and blocks nobody", () => {
		const alone = { ...plan, nodes: [{ ...node(42), dependsOn: [], dependencies: [] }] };
		expect(orderAmongWorkers(alone, alone.nodes[0] as WorkflowNode)).toEqual({ waitedFor: [], waitsFor: [], unblocks: [] });
	});
});

describe("summarizeChecks", () => {
	it("counts the checks that passed", () => {
		expect(summarizeChecks([{ name: "a", status: "passed" }, { name: "b", status: "failed" }, { name: "c", status: "passed" }])).toEqual({ passed: 2, total: 3 });
		expect(summarizeChecks([])).toEqual({ passed: 0, total: 0 });
	});
});
