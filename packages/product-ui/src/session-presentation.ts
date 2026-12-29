import { isDisplayStatus, isKanbanColumn } from "./session-models";
import type {
	DisplayStatus,
	KanbanColumn,
	ReviewerStatus,
	SessionActivity,
	SessionActivityState,
	SessionStatus,
	SessionStatusModel,
} from "./session-models";

export type SessionPresentationMessageKey =
	| "session.statusChecking"
	| "session.statusUnavailable"
	| `activity.${SessionActivityState}`
	| `status.${SessionStatus}`
	| `zone.${AttentionZone}`
	| `column.${KanbanColumn}`
	| `timeline.${SessionTimelinePillStatus}`
	| (typeof displayStatusLabelKeys)[DisplayStatus]
	| `reviewerStatus.${string}`;

export type ProductUITranslator = (
	key: SessionPresentationMessageKey,
	values?: Readonly<Record<string, string | number>>,
) => string;

const englishLabels: Record<SessionPresentationMessageKey, string> = {
	"session.statusChecking": "Checking…",
	"session.statusUnavailable": "Unable to verify",
	"activity.active": "Working",
	"activity.idle": "Idle",
	"activity.waiting_input": "Input Needed",
	"activity.blocked": "Awaiting Decision",
	"activity.exited": "Exited",
	"activity.unknown": "Unknown",
	"status.working": "Working",
	"status.idle": "Idle",
	"status.needs_input": "Input needed",
	"status.exited": "Exited",
	"status.no_signal": "No signal",
	"status.ci_failed": "CI failed",
	"status.changes_requested": "Changes requested",
	"status.commented": "Commented",
	"status.review_pending": "Review pending",
	"status.draft": "Draft PR",
	"status.pr_open": "PR open",
	"status.approved": "Approved",
	"status.mergeable": "Ready",
	"status.merged": "Merged",
	"status.terminated": "Terminated",
	"status.unknown": "Unknown status",
	"zone.merge": "Ready to merge",
	"zone.action": "Needs you",
	"zone.pending": "In review",
	"zone.working": "Working",
	"zone.done": "Terminated",
	"column.building": "Building",
	"column.validating": "Validating",
	// This lane holds only what is the person's to act on: a review that is
	// theirs, a reviewer that did not finish, or comments to answer. The daemon
	// derives the column; the enum stays needs_review, so wording is one string
	// per locale.
	"column.needs_review": "Your turn",
	"column.ready": "Ready",
	"column.archive": "Archive",
	"timeline.no_signal": "No Signal",
	"timeline.ci_failed": "CI Failed",
	"timeline.changes_requested": "Changes Requested",
	"timeline.commented": "Commented",
	"displayStatus.working": "Working",
	"displayStatus.blocked": "Blocked",
	"displayStatus.needsInput": "Needs input",
	"displayStatus.needsOrchestrator": "Needs orchestrator",
	"displayStatus.backgroundTask": "Background task",
	"displayStatus.exited": "Exited",
	"displayStatus.noSignal": "No signal",
	"displayStatus.interrupted": "Interrupted",
	"displayStatus.idle": "Idle",
	"displayStatus.fixingCiFailures": "Fixing CI failures",
	"displayStatus.addressingComments": "Addressing comments",
	"displayStatus.checking": "Checking",
	"displayStatus.yourReview": "Your review",
	"displayStatus.reviewing": "Reviewing",
	"displayStatus.retryingReview": "Retrying review",
	"displayStatus.draft": "Draft",
	"displayStatus.awaitingReview": "Awaiting review",
	"displayStatus.reviewFailed": "Review failed",
	"displayStatus.reviewCancelled": "Review cancelled",
	"displayStatus.ciFailing": "CI failing",
	"displayStatus.mergeConflicts": "Merge conflicts",
	"displayStatus.commented": "Commented",
	"displayStatus.changesRequested": "Changes requested",
	"displayStatus.waitingOnBasePR": "Waiting on base PR",
	"displayStatus.mergeable": "Mergeable",
	"displayStatus.approved": "Approved",
	"displayStatus.merged": "Merged",
	"displayStatus.closedWithoutMerge": "Closed without merge",
	"displayStatus.terminated": "Terminated",
	"reviewerStatus.noPr": "No PR yet",
	"reviewerStatus.scheduled": "Scheduled",
	"reviewerStatus.reviewing": "Reviewing",
	"reviewerStatus.approved": "Approved",
	"reviewerStatus.changesRequested": "Requested changes",
	"reviewerStatus.cancelled": "Cancelled",
	"reviewerStatus.retrying": "Didn't finish · retrying",
	"reviewerStatus.failed": "Didn't finish · needs attention",
};

