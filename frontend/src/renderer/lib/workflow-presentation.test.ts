import { describe, expect, it } from "vitest";
import en from "../i18n/en.json";
import {
	isReturned,
	issuePillView,
	planStatusView,
	reviewerPillView,
	workerPillView,
	reviewerStateView,
	toneClass,
	workerStateView,
	type NodeTone,
} from "./workflow-presentation";

const workerStates = [
	"waiting_deps", "queued", "working", "waiting_ci", "in_review", "fixing", "waiting_human",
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

	it("the return line needs changes requested and a worker already on them", () => {
		expect(isReturned({ displayStatus: "Addressing comments" }, { status: "changes_requested" })).toBe(true);
		expect(isReturned({ displayStatus: "Fixing CI failures" }, { status: "changes_requested" })).toBe(true);
		expect(isReturned({ displayStatus: "Working" }, { status: "changes_requested" })).toBe(true);
		expect(isReturned({ displayStatus: "Changes requested" }, { status: "changes_requested" })).toBe(false);
		expect(isReturned({ displayStatus: "Addressing comments" }, { status: "reviewing" })).toBe(false);
	});
});
