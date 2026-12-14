import { describe, expect, it } from "vitest";
import {
	workflowPlanQueryKey,
	workflowPlanQueryRoot,
	workflowPlanTimeQueryKey,
	workflowSessionPlanQueryKey,
} from "./workflow-plan";

describe("workflow plan query keys", () => {
	it("share one prefix so a single invalidation refreshes plan, session plan and time", () => {
		const prefix = workflowPlanQueryRoot[0];
		expect(workflowPlanQueryKey("p1")[0]).toBe(prefix);
		expect(workflowSessionPlanQueryKey("s1")[0]).toBe(prefix);
		expect(workflowPlanTimeQueryKey("p1")[0]).toBe(prefix);
	});

	it("keeps ids apart", () => {
		expect(workflowPlanQueryKey("p1")).not.toEqual(workflowPlanQueryKey("p2"));
		expect(workflowSessionPlanQueryKey("s1")).toEqual(["workflow-plan", "session", "s1"]);
		expect(workflowPlanTimeQueryKey("p1")).toEqual(["workflow-plan", "p1", "time"]);
	});
});