/**
 * Exhaustive mapping from the daemon's wire phrase to a stable, namespaced
 * translation key -- decoupled from the exact English wording so a future
 * phrase edit on the daemon does not silently break every locale's lookup.
 */
export const displayStatusLabelKeys: Record<DisplayStatus, `displayStatus.${string}`> = {
	Working: "displayStatus.working",
	Blocked: "displayStatus.blocked",
	"Needs input": "displayStatus.needsInput",
	"Needs orchestrator": "displayStatus.needsOrchestrator",
	"Background task": "displayStatus.backgroundTask",
	Exited: "displayStatus.exited",
	"No signal": "displayStatus.noSignal",
	Interrupted: "displayStatus.interrupted",
	Idle: "displayStatus.idle",
	"Fixing CI failures": "displayStatus.fixingCiFailures",
	"Addressing comments": "displayStatus.addressingComments",
	Reviewing: "displayStatus.reviewing",
	"Retrying review": "displayStatus.retryingReview",
	Draft: "displayStatus.draft",
	Checking: "displayStatus.checking",
	"Awaiting review": "displayStatus.awaitingReview",
	"Your review": "displayStatus.yourReview",
	"Review failed": "displayStatus.reviewFailed",
	"Review cancelled": "displayStatus.reviewCancelled",
	"CI failing": "displayStatus.ciFailing",
	"Merge conflicts": "displayStatus.mergeConflicts",
	Commented: "displayStatus.commented",
	"Changes requested": "displayStatus.changesRequested",
	"Waiting on base PR": "displayStatus.waitingOnBasePR",
	Mergeable: "displayStatus.mergeable",
	Approved: "displayStatus.approved",
	Merged: "displayStatus.merged",
	"Closed without merge": "displayStatus.closedWithoutMerge",
	Terminated: "displayStatus.terminated",
};

/**
 * Translates the daemon's `displayStatus` phrase for the current locale. A
 * phrase this build does not recognize yet (a newer daemon added one before
 * the frontend shipped a translation for it) falls back to the raw English
 * text the API guarantees is already renderable, exactly as an older client
 * without this lookup would show it.
 */
export function getDisplayStatusLabel(
	displayStatus: string,
	translate: ProductUITranslator = defaultProductUITranslator,
): string {
	if (!isDisplayStatus(displayStatus)) return displayStatus;
	return translate(displayStatusLabelKeys[displayStatus]);
}

export const defaultProductUITranslator: ProductUITranslator = (key) => englishLabels[key];

/**
 * The one presentation table every surface reads (sidebar row, board pill,
 * hover card). The daemon derives the status; this only says how to draw it.
 * `needsYou` is the person's turn: it is the only reason a status earns amber
 * or a pulse. Coral (`failure`) marks something broken that AO or the author
 * still has to fix.
 */
export type StatusTone =
	| "working"
	| "needs-you"
	| "validating"
	| "in-review"
	| "ready"
	| "merged"
	| "failure"
	| "idle";

export type StatusGlyph = "spinner" | "question" | "alert" | "pr" | "merge" | "dot";

export type StatusPresentation = {
	labelKey: SessionPresentationMessageKey;
	tone: StatusTone;
	glyph: StatusGlyph;
	spinning: boolean;
	needsYou: boolean;
};

function status(
	labelKey: SessionPresentationMessageKey,
	tone: StatusTone,
	glyph: StatusGlyph,
	needsYouFlag = false,
): StatusPresentation {
	return { labelKey, tone, glyph, spinning: glyph === "spinner", needsYou: needsYouFlag };
}

