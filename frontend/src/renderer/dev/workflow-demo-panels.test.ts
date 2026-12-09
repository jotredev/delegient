import { describe, expect, it } from "vitest";
import { demoFirstRequest, demoWorkerPrs } from "./workflow-demo-panels";
import { workflowDemoPlan } from "./workflow-demo-fixture";

describe("workflow demo panels fixture", () => {
	it("has a pull request exactly for the workers whose plan node has one", () => {
		for (const scenario of ["created", "midflight", "done"] as const) {
			for (const node of workflowDemoPlan(scenario, "s").nodes) {
				const prs = demoWorkerPrs(scenario, node.workerSessionId ?? "none", Date.now());
				expect(prs.length > 0, `${scenario} #${node.subIssue.number}`).toBe(node.pr !== null);
				if (node.pr) expect(prs[0]?.number).toBe(node.pr.number);
			}
		}
	});

	it("gives a started worker its first request and a worker that never ran none", () => {
		expect(demoFirstRequest("midflight", "worker-42", 0)?.text).toContain("Google");
		expect(demoFirstRequest("created", "worker-42", 0)).toBeNull();
		expect(demoFirstRequest("midflight", "nobody", 0)).toBeNull();
	});
});
