import {
	attentionZone,
	attentionZoneOrder,
	boardAttentionZoneOrder,
	boardKanbanColumnOrder,
	getAgentActivityView as getPortableAgentActivityView,
	getAttentionZoneView as getPortableAttentionZoneView,
	getAttentionZoneViewForZone as getPortableAttentionZoneViewForZone,
	displayStatusPresentation,
	getDisplayStatusPresentation,
	reviewerStatusPresentation,
	getKanbanColumnView as getPortableKanbanColumnView,
	getSessionStatusView as getPortableSessionStatusView,
	getSessionTimelinePillView as getPortableSessionTimelinePillView,
	isAgentActivityWorking,
	isSessionIdle,
	type AgentActivityView,
	type AttentionZone,
	type AttentionZoneView,
	type KanbanColumn,
	type KanbanColumnView,
	type ProductUITranslator,
	type SessionStatusView,
	type StatusPresentation,
	type StatusTone,
	type SessionTimelinePillStatus,
	type SessionTimelinePillView,
} from "@aoagents/product-ui";
import type { TFunction } from "i18next";
import { appI18n, type MessageKey } from "../i18n";
import { toKanbanColumn, type SessionActivity, type SessionStatus } from "../types/workspace";

function translator(t: TFunction): ProductUITranslator {
	return (key, values) => t(key as MessageKey, values);
}

export function getAgentActivityView(
	activity?: SessionActivity | null,
	t: TFunction = appI18n.t,
): AgentActivityView {
	return getPortableAgentActivityView(activity, translator(t));
}

export function getSessionStatusView(
	status: SessionStatus,
	t: TFunction = appI18n.t,
): SessionStatusView {
	return getPortableSessionStatusView(status, translator(t));
}

export function getAttentionZoneView(
	status: SessionStatus,
	t: TFunction = appI18n.t,
): AttentionZoneView {
	return getPortableAttentionZoneView(status, translator(t));
}

export function getAttentionZoneViewForZone(
	zone: AttentionZone,
	t: TFunction = appI18n.t,
): AttentionZoneView {
	return getPortableAttentionZoneViewForZone(zone, translator(t));
}

export type SessionStatusDotView = {
	className: string;
	breathe: boolean;
	/** The agent is waiting on the user; the sidebar swaps the dot for a question mark. */
	needsInput?: true;
};

// Dot colour per tone of the shared presentation table. Coral (failure) matches
// the board pill; idle states stay grey.
const STATUS_TONE_DOT_CLASS: Record<StatusTone, string> = {
	working: "bg-status-working",
	"needs-you": "bg-status-needs-you",
	validating: "bg-status-validating",
	"in-review": "bg-status-in-review",
	ready: "bg-status-ready",
	merged: "bg-status-merged",
	failure: "bg-status-needs-you",
	idle: "bg-status-idle",
};

// The session dot carries two independent signals. Colour matches the card on
// the board: the lane the session sits in (building, validating, in review,
// ready; a merged PR is purple), which survives a running agent — `status` is
// activity-first, so it collapses to `working` the moment an agent wakes and
// would otherwise take every pull request tone with it. A session that needs
// the user overrides the lane with the card's needs-attention tone. Finished
// sessions (archive lane) go grey.
//
// Motion stays on raw agent activity, except once the PR is done for good
// (merged or closed): the card drops its loader there, so the dot holds still
// even if the agent keeps running.
export function getSessionStatusDotView(
	session: {
		activity?: SessionActivity | null;
		displayStatus?: string;
		kanbanColumn?: KanbanColumn;
		scmStatus?: SessionStatus;
		status: SessionStatus;
	},
	t: TFunction = appI18n.t,
): SessionStatusDotView {
	const breathe = isAgentActivityWorking(session.activity);
	const sectionStatus: SessionStatus = session.scmStatus ?? session.status;
	const dot = (className: string): SessionStatusDotView => ({ className, breathe });

	if (session.displayStatus === "Closed without merge") {
		return { className: getSessionStatusView("exited", t).dotClassName, breathe: false };
	}
	if (sectionStatus === "exited") return dot("bg-passive");
	if (sessionNeedsInput(session)) return { ...dot("bg-status-needs-you"), needsInput: true };

	// The same table row the board pill reads, so the dot and the pill never differ.
	const presentation = getDisplayStatusPresentation(session.displayStatus);
	if (presentation) {
		if (session.displayStatus === "Terminated") {
			return { className: getKanbanColumnView("archive", t).dotClassName, breathe: false };
		}
		// A merged PR is done: the dot holds still even if the agent keeps running.
		return { className: STATUS_TONE_DOT_CLASS[presentation.tone], breathe: presentation.tone === "merged" ? false : breathe };
	}
	if (sessionNeedsAttentionDot(session)) return dot("bg-status-needs-you");

	const column = toKanbanColumn(session.kanbanColumn, sectionStatus);
	// The card paints a merged PR purple inside the Ready lane; the dot follows.
	const merged = session.displayStatus ? session.displayStatus === "Merged" : sectionStatus === "merged";
	if (column === "ready" && merged) {
		return { className: getSessionStatusView("merged", t).dotClassName, breathe: false };
	}
	return dot(getKanbanColumnView(column, t).dotClassName);
}

/**
 * The things a sidebar row may flag, in order of how much they ask of the
 * user. Everything else (working aside, which has its own spinner) is quiet, so
 * the few icons that appear stand out:
 *  - "input", amber question mark: the agent stopped to ask you something
 *    (a question, a decision or a permission prompt)
 *  - "attention", red: something went wrong that you have to fix (CI failing,
 *    merge conflicts or changes requested)
 *  - "ready", green: a PR you can merge
 *  - "review", amber alert: a person's review is next (same amber as "input";
 *    the shape tells them apart)
 *  - "merged", purple and dimmed: a PR that has landed, nothing left to do
 */