export const displayStatusPresentation: Record<DisplayStatus, StatusPresentation> = {
	Working: status("displayStatus.working", "working", "spinner"),
	Blocked: status("displayStatus.blocked", "in-review", "question", true),
	"Needs input": status("displayStatus.needsInput", "in-review", "question", true),
	"Needs orchestrator": status("displayStatus.needsOrchestrator", "idle", "dot"),
	// The turn ended but a task the worker started is still running.
	"Background task": status("displayStatus.backgroundTask", "working", "spinner"),
	"Fixing CI failures": status("displayStatus.fixingCiFailures", "working", "spinner"),
	"Addressing comments": status("displayStatus.addressingComments", "working", "spinner"),
	Draft: status("displayStatus.draft", "idle", "dot"),
	Idle: status("displayStatus.idle", "idle", "dot"),
	Interrupted: status("displayStatus.interrupted", "idle", "dot"),
	"No signal": status("displayStatus.noSignal", "idle", "dot"),
	Exited: status("displayStatus.exited", "failure", "dot"),
	Checking: status("displayStatus.checking", "validating", "dot"),
	"Awaiting review": status("displayStatus.awaitingReview", "idle", "dot"),
	Reviewing: status("displayStatus.reviewing", "validating", "spinner"),
	"Changes requested": status("displayStatus.changesRequested", "failure", "alert"),
	"CI failing": status("displayStatus.ciFailing", "failure", "alert"),
	"Merge conflicts": status("displayStatus.mergeConflicts", "failure", "alert"),
	"Review cancelled": status("displayStatus.reviewCancelled", "idle", "dot"),
	"Retrying review": status("displayStatus.retryingReview", "idle", "dot"),
	"Waiting on base PR": status("displayStatus.waitingOnBasePR", "idle", "dot"),
	"Your review": status("displayStatus.yourReview", "in-review", "alert", true),
	"Review failed": status("displayStatus.reviewFailed", "in-review", "alert", true),
	Commented: status("displayStatus.commented", "in-review", "alert", true),
	Mergeable: status("displayStatus.mergeable", "ready", "pr"),
	Approved: status("displayStatus.approved", "ready", "pr"),
	Merged: status("displayStatus.merged", "merged", "merge"),
	"Closed without merge": status("displayStatus.closedWithoutMerge", "idle", "dot"),
	Terminated: status("displayStatus.terminated", "idle", "dot"),
};

export const reviewerStatusPresentation: Record<ReviewerStatus, StatusPresentation> = {
	no_pr: status("reviewerStatus.noPr", "idle", "dot"),
	scheduled: status("reviewerStatus.scheduled", "idle", "dot"),
	reviewing: status("reviewerStatus.reviewing", "validating", "spinner"),
	approved: status("reviewerStatus.approved", "ready", "dot"),
	changes_requested: status("reviewerStatus.changesRequested", "failure", "dot"),
	cancelled: status("reviewerStatus.cancelled", "idle", "dot"),
	retrying: status("reviewerStatus.retrying", "idle", "dot"),
	failed: status("reviewerStatus.failed", "in-review", "alert"),
};

/** True when the person has to act: the only states that earn amber or a pulse. */
export function needsYou(status: DisplayStatus): boolean {
	return displayStatusPresentation[status].needsYou;
}

/**
 * Whether it is the person's turn on a session. Reads the table when the
 * daemon sent a status; only a daemon too old to send one falls back to the
 * coarse status. Terminated sessions and recovery overlays never ask for it.
 */
export function sessionNeedsYou(session: {
	activity?: SessionActivity | null;
	displayStatus?: string;
	isTerminated?: boolean;
	status: SessionStatus;
	statusPresentation?: unknown;
}): boolean {
	if (session.statusPresentation || session.isTerminated || session.status === "terminated") return false;
	if (session.displayStatus !== undefined) {
		return isDisplayStatus(session.displayStatus) && needsYou(session.displayStatus);
	}
	return (
		session.activity?.state === "blocked" ||
		session.activity?.state === "waiting_input" ||
		session.status === "needs_input" ||
		session.status === "commented"
	);
}

/** The presentation for a daemon phrase, or undefined for one this build does not know. */
export function getDisplayStatusPresentation(displayStatus: string | undefined): StatusPresentation | undefined {
	return displayStatus !== undefined && isDisplayStatus(displayStatus)
		? displayStatusPresentation[displayStatus]
		: undefined;
}

