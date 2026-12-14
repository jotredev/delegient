import { describe, expect, it } from "vitest";
import { liveRates, openSegment, segmentClass, segmentColor, segmentsToTimeline, segmentSeconds, timeBreakdown, workerSegments } from "./workflow-time-model";
import type { WorkflowSegment } from "./workflow-panel-model";

const T0 = Date.parse("2026-12-10T10:00:00Z");
const at = (minutes: number) => new Date(T0 + minutes * 60_000).toISOString();
let id = 0;
const seg = (state: string, from: number, to: number | null, extra: Partial<WorkflowSegment> = {}): WorkflowSegment => ({
	endedAt: to === null ? null : at(to),
	id: ++id,
	nodeId: "node-1",
	startedAt: at(from),
	state,
	subjectId: "worker-1",
	subjectKind: "worker",
	...extra,
});
const NOW = T0 + 100 * 60_000;
const label = (state: string) => `L:${state}`;

describe("segment classes", () => {
	it("splits states the way the daemon counts them", () => {
		expect(["working", "fixing"].map(segmentClass)).toEqual(["work", "work"]);
		expect(["queued", "waiting_deps", "waiting_ci", "in_review", "waiting_human", "ready_to_integrate"].map(segmentClass)).toEqual(Array(6).fill("wait"));
		expect(segmentClass("stopped")).toBe("stopped");
		expect(segmentClass("integrated")).toBe("other");
		expect(segmentClass("whatever")).toBe("other");
	});

	it("colours from existing tokens only, and falls back to muted", () => {
		expect(segmentColor("working")).toBe("var(--color-status-working)");
		expect(segmentColor("waiting_ci")).toBe("var(--color-status-validating)");
		expect(segmentColor("stopped")).toBe("var(--color-text-passive)");
		expect(segmentColor("nope")).toBe("var(--color-muted-foreground)");
	});
});

describe("workerSegments", () => {
	it("keeps one node's worker segments, oldest first, and drops reviewer segments", () => {
		const list = [seg("in_review", 30, 40), seg("working", 0, 30), seg("in_review", 30, 40, { subjectKind: "reviewer" }), seg("working", 0, 5, { nodeId: "node-2" })];
		expect(workerSegments(list, "node-1").map((s) => s.state)).toEqual(["working", "in_review"]);
	});
});

describe("timeBreakdown", () => {
	it("lists counted states and keeps stopped time apart, never counted", () => {
		const list = [seg("queued", 0, 5), seg("working", 5, 30), seg("stopped", 30, 60), seg("working", 60, 70), seg("integrated", 70, 71)];
		const shares = timeBreakdown(list, NOW);
		expect(shares).toEqual([
			{ counted: true, seconds: 300, state: "queued", wait: true },
			{ counted: true, seconds: 35 * 60, state: "working", wait: false },
			{ counted: false, seconds: 30 * 60, state: "stopped", wait: false },
		]);
		const countedTotal = shares.filter((s) => s.counted).reduce((sum, s) => sum + s.seconds, 0);
		expect(countedTotal).toBe(40 * 60);
	});

	it("a 30 min stopped segment changes nothing in the counted total", () => {
		const base = [seg("working", 0, 10)];
		const withStop = [...base, seg("stopped", 10, 40)];
		const total = (list: WorkflowSegment[]) => timeBreakdown(list, NOW).filter((s) => s.counted).reduce((sum, s) => sum + s.seconds, 0);
		expect(total(withStop)).toBe(total(base));
	});

	it("counts an open segment up to now", () => {
		expect(segmentSeconds(seg("working", 90, null), NOW)).toBe(600);
	});
});

describe("liveRates", () => {
	it("runs both clocks while the agent works", () => {
		expect(liveRates([seg("working", 0, null)])).toEqual({ elapsed: 1, stopped: false, work: 1 });
	});
	it("runs only the elapsed clock while waiting (a queued worker has 0 work)", () => {
		expect(liveRates([seg("queued", 0, null)])).toEqual({ elapsed: 1, stopped: false, work: 0 });
	});
	it("freezes both while stopped", () => {
		expect(liveRates([seg("working", 0, 10), seg("stopped", 10, null)])).toEqual({ elapsed: 0, stopped: true, work: 0 });
	});
	it("is still when nothing is open", () => {
		expect(liveRates([seg("working", 0, 10)])).toEqual({ elapsed: 0, stopped: false, work: 0 });
		expect(openSegment([seg("working", 0, 10)])).toBeNull();
	});
});

describe("segmentsToTimeline", () => {
	it("makes a row per state in first-seen order and a bar per segment", () => {
		const list = [seg("queued", 0, 5), seg("working", 5, 30), seg("stopped", 30, 60), seg("working", 60, null)];
		const timeline = segmentsToTimeline(list, "node-1", label);
		expect(timeline.rows).toEqual([
			{ id: "queued", label: "L:queued" },
			{ id: "working", label: "L:working" },
			{ id: "stopped", label: "L:stopped" },
		]);
		expect(timeline.items.map((item) => [item.rowId, item.end === null])).toEqual([["queued", false], ["working", false], ["stopped", false], ["working", true]]);
		expect(timeline.items[2]).toMatchObject({ color: "var(--color-text-passive)", stopped: true });
		expect(timeline.items[1]?.stopped).toBeUndefined();
		expect(timeline.live).toBe(true);
	});

	it("is not live when the open segment is stopped, nor when everything is closed", () => {
		expect(segmentsToTimeline([seg("working", 0, 10), seg("stopped", 10, null)], "node-1", label).live).toBe(false);
		expect(segmentsToTimeline([seg("working", 0, 10)], "node-1", label).live).toBe(false);
	});
});
