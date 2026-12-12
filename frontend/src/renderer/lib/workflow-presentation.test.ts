import { describe, expect, it } from "vitest";
import en from "../i18n/en.json";
import {
	planStatusView,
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
