import { describe, expect, it } from "vitest";
import { ciState, sortChecks, type CiCheck } from "./workflow-ci";
import type { WorkflowPlan } from "./workflow-graph";

const now = Date.parse("2027-01-02T12:00:00Z");
const check = (name: string, status: CiCheck["status"]): CiCheck => ({ name, status, conclusion: "", url: "", commit: "c" });
const pr = (over: Record<string, unknown>) => ({ number: 7, ci: "unknown", ...over }) as unknown as WorkflowPlan["finalPr"];

describe("CI card state", () => {
	it.each([
		["no final PR", null, "waiting"],
		["a PR whose checks have not been seen", pr({}), "waiting"],
		["a commit just pushed", pr({ checksObservedAt: "2027-01-02T11:59:30Z" }), "waiting"],
		["a commit nothing checked for two minutes", pr({ checksObservedAt: "2027-01-02T11:58:00Z" }), "none"],
		["a check running", pr({ checks: [check("a", "passed"), check("b", "in_progress")] }), "running"],
		["a check queued", pr({ checks: [check("a", "queued")] }), "running"],
		["a failure while others run", pr({ checks: [check("a", "failed"), check("b", "in_progress")] }), "failed"],
		["every check passed or skipped", pr({ checks: [check("a", "passed"), check("b", "skipped")] }), "passed"],
	] as const)("with %s is %s", (_name, finalPr, expected) => {
		expect(ciState(finalPr, now)).toBe(expected);
	});

	it("lists the failing checks first, then the running ones", () => {
		const sorted = sortChecks([check("ok", "passed"), check("wait", "queued"), check("run", "in_progress"), check("bad", "failed")]);
		expect(sorted.map((c) => c.name)).toEqual(["bad", "run", "wait", "ok"]);
	});
});