export type SessionRowMarker = "input" | "attention" | "ready" | "review" | "merged";

/**
 * What a sidebar row says about its session, if anything. The daemon's display
 * status picks a row of the shared presentation table (the same one the board
 * pill and hover card read); the glyph and tone there decide the marker. Only a
 * daemon too old to send a status falls back to the coarse status and lane.
 * Idle, exited, draft, AO's active review and closed sessions get no marker:
 * they need nothing from the user, and the hover card has the detail.
 */
export function getSessionRowMarker(session: {
	activity?: SessionActivity | null;
	displayStatus?: string;
	kanbanColumn?: KanbanColumn;
	scmStatus?: SessionStatus;
	status: SessionStatus;
}): SessionRowMarker | null {
	const sectionStatus: SessionStatus = session.scmStatus ?? session.status;
	if (sectionStatus === "terminated" || session.displayStatus === "Terminated" || session.displayStatus === "Closed without merge") return null;
	if (sessionNeedsInput(session)) return "input";

	const presentation = getDisplayStatusPresentation(session.displayStatus);
	if (presentation) {
		switch (presentation.glyph) {
			case "question":
				return "input";
			case "alert":
				return presentation.tone === "failure" ? "attention" : "review";
			case "pr":
				return "ready";
			case "merge":
				return "merged";
			default:
				return null;
		}
	}

	if (session.status === "ci_failed" || session.status === "changes_requested") return "attention";
	switch (toKanbanColumn(session.kanbanColumn, sectionStatus)) {
		case "needs_review":
			return sectionStatus === "draft" ? null : "review";
		case "ready":
			if (sectionStatus === "merged") return "merged";
			return sectionStatus === "mergeable" || sectionStatus === "approved" ? "ready" : null;
		default:
			return null;
	}
}

/**
 * A sidebar row spins while its agent works, from the moment it is set up.
 * Working wins over any PR state: the agent may already be on its next PR, and
 * the hover card has the PR detail. A working-tone status in the shared table
 * (Working, Fixing CI failures, Addressing comments) spins too.
 */
export function isSessionRowWorking(session: {
	activity?: SessionActivity | null;
	displayStatus?: string;
	provisionState?: string;
}): boolean {
	if (session.displayStatus === "Terminated") return false;
	return (
		session.provisionState === "provisioning" ||
		isAgentActivityWorking(session.activity) ||
		getDisplayStatusPresentation(session.displayStatus)?.tone === "working"
	);
}

/**
 * The icon that leads a sidebar row: the working spinner while the agent works,
 * then what the user has to act on (input, CI, review), then the PR state.
 * Null leaves the quiet dot.
 */
export function getSessionRowIndicator(
	session: Parameters<typeof getSessionRowMarker>[0] & Parameters<typeof isSessionRowWorking>[0],
): "working" | SessionRowMarker | null {
	return isSessionRowWorking(session) ? "working" : getSessionRowMarker(session);
}

// The agent has stopped and is waiting on the user (a question or a decision):
// the table's question glyph (Blocked, Needs input).
export function sessionNeedsInput(session: {
	activity?: SessionActivity | null;
	displayStatus?: string;
	status: SessionStatus;
}): boolean {
	// A live prompt on the agent still outranks whatever phrase the PR says.
	if (
		session.status === "needs_input" ||
		session.activity?.state === "waiting_input" ||
		session.activity?.state === "blocked"
	) {
		return true;
	}
	return getDisplayStatusPresentation(session.displayStatus)?.glyph === "question";
}

// Failures keep the coral dot even though the person is not the one to act:
// the table's failure tone. A daemon too old to send a status falls back to the
// coarse status zone.
function sessionNeedsAttentionDot(session: { displayStatus?: string; status: SessionStatus }): boolean {
	return attentionZone(session.status) === "action";
}

export function getKanbanColumnView(
	column: KanbanColumn,
	t: TFunction = appI18n.t,
): KanbanColumnView {
	return getPortableKanbanColumnView(column, translator(t));
}

export function getSessionTimelinePillView(
	status: SessionTimelinePillStatus,
	t: TFunction = appI18n.t,
): SessionTimelinePillView {
	return getPortableSessionTimelinePillView(status, translator(t));
}

/** Live labels for the current locale (getters re-resolve on each access). */
export const attentionZoneLabel: Record<AttentionZone, string> = {
	get merge() {
		return getAttentionZoneViewForZone("merge").label;
	},
	get action() {
		return getAttentionZoneViewForZone("action").label;
	},
	get pending() {
		return getAttentionZoneViewForZone("pending").label;
	},
	get working() {
		return getAttentionZoneViewForZone("working").label;
	},
	get done() {
		return getAttentionZoneViewForZone("done").label;
	},
};

export {
	attentionZone,
	attentionZoneOrder,
	boardAttentionZoneOrder,
	boardKanbanColumnOrder,
	displayStatusPresentation,
	getDisplayStatusPresentation,
	isAgentActivityWorking,
	isSessionIdle,
	reviewerStatusPresentation,
};
export type {
	AgentActivityView,
	AttentionZone,
	AttentionZoneView,
	KanbanColumnView,
	SessionStatusView,
	SessionTimelinePillStatus,
	SessionTimelinePillView,
	StatusPresentation,
};