export type AgentActivityView = {
	state: SessionActivityState;
	label: string;
	tone: string;
	dotClassName: string;
	indicatorClassName: string;
	breathe: boolean;
};

type AgentActivityBase = Omit<AgentActivityView, "label" | "indicatorClassName"> & {
	labelKey: SessionPresentationMessageKey;
};

const agentActivityBases: Record<SessionActivityState, AgentActivityBase> = {
	active: {
		state: "active",
		labelKey: "activity.active",
		tone: "var(--color-status-working)",
		dotClassName: "bg-status-working",
		breathe: true,
	},
	idle: {
		state: "idle",
		labelKey: "activity.idle",
		tone: "var(--color-status-idle)",
		dotClassName: "bg-status-idle",
		breathe: false,
	},
	waiting_input: {
		state: "waiting_input",
		labelKey: "activity.waiting_input",
		tone: "var(--color-status-needs-you)",
		dotClassName: "bg-status-needs-you",
		breathe: false,
	},
	blocked: {
		state: "blocked",
		labelKey: "activity.blocked",
		tone: "var(--color-status-needs-you)",
		dotClassName: "bg-status-needs-you",
		breathe: false,
	},
	exited: {
		state: "exited",
		labelKey: "activity.exited",
		tone: "var(--color-status-exited)",
		dotClassName: "bg-status-exited",
		breathe: false,
	},
	unknown: {
		state: "unknown",
		labelKey: "activity.unknown",
		tone: "var(--color-status-unknown)",
		dotClassName: "bg-status-unknown",
		breathe: false,
	},
};

export function getAgentActivityView(
	activity?: SessionActivity | null,
	translate: ProductUITranslator = defaultProductUITranslator,
): AgentActivityView {
	const state = activity?.state ?? "unknown";
	const base = agentActivityBases[state] ?? agentActivityBases.unknown;
	const { labelKey, ...view } = base;
	return {
		...view,
		label: translate(labelKey),
		indicatorClassName: `${view.dotClassName}${view.breathe ? " animate-status-pulse" : ""}`,
	};
}

export function isAgentActivityWorking(activity?: SessionActivity | null): boolean {
	return activity?.state === "active";
}

export type SessionStatusView = {
	label: string;
	className: string;
	/** Same tone as `className`, for surfaces that paint a dot instead of text. */
	dotClassName: string;
	cardClassName?: string;
};

const sessionStatusStyles: Record<SessionStatus, Omit<SessionStatusView, "label">> = {
	working: { className: "text-status-working", dotClassName: "bg-status-working" },
	idle: { className: "text-status-idle", dotClassName: "bg-status-idle" },
	needs_input: { className: "text-status-needs-you", dotClassName: "bg-status-needs-you" },
	exited: { className: "text-status-exited", dotClassName: "bg-status-exited" },
	no_signal: { className: "text-status-unknown", dotClassName: "bg-status-unknown" },
	ci_failed: { className: "text-status-exited", dotClassName: "bg-status-exited" },
	changes_requested: { className: "text-status-needs-you", dotClassName: "bg-status-needs-you" },
	commented: { className: "text-status-in-review", dotClassName: "bg-status-in-review" },
	review_pending: { className: "text-status-in-review", dotClassName: "bg-status-in-review" },
	draft: { className: "text-status-in-review", dotClassName: "bg-status-in-review" },
	pr_open: { className: "text-status-in-review", dotClassName: "bg-status-in-review" },
	approved: { className: "text-status-ready", dotClassName: "bg-status-ready" },
	mergeable: { className: "text-status-ready", dotClassName: "bg-status-ready" },
	merged: { className: "text-status-merged", dotClassName: "bg-status-merged" },
	terminated: {
		className: "text-status-terminated-foreground",
		dotClassName: "bg-status-terminated",
		cardClassName: "session-card-terminated",
	},
	unknown: { className: "text-status-unknown", dotClassName: "bg-status-unknown" },
};

export function getSessionStatusView(
	status: SessionStatus,
	translate: ProductUITranslator = defaultProductUITranslator,
): SessionStatusView {
	const normalizedStatus = sessionStatusStyles[status] ? status : "unknown";
	return {
		...sessionStatusStyles[normalizedStatus],
		label: translate(`status.${normalizedStatus}`),
	};
}

