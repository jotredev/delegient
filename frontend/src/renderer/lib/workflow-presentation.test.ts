import { describe, expect, it } from "vitest";
import en from "../i18n/en.json";
import {
	reviewerCardStatus,
	reviewerCardView,
	issuePillView,
	planStatusView,
	reviewerPillView,
	workerPillView,
	reviewerStateView,
	toneClass,
	workerNextStep,
	workerStateView,
	type NodeTone,
} from "./workflow-presentation";

const workerStates = [
	"waiting_deps", "queued", "working", "waiting_ci", "in_review", "fixing", "waiting_human", "done",
	"ready_to_integrate", "integrated", "failed", "terminated",
] as const;

describe("workflow presentation", () => {
	it("maps every worker state to a tone and a label key present in en.json", () => {
		for (const state of workerStates) {
			const view = workerStateView(state);
			expect(Object.keys(en)).toContain(view.labelKey);
		}
		expect(workerStateView("waiting_deps").tone).toBe("idle");
		expect(workerStateView("in_review").tone).toBe("in-review");
		expect(workerStateView("waiting_human").tone).toBe("needs-you");
		expect(workerStateView("integrated").tone).toBe("merged");
		expect(workerStateView("failed").tone).toBe("failure");
	});

	it("fixing and working spin, integrated does not", () => {
		expect(workerStateView("working").spinning).toBe(true);
		expect(workerStateView("fixing").spinning).toBe(true);
		expect(workerStateView("integrated").spinning).toBe(false);
		expect(workerStateView("queued").spinning).toBe(false);
	});

	it("reviewer changes_requested is failure and approved is ready", () => {
		expect(reviewerStateView("changes_requested").tone).toBe("failure");
		expect(reviewerStateView("approved").tone).toBe("ready");
		expect(reviewerStateView("waiting_pr").tone).toBe("idle");
		expect(reviewerStateView("reviewing").spinning).toBe(true);
		for (const state of ["waiting_pr", "reviewing", "approved", "changes_requested"] as const) {
			expect(Object.keys(en)).toContain(reviewerStateView(state).labelKey);
		}
	});

	it("maps every plan status to a label key", () => {
		for (const status of ["planning", "running", "syncing", "ready", "integrated", "abandoned"] as const) {
			expect(Object.keys(en)).toContain(planStatusView(status).labelKey);
		}
		expect(planStatusView("integrated").tone).toBe("merged");
		expect(planStatusView("syncing").spinning).toBe(true);
	});

	it("gives every tone a data-tone class without literal colours", () => {
		const tones: NodeTone[] = ["working", "needs-you", "validating", "in-review", "ready", "merged", "failure", "idle"];
		for (const tone of tones) expect(toneClass(tone)).toMatch(/^wf-tone-/);
	});
});

describe("pill glyphs follow the status glyph rules", () => {
	it("timing fallbacks use dot, question, pr, alert, merge, spinner only", () => {
		const glyph = (state: (typeof workerStates)[number]) => workerStateView(state).glyph;
		expect(["waiting_deps", "queued", "terminated", "waiting_ci", "in_review"].map((s) => glyph(s as never))).toEqual(Array(5).fill("dot"));
		expect(glyph("waiting_human")).toBe("question");
		expect(glyph("ready_to_integrate")).toBe("pr");
		expect(glyph("failed")).toBe("alert");
		expect(glyph("integrated")).toBe("merge");
		expect(glyph("working")).toBe("spinner");
		expect(reviewerStateView("waiting_pr").glyph).toBe("dot");
		expect(planStatusView("abandoned").glyph).toBe("dot");
		expect(planStatusView("ready").glyph).toBe("pr");
	});

	it("the board's question and pr glyphs reach the pill; an approved reviewer shows a check", () => {
		expect(workerPillView({ state: "working", displayStatus: "Mergeable" }).glyph).toBe("pr");
		expect(workerPillView({ state: "working", displayStatus: "Your review" }).glyph).toBe("alert");
		expect(reviewerPillView({ status: "approved" }).glyph).toBe("check");
		expect(reviewerPillView({ status: "changes_requested" }).glyph).toBe("alert");
		expect(reviewerPillView({ status: "scheduled" }).glyph).toBe("dot");
	});
});

