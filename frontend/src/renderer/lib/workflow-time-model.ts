import type { TimelineItemSpec, TimelineRowSpec } from "./charts/timeline-option";
import type { WorkflowSegment } from "./workflow-panel-model";

/**
 * How the daemon counts a node's time (`backend/internal/domain/workflow_state.go`): the agent is working in
 * `working` and `fixing`, waiting in the states below, and `stopped` time is excluded from every total.
 */
const WORK_STATES: ReadonlySet<string> = new Set(["working", "fixing"]);
const WAIT_STATES: ReadonlySet<string> = new Set(["waiting_deps", "queued", "waiting_ci", "in_review", "waiting_human", "ready_to_integrate"]);

export type SegmentClass = "work" | "wait" | "stopped" | "other";

export function segmentClass(state: string): SegmentClass {
	if (WORK_STATES.has(state)) return "work";
	if (WAIT_STATES.has(state)) return "wait";
	return state === "stopped" ? "stopped" : "other";
}

/** The token each state is drawn with: the same colours the board uses for the same moments. `stopped` is only an outline. */
const SEGMENT_COLOR: Record<string, string> = {
	working: "var(--color-status-working)",
	fixing: "var(--color-status-exited)",
	waiting_ci: "var(--color-status-validating)",
	in_review: "var(--color-status-in-review)",
	ready_to_integrate: "var(--color-status-ready)",
	integrated: "var(--color-status-merged)",
	waiting_human: "var(--color-status-needs-you)",
	queued: "var(--color-muted-foreground)",
	waiting_deps: "var(--color-muted-foreground)",
	stopped: "var(--color-text-passive)",
};

export function segmentColor(state: string): string {
	return SEGMENT_COLOR[state] ?? "var(--color-muted-foreground)";
}

/** One node's worker segments, oldest first. Reviewer segments are left out: their time already sits in the worker's waiting states. */
export function workerSegments(segments: readonly WorkflowSegment[], nodeId: string): WorkflowSegment[] {
	return segments.filter((segment) => segment.nodeId === nodeId && segment.subjectKind === "worker").sort((a, b) => Date.parse(a.startedAt) - Date.parse(b.startedAt));
}

const endOf = (segment: WorkflowSegment, nowMs: number) => (segment.endedAt === null ? nowMs : Date.parse(segment.endedAt));

export function segmentSeconds(segment: WorkflowSegment, nowMs: number): number {
	return Math.max(0, Math.floor((endOf(segment, nowMs) - Date.parse(segment.startedAt)) / 1000));
}

/** The segment that is still open, if any. */
export function openSegment(segments: readonly WorkflowSegment[]): WorkflowSegment | null {
	return segments.find((segment) => segment.endedAt === null) ?? null;
}

/**
 * How fast each clock runs right now, from the open segment: work counts only in a working state, the time since launch
 * in any counted state, and a stopped or final segment freezes both.
 */
export function liveRates(segments: readonly WorkflowSegment[]): { work: 0 | 1; elapsed: 0 | 1; stopped: boolean } {
	const open = openSegment(segments);
	const kind = open ? segmentClass(open.state) : "other";
	return { elapsed: kind === "work" || kind === "wait" ? 1 : 0, stopped: kind === "stopped", work: kind === "work" ? 1 : 0 };
}

export type TimeShare = { state: string; seconds: number; /** Counts toward the totals and the percentages. */ counted: boolean; /** Time spent waiting, not working. */ wait: boolean };

/** Seconds per state in the order the states first appear. Stopped time is listed with `counted: false`; final states are left out. */
export function timeBreakdown(segments: readonly WorkflowSegment[], nowMs: number): TimeShare[] {
	const byState = new Map<string, number>();
	for (const segment of segments) {
		if (segmentClass(segment.state) === "other") continue;
		byState.set(segment.state, (byState.get(segment.state) ?? 0) + segmentSeconds(segment, nowMs));
	}
	return [...byState].map(([state, seconds]) => ({ counted: segmentClass(state) !== "stopped", seconds, state, wait: segmentClass(state) === "wait" }));
}

/** The chart's rows (one per state, in first-seen order) and bars for one node. */
export function segmentsToTimeline(segments: readonly WorkflowSegment[], nodeId: string, labelOf: (state: string) => string): { rows: TimelineRowSpec[]; items: TimelineItemSpec[]; live: boolean } {
	const own = workerSegments(segments, nodeId);
	const states = [...new Set(own.map((segment) => segment.state))];
	const open = openSegment(own);
	return {
		items: own.map((segment) => ({
			color: segmentColor(segment.state),
			end: segment.endedAt === null ? null : Date.parse(segment.endedAt),
			id: String(segment.id),
			label: labelOf(segment.state),
			rowId: segment.state,
			start: Date.parse(segment.startedAt),
			...(segment.state === "stopped" ? { stopped: true } : {}),
		})),
		// The «ahora» line belongs to a node whose clock is running; a stopped or finished node has none.
		live: open !== null && segmentClass(open.state) !== "stopped" && segmentClass(open.state) !== "other",
		rows: states.map((state) => ({ id: state, label: labelOf(state) })),
	};
}