export type AttentionZone = "merge" | "action" | "pending" | "working" | "done";

export type AttentionZoneView = {
	zone: AttentionZone;
	label: string;
	glow: string;
	dot: string;
	dotGlow: boolean;
	titleClassName: string;
	dotClassName: string;
};

type AttentionZoneBase = Omit<AttentionZoneView, "label"> & {
	labelKey: SessionPresentationMessageKey;
};

const attentionZoneBases: Record<AttentionZone, AttentionZoneBase> = {
	working: {
		zone: "working",
		labelKey: "zone.working",
		glow: "color-mix(in srgb, var(--color-status-working) 7%, transparent)",
		dot: "var(--color-status-working)",
		dotGlow: true,
		titleClassName: "text-status-working",
		dotClassName: "bg-status-working",
	},
	action: {
		zone: "action",
		labelKey: "zone.action",
		glow: "color-mix(in srgb, var(--color-status-needs-you) 6%, transparent)",
		dot: "var(--color-status-needs-you)",
		dotGlow: true,
		titleClassName: "text-status-needs-you",
		dotClassName: "bg-status-needs-you",
	},
	pending: {
		zone: "pending",
		labelKey: "zone.pending",
		glow: "color-mix(in srgb, var(--color-status-in-review) 5%, transparent)",
		dot: "var(--color-status-in-review)",
		dotGlow: false,
		titleClassName: "text-status-in-review",
		dotClassName: "bg-status-in-review",
	},
	merge: {
		zone: "merge",
		labelKey: "zone.merge",
		glow: "color-mix(in srgb, var(--color-status-ready) 7%, transparent)",
		dot: "var(--color-status-ready)",
		dotGlow: true,
		titleClassName: "text-status-ready",
		dotClassName: "bg-status-ready",
	},
	done: {
		zone: "done",
		labelKey: "zone.done",
		glow: "var(--color-overlay-faint)",
		dot: "var(--color-status-terminated)",
		dotGlow: false,
		titleClassName: "text-status-terminated-foreground",
		dotClassName: "bg-status-terminated",
	},
};

export const attentionZoneOrder: AttentionZone[] = ["merge", "action", "pending", "working", "done"];
export const boardAttentionZoneOrder: AttentionZone[] = ["working", "action", "pending", "merge"];

/**
 * Board lanes in delivery order: building -> validating -> in review ->
 * ready. The middle two are the same review-feedback loop seen from either
 * side: validating while AO turns it, in review while a person does.
 * `archive` is deliberately absent — terminated sessions render in the archive
 * sheet, not as a lane.
 */
export const boardKanbanColumnOrder: KanbanColumn[] = [
	"building",
	"validating",
	"needs_review",
	"ready",
];

/**
 * Resolve the lane a session belongs in. The daemon derives the column from
 * durable delivery facts and clients render what it sends; this only fills the
 * gap when the field is absent or unrecognized.
 *
 * The fallback keeps the placement the session already had. A daemon that
 * predates `kanbanColumn` still reports `status`, and mapping that through the
 * attention zone reproduces exactly the lane the board used before the column
 * existed — so a mixed-version upgrade leaves cards where the user last saw
 * them instead of collapsing every live session into the leftmost lane.
 */
export function toKanbanColumn(column: string | undefined, status: SessionStatus): KanbanColumn {
	if (column && isKanbanColumn(column)) return column;
	switch (attentionZone(status)) {
		case "merge":
			return "ready";
		case "action":
			return "needs_review";
		case "pending":
			return "validating";
		case "done":
			return "archive";
		case "working":
			return "building";
	}
}

export type KanbanColumnView = {
	column: KanbanColumn;
	label: string;
	glow: string;
	dot: string;
	dotGlow: boolean;
	titleClassName: string;
	dotClassName: string;
};

type KanbanColumnBase = Omit<KanbanColumnView, "label"> & {
	labelKey: SessionPresentationMessageKey;
};

