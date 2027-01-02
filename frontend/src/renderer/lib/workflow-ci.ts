import type { MessageKey } from "../i18n/messages";
import type { WorkflowPlan } from "./workflow-graph";
import type { StateView } from "./workflow-presentation";

export type CiCheck = NonNullable<NonNullable<WorkflowPlan["finalPr"]>["checks"]>[number];
export type CiState = "waiting" | "running" | "passed" | "failed" | "none";

/** How long a commit's checks get to start before an empty list means nothing checks it. */
export const NO_CHECKS_AFTER_MS = 2 * 60_000;
/** Checks the card lists; the panel lists them all. */
export const CI_CARD_CHECKS = 5;

const failed = (check: CiCheck) => check.status === "failed" || check.status === "cancelled";
const running = (check: CiCheck) => check.status === "in_progress" || check.status === "queued" || check.status === "unknown";

/** The CI of the final PR's current commit. */
export function ciState(finalPr: WorkflowPlan["finalPr"], now: number): CiState {
	if (!finalPr?.number) return "waiting";
	const checks = finalPr.checks ?? [];
	if (checks.length === 0) {
		if (finalPr.ci === "passing") return "passed";
		if (finalPr.ci === "failing") return "failed";
		if (finalPr.ci === "pending") return "running";
		const seen = finalPr.checksObservedAt ? Date.parse(finalPr.checksObservedAt) : Number.NaN;
		return now - seen >= NO_CHECKS_AFTER_MS ? "none" : "waiting";
	}
	if (checks.some(failed)) return "failed";
	return checks.some(running) ? "running" : "passed";
}

const VIEWS: Record<CiState, { view: Pick<StateView, "tone" | "glyph">; labelKey: MessageKey }> = {
	waiting: { view: { tone: "idle", glyph: "dot" }, labelKey: "workflow.ci.card.waiting" },
	running: { view: { tone: "validating", glyph: "spinner" }, labelKey: "workflow.ci.card.running" },
	passed: { view: { tone: "ready", glyph: "check" }, labelKey: "workflow.ci.card.passed" },
	failed: { view: { tone: "failure", glyph: "alert" }, labelKey: "workflow.ci.card.failed" },
	none: { view: { tone: "idle", glyph: "dot" }, labelKey: "workflow.ci.card.none" },
};

export const ciStateView = (state: CiState) => VIEWS[state];

const rank = (check: CiCheck) => (failed(check) ? 0 : check.status === "in_progress" ? 1 : running(check) ? 2 : 3);

/** Failing checks first, then the running ones; otherwise the order they came in. */
export function sortChecks(checks: readonly CiCheck[]): CiCheck[] {
	return [...checks].sort((a, b) => rank(a) - rank(b));
}