describe("map pills", () => {
	it("a worker with a session reads its derived status; one without falls back to its timing state", () => {
		expect(workerPillView({ state: "working", displayStatus: "Checking" }).labelKey).toBe("displayStatus.checking");
		expect(workerPillView({ state: "working", displayStatus: "Checking" }).tone).toBe("validating");
		expect(workerPillView({ state: "queued", displayStatus: "" })).toEqual(workerStateView("queued"));
		expect(workerPillView({ state: "integrated", displayStatus: "" })).toEqual(workerStateView("integrated"));
	});

	it("the issue pill is the needs-you view while the orchestrator waits, else the plan status", () => {
		expect(issuePillView({ status: "running", orchestratorWaiting: true })).toMatchObject({ tone: "needs-you", labelKey: "workflow.plan.waitingForYou", glyph: "question" });
		expect(issuePillView({ status: "running", orchestratorWaiting: false })).toEqual(planStatusView("running"));
		expect(Object.keys(en)).toContain("workflow.plan.waitingForYou");
	});

	it("every reviewer status has a pill with a label key present in en.json", () => {
		for (const status of ["no_pr", "scheduled", "reviewing", "approved", "changes_requested", "cancelled", "retrying", "failed"] as const) {
			expect(Object.keys(en)).toContain(reviewerPillView({ status }).labelKey);
		}
		expect(reviewerPillView({ status: "scheduled" }).tone).toBe("idle");
		expect(reviewerPillView({ status: "reviewing" }).spinning).toBe(true);
		expect(reviewerPillView({ status: "changes_requested" }).tone).toBe("failure");
	});

	it.each([
		["no_pr", "open", "Not requested", "idle"],
		["reviewing", "open", "Reviewing", "validating"],
		["changes_requested", "open", "Asked for changes", "failure"],
		["approved", "merged", "Approved", "ready"],
		["failed", "open", "Stuck", "needs-you"],
		["no_pr", "merged", "No review", "idle"],
	] as const)("a final review %s on a %s PR reads «%s»", (status, state, label, tone) => {
		const view = reviewerCardView(reviewerCardStatus({ status }, state));
		expect((en as unknown as Record<string, string>)[view.labelKey]).toBe(label);
		expect(view.tone).toBe(tone);
	});

});

describe("workerNextStep", () => {
	const rounds = [{ round: 3, commit: "a", verdict: "changes_requested" }, { round: 4, commit: "b", verdict: "" }];
	const reviewer = { status: "changes_requested", rounds } as never;
	const node = (displayStatus: string, over: Record<string, unknown> = {}) => ({ state: "working" as const, displayStatus, activeAfterIntegration: false, pr: null, ...over }) as never as Parameters<typeof workerNextStep>[0];

	it.each([
		["Addressing comments", "fixRound"],
		["Changes requested", "fixRound"],
		["Working", "fixRound"],
		["Fixing CI failures", "fixCi"],
		["CI failing", "fixCi"],
		["Merge conflicts", "resolveConflicts"],
		["Needs input", "answer"],
		["Blocked", "answer"],
		["Your review", "yourReview"],
		["Commented", "readComments"],
		["Needs orchestrator", "orchestrator"],
		["Awaiting review", "review"],
		["Reviewing", "review"],
		["Review failed", "review"],
		["Retrying review", "review"],
		["Review cancelled", "review"],
		["Checking", "ci"],
		["Waiting on base PR", "basePr"],
		["Draft", "draft"],
		["Mergeable", "ready"],
		["Approved", "ready"],
		["Exited", "exited"],
		["Interrupted", "interrupted"],
		["No signal", "noSignal"],
		["Idle", "noPr"],
		["Merged", null],
		["Closed without merge", null],
		["Terminated", null],
	])("%s", (status, key) => {
		expect(workerNextStep(node(status), reviewer)?.key ?? null).toBe(key === null ? null : `workflow.next.${key}`);
	});

	it("names the round that asked for changes, and falls back to the PR comments", () => {
		expect(workerNextStep(node("Changes requested"), reviewer)).toMatchObject({ values: { round: 3 }, tone: "failure" });
		const approved = { status: "approved", rounds: [{ round: 1, commit: "a", verdict: "approved" }] } as never;
		expect(workerNextStep(node("Addressing comments"), approved)?.key).toBe("workflow.next.fixComments");
		expect(workerNextStep(node("Working"), approved)).toBeNull();
	});

	it.each([
		["queued", null],
		["working", null],
		["waiting_ci", "ci"],
		["in_review", "review"],
		["fixing", "fixRound"],
		["waiting_human", "answer"],
		["ready_to_integrate", "ready"],
		["integrated", null],
		["failed", "exited"],
		["terminated", null],
	] as const)("without a session, %s", (state, key) => {
		expect(workerNextStep(node("", { state }), reviewer)?.key ?? null).toBe(key === null ? null : `workflow.next.${key}`);
	});

	it("says what a waiting worker starts after, and a queued one without a place", () => {
		expect(workerNextStep(node("", { state: "waiting_deps" }), null, { pendingIssues: [16, 10] })).toMatchObject({ key: "workflow.next.waitingDeps", values: { count: 2 }, issues: [16, 10] });
		expect(workerNextStep(node("", { state: "waiting_deps" }), null)).toBeNull();
		expect(workerNextStep(node("", { state: "queued" }), null, { noPlace: { active: 5, limit: 5 } })).toMatchObject({ key: "workflow.next.noPlace", values: { active: 5, limit: 5 } });
	});

	it("an idle worker with a PR adds nothing", () => {
		expect(workerNextStep(node("Idle", { pr: { number: 1 } }), null)).toBeNull();
	});

	it("warns when the worker is still active after its integration, and is quiet otherwise", () => {
		expect(workerNextStep(node("Working", { state: "integrated", activeAfterIntegration: true }), reviewer)).toMatchObject({ key: "workflow.next.activeAfterIntegration", tone: "needs-you" });
		expect(workerNextStep(node("Merged", { state: "integrated" }), reviewer)).toBeNull();
		expect(workerPillView(node("Working", { activeAfterIntegration: true })).labelKey).toBe("workflow.state.integrated");
	});
});