const kanbanColumnBases: Record<KanbanColumn, KanbanColumnBase> = {
	building: {
		column: "building",
		labelKey: "column.building",
		glow: "color-mix(in srgb, var(--color-status-working) 7%, transparent)",
		dot: "var(--color-status-working)",
		dotGlow: true,
		titleClassName: "text-status-working",
		dotClassName: "bg-status-working",
	},
	validating: {
		column: "validating",
		labelKey: "column.validating",
		glow: "color-mix(in srgb, var(--color-status-validating) 5%, transparent)",
		dot: "var(--color-status-validating)",
		dotGlow: false,
		titleClassName: "text-status-validating",
		dotClassName: "bg-status-validating",
	},
	needs_review: {
		column: "needs_review",
		labelKey: "column.needs_review",
		glow: "color-mix(in srgb, var(--color-status-in-review) 5%, transparent)",
		dot: "var(--color-status-in-review)",
		dotGlow: false,
		titleClassName: "text-status-in-review",
		dotClassName: "bg-status-in-review",
	},
	ready: {
		column: "ready",
		labelKey: "column.ready",
		glow: "color-mix(in srgb, var(--color-status-ready) 7%, transparent)",
		dot: "var(--color-status-ready)",
		dotGlow: true,
		titleClassName: "text-status-ready",
		dotClassName: "bg-status-ready",
	},
	archive: {
		column: "archive",
		labelKey: "column.archive",
		glow: "var(--color-overlay-faint)",
		dot: "var(--color-status-terminated)",
		dotGlow: false,
		titleClassName: "text-status-terminated-foreground",
		dotClassName: "bg-status-terminated",
	},
};

export function getKanbanColumnView(
	column: KanbanColumn,
	translate: ProductUITranslator = defaultProductUITranslator,
): KanbanColumnView {
	const { labelKey, ...view } = kanbanColumnBases[column];
	return { ...view, label: translate(labelKey) };
}

export function attentionZone(input: SessionStatus | SessionStatusModel): AttentionZone {
	const status = typeof input === "string" ? input : input.status;
	switch (status) {
		case "merged":
		case "approved":
		case "mergeable":
			return "merge";
		case "terminated":
			return "done";
		case "needs_input":
		case "exited":
		case "no_signal":
		case "ci_failed":
		case "changes_requested":
		case "commented":
		case "unknown":
			return "action";
		case "review_pending":
		case "pr_open":
		case "draft":
			return "pending";
		case "working":
		case "idle":
			return "working";
	}
}

export function getAttentionZoneView(
	status: SessionStatus,
	translate: ProductUITranslator = defaultProductUITranslator,
): AttentionZoneView {
	return getAttentionZoneViewForZone(attentionZone(status), translate);
}

export function getAttentionZoneViewForZone(
	zone: AttentionZone,
	translate: ProductUITranslator = defaultProductUITranslator,
): AttentionZoneView {
	const { labelKey, ...view } = attentionZoneBases[zone];
	return { ...view, label: translate(labelKey) };
}

export type SessionTimelinePillStatus = Extract<
	SessionStatus,
	"no_signal" | "ci_failed" | "changes_requested" | "commented"
>;

export type SessionTimelinePillView = {
	label: string;
	tone: string;
	breathe: boolean;
};

const sessionTimelinePillBases: Record<
	SessionTimelinePillStatus,
	{ labelKey: SessionPresentationMessageKey; tone: string; breathe: boolean }
> = {
	no_signal: {
		labelKey: "timeline.no_signal",
		tone: "var(--color-status-unknown)",
		breathe: false,
	},
	ci_failed: {
		labelKey: "timeline.ci_failed",
		tone: "var(--color-status-exited)",
		breathe: false,
	},
	changes_requested: {
		labelKey: "timeline.changes_requested",
		tone: "var(--color-status-needs-you)",
		breathe: false,
	},
	commented: {
		labelKey: "timeline.commented",
		tone: "var(--color-status-in-review)",
		breathe: false,
	},
};

export function getSessionTimelinePillView(
	status: SessionTimelinePillStatus,
	translate: ProductUITranslator = defaultProductUITranslator,
): SessionTimelinePillView {
	const base = sessionTimelinePillBases[status];
	return {
		label: translate(base.labelKey),
		tone: base.tone,
		breathe: base.breathe,
	};
}

export function isSessionIdle(session: SessionStatusModel): boolean {
	return session.status === "idle";
}
