import { beforeEach, describe, expect, it } from "vitest";
import { workflowDemoPlan, workflowDemoScenarioFromStorage, type WorkflowDemoScenario } from "./workflow-demo-fixture";

const scenarios: WorkflowDemoScenario[] = ["created", "midflight", "done", "long"];

beforeEach(() => localStorage.clear());

describe("workflow demo fixture", () => {
	it("created has every worker waiting and every reviewer waiting_pr", () => {
		const plan = workflowDemoPlan("created", "s1");
		expect(plan.nodes.length).toBeGreaterThan(0);
		for (const node of plan.nodes) {
			expect(["waiting_deps", "queued"]).toContain(node.state);
			if (node.reviewer) expect(node.reviewer.state).toBe("waiting_pr");
		}
		expect(plan.finalPr?.state ?? "draft").toBe("draft");
	});

	it("midflight has #43 fixing with a changes_requested reviewer", () => {
		const plan = workflowDemoPlan("midflight", "s1");
		const n43 = plan.nodes.find((n) => n.subIssue.number === 43);
		expect(n43?.state).toBe("fixing");
		expect(n43?.reviewer?.state).toBe("changes_requested");
		expect(plan.nodes.find((n) => n.subIssue.number === 41)?.state).toBe("integrated");
		expect(plan.nodes.find((n) => n.subIssue.number === 42)?.state).toBe("working");
		expect(plan.nodes.find((n) => n.subIssue.number === 44)?.state).toBe("waiting_deps");
	});

	it("done has finalPr merged and status integrated", () => {
		const plan = workflowDemoPlan("done", "s1");
		expect(plan.status).toBe("integrated");
		expect(plan.finalPr?.state).toBe("merged");
		expect(plan.nodes.every((n) => n.state === "integrated")).toBe(true);
	});

	it("long has twelve workers", () => {
		expect(workflowDemoPlan("long", "s1").nodes.length).toBeGreaterThanOrEqual(12);
	});

	it.each(scenarios)("%s: every dependency id exists in the node list and the session id is used", (scenario) => {
		const plan = workflowDemoPlan(scenario, "orch-7");
		const ids = new Set(plan.nodes.map((n) => n.id));
		expect(plan.orchestratorSessionId).toBe("orch-7");
		for (const node of plan.nodes) {
			for (const dep of node.dependsOn) expect(ids.has(dep)).toBe(true);
			for (const dep of node.dependencies) expect(ids.has(dep.nodeId)).toBe(true);
		}
	});

	it("reads the scenario from storage and ignores unknown values", () => {
		expect(workflowDemoScenarioFromStorage()).toBeNull();
		localStorage.setItem("delegient.dev.workflowDemo", "long");
		expect(workflowDemoScenarioFromStorage()).toBe("long");
		localStorage.setItem("delegient.dev.workflowDemo", "nope");
		expect(workflowDemoScenarioFromStorage()).toBeNull();
	});
});
