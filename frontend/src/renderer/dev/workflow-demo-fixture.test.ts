import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan, workflowDemoScenario, workflowDemoScenarioFromStorage, type WorkflowDemoScenario } from "./workflow-demo-fixture";

const scenarios: WorkflowDemoScenario[] = ["created", "midflight", "done", "long"];

beforeEach(() => localStorage.clear());
afterEach(() => vi.unstubAllEnvs());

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

	it("adds #45, whose reviewer gave up, to midflight only when asked", () => {
		expect(workflowDemoPlan("midflight", "s1").nodes.map((n) => n.subIssue.number)).not.toContain(45);
		const n45 = workflowDemoPlan("midflight", "s1", { failedReviewer: true }).nodes.find((n) => n.subIssue.number === 45);
		expect(n45?.displayStatus).toBe("Review failed");
		expect(n45?.reviewer).toMatchObject({ status: "failed", rounds: [], failedAttempts: 9, lastFailure: { reason: "turn_ended_without_submit" } });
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

	it("starts on the scenario named by VITE_WORKFLOW_DEMO when storage has none", () => {
		vi.stubEnv("VITE_WORKFLOW_DEMO", "midflight");
		expect(workflowDemoScenario()).toBe("midflight");
	});

	it("lets localStorage win over VITE_WORKFLOW_DEMO and ignores unknown env values", () => {
		vi.stubEnv("VITE_WORKFLOW_DEMO", "midflight");
		localStorage.setItem("delegient.dev.workflowDemo", "done");
		expect(workflowDemoScenario()).toBe("done");
		localStorage.clear();
		vi.stubEnv("VITE_WORKFLOW_DEMO", "nope");
		expect(workflowDemoScenario()).toBeNull();
	});

	it("is off outside development", () => {
		vi.stubEnv("VITE_WORKFLOW_DEMO", "midflight");
		vi.stubEnv("DEV", false);
		expect(workflowDemoScenario()).toBeNull();
	});
});
