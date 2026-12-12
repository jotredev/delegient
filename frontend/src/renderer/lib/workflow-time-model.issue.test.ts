import { describe, expect, it } from "vitest";
import { demoPlanTime } from "../dev/workflow-demo-panels";
import { workflowDemoPlan } from "../dev/workflow-demo-fixture";
import type { WorkflowNode } from "./workflow-graph";
import type { WorkflowSegment } from "./workflow-panel-model";
import { issueTimeRows, workClock, workersToTimeline } from "./workflow-time-model";

const plan = workflowDemoPlan("midflight", "orch");
const node = (number: number) => plan.nodes.find((n) => n.subIssue.number === number) as WorkflowNode;
const NOW = Date.now();
const time = demoPlanTime("midflight", NOW);
const label = (state: string) => `L:${state}`;
const rowLabel = (n: WorkflowNode) => `#${n.subIssue.number} · ${n.agent}`;

describe("workersToTimeline", () => {
	it("draws one row per sub-issue and one bar per worker segment, stopped as a dashed gap", () => {
		const timeline = workersToTimeline(plan, time.segments, label, rowLabel);
		expect(timeline.rows.map((row) => row.label)).toEqual(["#41 · claude-code", "#42 · codex", "#43 · claude-code", "#44 · claude-code"]);
		const stopped = timeline.items.filter((item) => item.stopped);
		expect(stopped.length).toBeGreaterThan(0);
		expect(stopped.every((item) => item.rowId === "node-42")).toBe(true);
		expect(timeline.items.every((item) => timeline.rows.some((row) => row.id === item.rowId))).toBe(true);
	});

	it("leaves reviewer segments out", () => {
		const reviewer: WorkflowSegment = { endedAt: null, id: 9999, nodeId: "node-41", startedAt: new Date(NOW - 60_000).toISOString(), state: "reviewing", subjectId: "review-41", subjectKind: "reviewer" };
		const timeline = workersToTimeline(plan, [...time.segments, reviewer], label, rowLabel);
		expect(timeline.items.some((item) => item.id === "9999")).toBe(false);
	});

	it("is live while any counted segment is open, and not for a stopped one", () => {
		expect(workersToTimeline(plan, time.segments, label, rowLabel).live).toBe(true);
		const closed = time.segments.map((segment) => (segment.endedAt === null ? { ...segment, endedAt: new Date(NOW).toISOString() } : segment));
		expect(workersToTimeline(plan, closed, label, rowLabel).live).toBe(false);
		const stoppedOpen = time.segments.map((segment) => (segment.endedAt === null ? { ...segment, state: "stopped" } : segment));
		expect(workersToTimeline(plan, stoppedOpen, label, rowLabel).live).toBe(false);
	});
});

describe("issueTimeRows", () => {
	it("takes each row and the total straight from the daemon's sums", () => {
		const { rows, total } = issueTimeRows(plan, time);
		expect(rows.map((row) => row.nodeId)).toEqual(["node-41", "node-42", "node-43", "node-44"]);
		expect(rows[0]?.work).toBe(time.perNode.find((entry) => entry.nodeId === "node-41")?.workSeconds);
		expect(total.work).toBe(time.totals.agentWorkSeconds);
		expect(total.wait).toBe(time.totals.waitSeconds);
		expect(total.estimate).toBe(170 * 60);
	});

	it("excludes stopped time: the sums are the daemon's and the stopped gap is in nobody's row", () => {
		const { rows } = issueTimeRows(plan, time);
		const stoppedSeconds = time.segments.filter((segment) => segment.state === "stopped").reduce((sum, segment) => sum + ((segment.endedAt ? Date.parse(segment.endedAt) : NOW) - Date.parse(segment.startedAt)) / 1000, 0);
		expect(stoppedSeconds).toBeGreaterThan(0);
		const counted = time.segments.filter((segment) => segment.state !== "stopped" && segment.state !== "integrated").reduce((sum, segment) => sum + ((segment.endedAt ? Date.parse(segment.endedAt) : NOW) - Date.parse(segment.startedAt)) / 1000, 0);
		expect(rows.reduce((sum, row) => sum + row.work + row.wait, 0)).toBeCloseTo(counted, -1);
	});

	it("has no estimate total unless every sub-issue has one, and marks a node without time as idle", () => {
		const partial = { ...plan, nodes: plan.nodes.map((n, i) => (i === 0 ? { ...n, estimateSeconds: null } : n)) };
		expect(issueTimeRows(partial, time).total.estimate).toBeNull();
		expect(issueTimeRows(plan, { ...time, perNode: [] }).rows.every((row) => row.idle)).toBe(true);
	});
});

describe("workClock", () => {
	it("follows the open segment once the plan's time is known: a stopped worker stands still", () => {
		const stopped = { ...time, segments: time.segments.map((segment) => (segment.nodeId === "node-42" && segment.endedAt === null ? { ...segment, state: "stopped" } : segment)) };
		expect(workClock(node(42), stopped, 0).rate).toBe(0);
		expect(workClock(node(43), time, 0).rate).toBe(1);
	});

	it("falls back to the node's state before the time is read", () => {
		expect(workClock(node(42), undefined, 123)).toEqual({ base: node(42).timing.workSeconds, rate: 1, since: 123 });
		expect(workClock(node(41), undefined, 123).rate).toBe(0);
	});
});
