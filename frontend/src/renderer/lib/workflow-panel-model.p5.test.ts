import { describe, expect, it } from "vitest";
import { workflowDemoPlan } from "../dev/workflow-demo-fixture";
import type { WorkflowNode, WorkflowReviewer } from "./workflow-graph";
import { estimateTotal, finalPrChecklist, issueTally, lastRound, reviewerNextKey, roundVerdict, ruleChecksOf, subIssueNodes } from "./workflow-panel-model";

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
		expect(reviewerNextKey("no_pr", false)).toBe("workflow.reviewer.next.waiting_pr");
		expect(reviewerNextKey("scheduled", false)).toBe("workflow.reviewer.next.scheduled");
		expect(reviewerNextKey("cancelled", false)).toBe("workflow.reviewer.next.cancelled");
		expect(reviewerNextKey("retrying", false)).toBe("workflow.reviewer.next.retrying");
		expect(reviewerNextKey("failed", false)).toBe("workflow.reviewer.next.failed");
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

describe("issueTally and subIssueNodes", () => {
	it("counts integrated, working and waiting sub-issues (a fixing worker is working)", () => {
		expect(issueTally(plan)).toEqual({ integrated: 1, total: 4, waiting: 1, working: 2 });
	});

	it("counts from the derived status: a grey «Needs orchestrator» worker is working, not waiting", () => {
		const tallied = { ...plan, nodes: plan.nodes.map((n) => (n.subIssue.number === 44 ? { ...n, displayStatus: "Needs orchestrator" } : n)) };
		expect(issueTally(tallied)).toEqual({ integrated: 1, total: 4, waiting: 0, working: 3 });
	});

	it("a timing state that the display status contradicts follows the display status", () => {
		const tallied = { ...plan, nodes: plan.nodes.map((n) => (n.subIssue.number === 42 ? { ...n, state: "working" as const, displayStatus: "Merged" } : n)) };
		expect(issueTally(tallied).integrated).toBe(2);
	});

	it("leaves a sync node out of the sub-issues", () => {
		const withSync = { ...plan, nodes: [...plan.nodes, { ...node(41), id: "node-sync", kind: "sync" as const }] };
		expect(subIssueNodes(withSync)).toHaveLength(4);
		expect(issueTally(withSync).total).toBe(4);
	});
});

describe("estimateTotal", () => {
	it("sums the estimates when every sub-issue has one", () => {
		expect(estimateTotal(plan)).toBe((45 + 50 + 45 + 30) * 60);
	});

	it("is null when any worker has none, never a partial sum", () => {
		expect(estimateTotal({ ...plan, nodes: plan.nodes.map((n, i) => (i === 3 ? { ...n, estimateSeconds: null } : n)) })).toBeNull();
		expect(estimateTotal({ ...plan, nodes: [] })).toBeNull();
	});
});

describe("finalPrChecklist", () => {
	it("is «not yet» with one of four sub-issues in, and counts them", () => {
		const list = finalPrChecklist(plan);
		expect(list.subIssues).toEqual({ done: 1, ok: false, total: 4 });
		expect(list.verdict).toBe("notYet");
		expect(list.ci).toBe(true);
		expect(list.conflicts).toBe(true);
		expect(list.upToDate).toEqual({ behind: 3, ok: false });
		expect(list.yourReview).toBeNull();
	});

	it("is «yes» once everything is in, the CI passes and nothing conflicts", () => {
		const done = workflowDemoPlan("done", "orch");
		expect(finalPrChecklist(done).verdict).toBe("yes");
		expect(finalPrChecklist(done).yourReview).toBe(true);
	});

	it("leaves a fact the daemon does not report as null, never true", () => {
		const list = finalPrChecklist({ ...plan, finalPr: null, issue: { ...plan.issue, sync: undefined } });
		expect([list.ci, list.conflicts, list.upToDate, list.yourReview]).toEqual([null, null, null, null]);
		expect(list.verdict).toBe("notYet");
	});

	it("reads a pending CI as null and a failing one as false, and blocks on conflicts", () => {
		const pr = plan.finalPr as NonNullable<typeof plan.finalPr>;
		expect(finalPrChecklist({ ...plan, finalPr: { ...pr, ci: "pending" } }).ci).toBeNull();
		expect(finalPrChecklist({ ...plan, finalPr: { ...pr, ci: "failing" } }).ci).toBe(false);
		const allIn = { ...plan, nodes: plan.nodes.map((n) => ({ ...n, state: "integrated" as const })) };
		expect(finalPrChecklist({ ...allIn, finalPr: { ...pr, mergeability: "conflicting" } }).verdict).toBe("notYet");
		expect(finalPrChecklist({ ...allIn, finalPr: { ...pr, reviewDecision: "CHANGES_REQUESTED" } }).yourReview).toBe(false);
	});
});
