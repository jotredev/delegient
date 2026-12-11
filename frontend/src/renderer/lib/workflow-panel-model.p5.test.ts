import { describe, expect, it } from "vitest";
import { workflowDemoPlan } from "../dev/workflow-demo-fixture";
import type { WorkflowNode, WorkflowReviewer } from "./workflow-graph";
import { lastRound, reviewerNextKey, roundVerdict, ruleChecksOf } from "./workflow-panel-model";

const plan = workflowDemoPlan("midflight", "orch");
const node = (number: number) => plan.nodes.find((n) => n.subIssue.number === number) as WorkflowNode;
const reviewerOf = (number: number) => node(number).reviewer as WorkflowReviewer;

describe("roundVerdict", () => {
	it("keeps the two verdicts the daemon knows", () => {
		expect(roundVerdict({ verdict: "approved" }, false)).toBe("approved");
		expect(roundVerdict({ verdict: "changes_requested" }, true)).toBe("changes_requested");
	});

	it("reads any other value as «no verdict», or «running» for the round being reviewed", () => {
		expect(roundVerdict({ verdict: "" }, false)).toBe("none");
		expect(roundVerdict({ verdict: "" }, true)).toBe("running");
		expect(roundVerdict({ verdict: "comment" as never }, false)).toBe("none");
	});
});

describe("lastRound and reviewerNextKey", () => {
	it("finds the newest round, null before the first", () => {
		const rounds = reviewerOf(41).rounds;
		expect(lastRound({ rounds: [{ ...(rounds[0] as (typeof rounds)[number]), round: 1 }, { ...(rounds[0] as (typeof rounds)[number]), round: 2 }] })?.round).toBe(2);
		expect(lastRound({ rounds: [] })).toBeNull();
	});

	it("maps each reviewer state to its sentence, and an integrated worker to the past tense", () => {
		expect(reviewerNextKey("waiting_pr", false)).toBe("workflow.reviewer.next.waiting_pr");
		expect(reviewerNextKey("reviewing", false)).toBe("workflow.reviewer.next.reviewing");
		expect(reviewerNextKey("approved", false)).toBe("workflow.reviewer.next.approved");
		expect(reviewerNextKey("approved", true)).toBe("workflow.reviewer.next.integrated");
		expect(reviewerNextKey("changes_requested", false)).toBe("workflow.reviewer.next.changes_requested");
	});
});

describe("ruleChecksOf", () => {
	it("lists the last round's rules and calls them done when none is open", () => {
		const rules = ruleChecksOf(reviewerOf(41));
		expect(rules.intro).toBe("done");
		expect(rules.checks).toHaveLength(4);
	});

	it("is pending with no rounds, and unavailable for a review that predates the rules (never a failure)", () => {
		expect(ruleChecksOf(reviewerOf(42))).toEqual({ intro: "pending", checks: [] });
		expect(ruleChecksOf({ ...reviewerOf(41), ruleChecksAvailable: false })).toEqual({ intro: "unavailable", checks: [] });
	});

	it("is pending while a rule is still open", () => {
		const reviewer = reviewerOf(41);
		const round = reviewer.rounds[0] as (typeof reviewer.rounds)[number];
		const open = { ...reviewer, rounds: [{ ...round, ruleChecks: round.ruleChecks.map((rule, index) => (index === 0 ? { ...rule, status: "pending" as const } : rule)) }] };
		expect(ruleChecksOf(open).intro).toBe("pending");
	});
});
