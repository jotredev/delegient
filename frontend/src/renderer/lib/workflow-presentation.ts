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
export function workerPillView(node: Pick<WorkflowNode, "state" | "displayStatus" | "activeAfterIntegration">): StateView {
	// A worker still busy after its PR landed stays «Integrated»; the card warns about it below.
	if (node.activeAfterIntegration) return workerStateView("integrated");
	// The reviewer's trouble belongs to its own card: the worker is only waiting for a review.
	const status = REVIEWER_TROUBLE_STATUSES.has(node.displayStatus) ? "Awaiting review" : node.displayStatus;
	const presentation = getDisplayStatusPresentation(status || undefined);
	return presentation ? fromPresentation(presentation) : workerStateView(node.state);
}

const REVIEWER_TROUBLE_STATUSES: ReadonlySet<string> = new Set(["Review failed", "Retrying review", "Review cancelled"]);

/** The reviewer pill on the map: the daemon's derived reviewer status, never the timing state. */
export function reviewerPillView(reviewer: Pick<WorkflowReviewer, "status">): StateView {
	const view = fromPresentation(reviewerStatusPresentation[reviewer.status]);
	// A verdict reads as a shape, not a dot: approved is a check, changes requested the coral alert.
	if (reviewer.status === "approved") return { ...view, glyph: "check" };
	if (reviewer.status === "changes_requested") return { ...view, glyph: "alert" };
	return view;
}

/** The reviewer's state as its card tells it; `no_review` is a PR that was never reviewed. */
export type ReviewerCardStatus = WorkflowReviewer["status"] | "no_review";

/**
 * The daemon's reviewer status, corrected so the card never contradicts the PR: once there is one,
 * «no PR yet» reads as the last verdict, or as no review at all.
 */
export function reviewerCardStatus(
	reviewer: Pick<WorkflowReviewer, "status" | "rounds">,
	node: Pick<WorkflowNode, "state" | "pr">,
): ReviewerCardStatus {
	if (reviewer.status !== "no_pr" || (!node.pr && node.state !== "integrated")) return reviewer.status;
	const verdict = [...reviewer.rounds].reverse().find((round) => round.verdict)?.verdict;
	return verdict === "approved" || verdict === "changes_requested" ? verdict : "no_review";
}

/** The reviewer card's pill: a pass that failed reads as stuck and asks for the person; one being retried says so. */
export function reviewerCardView(
	reviewer: Pick<WorkflowReviewer, "status" | "rounds">,
	node: Pick<WorkflowNode, "state" | "pr">,
): StateView {
	const status = reviewerCardStatus(reviewer, node);
	switch (status) {
		case "failed":
			return view("needs-you", "workflow.reviewer.stuck", "alert");
		// Delegient is already trying again: nothing for the person to do yet.
		case "retrying":
			return view("in-review", "workflow.reviewer.retryingPill", "spinner");
		case "no_review":
			return view("idle", "workflow.reviewer.noReview", "dot");
		case "approved":
		case "changes_requested":
			return reviewerStateView(status);
		default:
			return reviewerPillView({ status });
	}
}

const RETURNED_WORKER_STATUSES: ReadonlySet<string> = new Set([
	"Addressing comments",
	"Background task",
	"Fixing CI failures",
	"Working",
]);

/** The reviewer asked for changes and the worker is already on them: the line between them pulses back. */
export function isReturned(node: Pick<WorkflowNode, "displayStatus">, reviewer: Pick<WorkflowReviewer, "status">): boolean {
	return reviewer.status === "changes_requested" && RETURNED_WORKER_STATUSES.has(node.displayStatus);
}

export type NextStep = {
	key: MessageKey;
	values: { round?: number; count?: number; active?: number; limit?: number };
	tone: NodeTone;
	/** Sub-issue numbers the card lists into the message's `{{issues}}`. */
	issues?: number[];
};

export type NextStepContext = {
	/** Sub-issue numbers of the dependencies that are not integrated yet. */
	pendingIssues?: readonly number[];
	/** The queue's capacity wait, when the worker has no place yet. */
	noPlace?: { active: number; limit: number } | null;
};

