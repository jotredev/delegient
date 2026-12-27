import type { MessageKey } from "../i18n/messages";
import { getDisplayStatusPresentation, reviewerStatusPresentation, type StatusPresentation } from "./session-presentation";
import type { WorkflowNode, WorkflowPlan, WorkflowReviewer } from "./workflow-graph";

export type NodeTone = "working" | "needs-you" | "validating" | "in-review" | "ready" | "merged" | "failure" | "idle";
/** The glyph in front of a status label, as in the board's pills. */
export type StateGlyph = "dot" | "spinner" | "merge" | "check" | "alert" | "question" | "pr";
/** `needsYou`: the person has to act (the shared presentation's flag; local views: the needs-you tone). */
export type StateView = { tone: NodeTone; labelKey: MessageKey; spinning: boolean; glyph: StateGlyph; needsYou: boolean };

const view = (tone: NodeTone, labelKey: MessageKey, glyph: StateGlyph): StateView => ({
	tone,
	labelKey,
	glyph,
	spinning: glyph === "spinner",
	needsYou: tone === "needs-you",
});

export function workerStateView(state: WorkflowNode["state"]): StateView {
	switch (state) {
		case "waiting_deps": return view("idle", "workflow.state.waitingDeps", "dot");
		case "queued": return view("idle", "workflow.state.queued", "dot");
		case "working": return view("working", "workflow.state.working", "spinner");
		case "waiting_ci": return view("validating", "workflow.state.waitingCi", "dot");
		case "in_review": return view("in-review", "workflow.state.inReview", "dot");
		case "fixing": return view("validating", "workflow.state.fixing", "spinner");
		case "waiting_human": return view("needs-you", "workflow.state.waitingHuman", "question");
		case "ready_to_integrate": return view("ready", "workflow.state.readyToIntegrate", "pr");
		case "integrated": return view("merged", "workflow.state.integrated", "merge");
		case "failed": return view("failure", "workflow.state.failed", "alert");
		case "terminated": return view("idle", "workflow.state.terminated", "dot");
	}
}

export function reviewerStateView(state: WorkflowReviewer["state"]): StateView {
	switch (state) {
		case "waiting_pr": return view("idle", "workflow.reviewer.waitingPr", "dot");
		case "reviewing": return view("validating", "workflow.reviewer.reviewing", "spinner");
		case "approved": return view("ready", "workflow.reviewer.approved", "check");
		case "changes_requested": return view("failure", "workflow.reviewer.changesRequested", "alert");
	}
}

export function planStatusView(status: WorkflowPlan["status"]): StateView {
	switch (status) {
		case "planning": return view("idle", "workflow.plan.planning", "dot");
		case "running": return view("working", "workflow.plan.running", "dot");
		case "syncing": return view("working", "workflow.plan.syncing", "spinner");
		case "ready": return view("ready", "workflow.plan.ready", "pr");
		case "integrated": return view("merged", "workflow.plan.integrated", "merge");
		case "abandoned": return view("idle", "workflow.plan.abandoned", "dot");
	}
}

/**
 * The issue card's pill: the orchestrator waiting on the person's answer wins over the plan
 * status; otherwise the plan status. Needs-you tone with the amber question mark.
 */
export function issuePillView(plan: Pick<WorkflowPlan, "status" | "orchestratorWaiting">): StateView {
	return plan.orchestratorWaiting ? view("needs-you", "workflow.plan.waitingForYou", "question") : planStatusView(plan.status);
}

/** Tone classes live in workflow-map.css and read the board's tokens (`--sb-*`). */
export function toneClass(tone: NodeTone): string {
	return `wf-tone-${tone}`;
}

const GLYPH_FOR: Record<StatusPresentation["glyph"], StateGlyph> = {
	spinner: "spinner",
	question: "question",
	alert: "alert",
	pr: "pr",
	merge: "merge",
	dot: "dot",
};

function fromPresentation(presentation: StatusPresentation): StateView {
	return {
		tone: presentation.tone,
		labelKey: presentation.labelKey as MessageKey,
		glyph: GLYPH_FOR[presentation.glyph],
		spinning: presentation.spinning,
		needsYou: presentation.needsYou,
	};
}

/**
 * The worker pill on the map. A node with a session reads the same derived status as the
 * sidebar and the board; only a node without one (queued, waiting on dependencies,
 * integrated, terminated) falls back to its timing state.
 */
export function workerPillView(node: Pick<WorkflowNode, "state" | "displayStatus">): StateView {
	const presentation = getDisplayStatusPresentation(node.displayStatus || undefined);
	return presentation ? fromPresentation(presentation) : workerStateView(node.state);
}

/** The reviewer pill on the map: the daemon's derived reviewer status, never the timing state. */
export function reviewerPillView(reviewer: Pick<WorkflowReviewer, "status">): StateView {
	const view = fromPresentation(reviewerStatusPresentation[reviewer.status]);
	// A verdict reads as a shape, not a dot: approved is a check, changes requested the coral alert.
	if (reviewer.status === "approved") return { ...view, glyph: "check" };
	if (reviewer.status === "changes_requested") return { ...view, glyph: "alert" };
	return view;
}

const RETURNED_WORKER_STATUSES: ReadonlySet<string> = new Set(["Addressing comments", "Fixing CI failures", "Working"]);

/** The reviewer asked for changes and the worker is already on them: the map draws the return line. */
export function isReturned(node: Pick<WorkflowNode, "displayStatus">, reviewer: Pick<WorkflowReviewer, "status">): boolean {
	return reviewer.status === "changes_requested" && RETURNED_WORKER_STATUSES.has(node.displayStatus);
}
