import type { DashboardSession } from "./api";
import { getDisplayStatusPresentation } from "../../product-ui/src/session-presentation";
import { kanbanColumnOf } from "./agentsView";

/**
 * What leads a worker row, the desktop sidebar's rule (`getSessionRowIndicator`
 * in the renderer's session-presentation): the working lattice while the agent
 * works, then an icon only for what the user has something to do about, and a
 * quiet ring for everything else.
 *
 *  - "attention", red alert: needs you now (input, blocked, CI failing, merge
 *    conflicts, changes requested)
 *  - "review", amber alert: it is the person's turn (their review, a reviewer
 *    that did not finish, comments to answer), per the shared status table
 *  - "ready", green pull request: ready to merge
 *  - "merged", dimmed purple merge: landed, nothing left to do
 */
export type WorkerRowMarker = "attention" | "ready" | "review" | "merged";
export type WorkerRowIndicator = "working" | WorkerRowMarker | null;

type MarkerSession = DashboardSession;

const WORKING_STATUSES = new Set(["working", "detecting", "spawning"]);

export function workerNeedsInput(session: MarkerSession): boolean {
	return (
		session.status === "needs_input" ||
		session.activity === "waiting_input" ||
		session.activity === "blocked" ||
		session.displayStatus === "Blocked" ||
		session.displayStatus === "Needs input"
	);
}

/** Working wins over any PR state: the agent may already be on its next PR. */
export function workerRowWorking(session: MarkerSession): boolean {
	if (session.displayStatus === "Terminated" || session.isTerminated) return false;
	if (session.provisionState === "provisioning" || session.activity === "active") return true;
	// An older daemon sends no activity; its status says the same thing.
	return !session.activity && WORKING_STATUSES.has(session.status ?? "");
}

export function workerRowMarker(session: MarkerSession): WorkerRowMarker | null {
	const status = session.status ?? "";
	const display = session.displayStatus ?? undefined;
	if (display === "Terminated" || status === "terminated" || display === "Closed without merge") return null;

	if (workerNeedsInput(session)) return "attention";
	if (display === "CI failing" || display === "Merge conflicts" || display === "Changes requested") return "attention";
	if (!display && (status === "ci_failed" || status === "changes_requested")) return "attention";

	// The shared status table decides: a status that needs the person (their
	// review, a reviewer that did not finish, comments to answer) is the amber mark.
	const presentation = getDisplayStatusPresentation(display);
	if (presentation) {
		if (presentation.needsYou) return "review";
		if (display === "Mergeable" || display === "Approved") return "ready";
		return display === "Merged" ? "merged" : null;
	}

	// A daemon too old to send a display status: fall back to its board column.
	switch (kanbanColumnOf(session)) {
		case "needs_review":
			return status === "draft" ? null : "review";
		case "ready":
			if (status === "merged") return "merged";
			return status === "mergeable" || status === "approved" ? "ready" : null;
		default:
			return null;
	}
}

export function workerRowIndicator(session: MarkerSession): WorkerRowIndicator {
	return workerRowWorking(session) ? "working" : workerRowMarker(session);
}