const step = (key: MessageKey, tone: NodeTone, values: NextStep["values"] = {}): NextStep => ({ key, tone, values });

/** «Fix what round N asked» while the newest verdict is a request for changes; otherwise the PR's own comments. */
function changesStep(reviewer: Pick<WorkflowReviewer, "rounds"> | null): NextStep {
	const last = [...(reviewer?.rounds ?? [])].reverse().find((round) => round.verdict);
	return last?.verdict === "changes_requested"
		? step("workflow.next.fixRound", "failure", { round: last.round })
		: step("workflow.next.fixComments", "failure");
}

function waitingDepsStep(pending: readonly number[]): NextStep | null {
	if (pending.length === 0) return null;
	return { ...step("workflow.next.waitingDeps" as MessageKey, "idle", { count: pending.length }), issues: [...pending] };
}

/**
 * The card's «next» line: what is missing or what happens next for this worker. It follows the
 * same status the pill prints (`workerPillView`), and is null when the pill and the progress bar
 * already say everything.
 */
export function workerNextStep(
	node: Pick<WorkflowNode, "state" | "displayStatus" | "activeAfterIntegration" | "pr">,
	reviewer: Pick<WorkflowReviewer, "status" | "rounds"> | null,
	{ pendingIssues = [], noPlace = null }: NextStepContext = {},
): NextStep | null {
	if (node.activeAfterIntegration) return step("workflow.next.activeAfterIntegration", "needs-you");
	if (node.state === "integrated") return null;
	if (!node.displayStatus) return sessionlessStep(node.state, reviewer, pendingIssues, noPlace);
	switch (node.displayStatus) {
		case "Working":
		case "Background task":
			return reviewer?.status === "changes_requested" ? changesStep(reviewer) : null;
		case "Addressing comments":
		case "Changes requested":
			return changesStep(reviewer);
		case "Fixing CI failures":
		case "CI failing":
			return step("workflow.next.fixCi", "failure");
		case "Merge conflicts":
			return step("workflow.next.resolveConflicts", "failure");
		case "Needs input":
		case "Blocked":
			return step("workflow.next.answer", "needs-you");
		case "Your review":
			return step("workflow.next.yourReview", "in-review");
		case "Commented":
			return step("workflow.next.readComments", "in-review");
		case "Needs orchestrator":
			return step("workflow.next.orchestrator", "idle");
		case "Awaiting review":
		case "Reviewing":
		case "Review failed":
		case "Retrying review":
		case "Review cancelled":
			return step("workflow.next.review", "idle");
		case "Checking":
			return step("workflow.next.ci", "idle");
		case "Waiting on base PR":
			return step("workflow.next.basePr", "idle");
		case "Draft":
			return step("workflow.next.draft", "idle");
		case "Mergeable":
		case "Approved":
			return step("workflow.next.ready", "ready");
		case "Exited":
			return step("workflow.next.exited", "failure");
		case "Interrupted":
			return step("workflow.next.interrupted", "idle");
		case "No signal":
			return step("workflow.next.noSignal", "idle");
		case "Idle":
			return node.pr ? null : step("workflow.next.noPr", "idle");
		default:
			return null;
	}
}

/** A node without a session only has its timing state. */
function sessionlessStep(
	state: WorkflowNode["state"],
	reviewer: Pick<WorkflowReviewer, "rounds"> | null,
	pendingIssues: readonly number[],
	noPlace: { active: number; limit: number } | null,
): NextStep | null {
	switch (state) {
		case "waiting_deps":
			return waitingDepsStep(pendingIssues);
		case "queued":
			return noPlace ? step("workflow.next.noPlace", "idle", { active: noPlace.active, limit: noPlace.limit }) : null;
		case "waiting_ci":
			return step("workflow.next.ci", "idle");
		case "in_review":
			return step("workflow.next.review", "idle");
		case "fixing":
			return changesStep(reviewer);
		case "waiting_human":
			return step("workflow.next.answer", "needs-you");
		case "ready_to_integrate":
			return step("workflow.next.ready", "ready");
		case "failed":
			return step("workflow.next.exited", "failure");
		default:
			return null;
	}
}
