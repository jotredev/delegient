import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoNodeTime } from "../../../dev/workflow-demo-panels";
import { TooltipProvider } from "../../ui/tooltip";

const { nodeTime, charts } = vi.hoisted(() => ({ nodeTime: vi.fn(), charts: { timeline: [] as Record<string, unknown>[], bar: [] as Record<string, unknown>[] } }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchWorkflowNodeTime: nodeTime,
	workflowPanelKeys: { nodeTime: (plan: string, node: string) => ["nt", plan, node] },
}));
vi.mock("../../charts/LazyCharts", () => ({
	LazyTimelineChart: (props: Record<string, unknown>) => {
		charts.timeline.push(props);
		return <div data-testid="timeline-chart" />;
	},
	LazyStackedBarChart: (props: Record<string, unknown>) => {
		charts.bar.push(props);
		return <div data-testid="bar-chart" />;
	},
}));

import { WorkerTimeTab } from "./WorkerTimeTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (n: number) => plan.nodes.find((node) => node.subIssue.number === n) as (typeof plan.nodes)[number];

function show(n: number, node = nodeOf(n)) {
	return render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<WorkerTimeTab node={node} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

const last = <T,>(list: T[]) => list[list.length - 1] as T;
const T0 = Date.parse("2026-12-10T10:00:00Z");
const at = (minutes: number) => new Date(T0 + minutes * 60_000).toISOString();
const seg = (id: number, state: string, from: number, to: number | null) => ({ endedAt: to === null ? null : at(to), id, nodeId: "node-44", startedAt: at(from), state, subjectId: "worker-44", subjectKind: "worker" as const });

beforeEach(() => {
	vi.clearAllMocks();
	charts.timeline.length = 0;
	charts.bar.length = 0;
	nodeTime.mockImplementation(async (_plan: string, node: string) => demoNodeTime("midflight", node, Date.now()));
});

describe("WorkerTimeTab", () => {
	it("counts only what the daemon counts: a 30 min stopped gap changes nothing (#42)", async () => {
		show(42);
		const work = await screen.findByTestId("work-clock");
		expect(work.textContent).toMatch(/^45m 0[0-2]s$/);
		expect(screen.getByTestId("estimate-diff")).toHaveTextContent("under the estimate");
	});

	it("lists stopped time apart, never in the percentages, and as a dashed «Stopped» row in the log (#42)", async () => {
		show(42);
		const stopped = await screen.findByTestId("breakdown-stopped");
		expect(stopped).toHaveTextContent("Stopped · does not count");
		expect(stopped).toHaveTextContent("30m 0s");
		expect(screen.getByTestId("breakdown-stopped-legend")).toHaveTextContent("Delegient was closed or the computer was asleep or off");
		const rows = screen.getAllByTestId("breakdown-row");
		const shares = rows.map((row) => /(\d+) %/.exec(row.textContent ?? "")?.[1]).map(Number);
		expect(shares.reduce((sum, n) => sum + n, 0)).toBe(100);
		const log = screen.getAllByTestId("segment-row").find((row) => row.getAttribute("data-segment-state") === "stopped") as HTMLElement;
		expect(within(log).getByText("Stopped")).toBeTruthy();
		expect(log).toHaveTextContent("does not count");
	});

	it("gives the chart the stopped bar as a dashed outline and the line «now» only while a counted segment is open (#42)", async () => {
		show(42);
		await screen.findByTestId("timeline-chart");
		const props = last(charts.timeline) as { items: { stopped?: boolean; color: string; rowId: string }[]; live: boolean; rows: { id: string }[] };
		expect(props.rows.map((row) => row.id)).toEqual(["queued", "working", "stopped"]);
		expect(props.items.find((item) => item.rowId === "stopped")).toMatchObject({ color: "var(--color-text-passive)", stopped: true });
		expect(props.live).toBe(true);
		const bar = last(charts.bar) as { parts: { id: string; value: number }[] };
		expect(bar.parts.map((part) => part.id)).toEqual(["queued", "working"]);
	});

	it("shows a finished worker's closed segments with no «now» (#41)", async () => {
		show(41);
		await screen.findByTestId("timeline-chart");
		expect((last(charts.timeline) as { live: boolean }).live).toBe(false);
		expect(screen.getByTestId("elapsed-clock").parentElement).toHaveTextContent("until it was integrated");
		expect(screen.getByTestId("work-clock").textContent).toMatch(/^52m 00s$/);
		expect(screen.getByTestId("estimate-diff")).toHaveTextContent("+7m 0s over the estimate");
		expect(screen.queryByTestId("time-overrun")).toBeNull();
		expect(screen.queryByTestId("breakdown-stopped-legend")).toBeNull();
	});

	it("warns about an overrun with the formatted durations and shows the rework (#43)", async () => {
		show(43);
		const alert = await screen.findByTestId("time-overrun");
		expect(alert).toHaveTextContent(/working for 1h 3\d+m, far more than estimated \(45m 0s\)/);
		expect(screen.getByTestId("rework")).toHaveTextContent(/Rework: .* fixing what the reviewer asked for \(and still going\)/);
		expect(last(charts.timeline) as { live: boolean }).toMatchObject({ live: true });
	});

	it("an open segment reads «now» in the log and its duration ticks", async () => {
		show(43);
		await screen.findByTestId("time-log");
		const open = screen.getAllByTestId("segment-row").find((row) => row.getAttribute("data-segment-state") === "fixing") as HTMLElement;
		expect(open).toHaveTextContent("now");
		expect(open.querySelector("[data-live='true']")).not.toBeNull();
	});

	it("a worker still queued has 0 work and a ticking «queued» clock; no estimate means no difference", async () => {
		nodeTime.mockResolvedValue({ perNode: { elapsedSeconds: 1500, nodeId: "node-44", reworkSeconds: 0, waitSeconds: 1500, workSeconds: 0 }, segments: [seg(1, "queued", -25, null)], serverNow: at(0) });
		const node = { ...nodeOf(44), estimateSeconds: null, state: "queued" as const };
		show(44, node);
		const work = await screen.findByTestId("work-clock");
		expect(work.textContent).toBe("0m 00s");
		expect(work.querySelector("[data-live]")?.getAttribute("data-live")).toBe("false");
		expect(screen.getByTestId("elapsed-clock").querySelector("[data-live]")?.getAttribute("data-live")).toBe("true");
		expect(screen.getByTestId("time-hero")).toHaveTextContent("of work: it has not started yet");
		expect(screen.getByTestId("time-hero")).toHaveTextContent("queued · still waiting");
		expect(screen.getByTestId("time-hero")).toHaveTextContent("Estimated by the orchestrator: not estimated");
		expect(screen.queryByTestId("estimate-diff")).toBeNull();
	});

	it("freezes the clocks and draws no «now» while the open segment is stopped", async () => {
		nodeTime.mockResolvedValue({ perNode: { elapsedSeconds: 600, nodeId: "node-44", reworkSeconds: 0, waitSeconds: 0, workSeconds: 600 }, segments: [seg(1, "working", -10, 0), seg(2, "stopped", 0, null)], serverNow: at(0) });
		show(44, { ...nodeOf(44), state: "working" as const });
		const work = await screen.findByTestId("work-clock");
		expect(work.querySelector("[data-live]")?.getAttribute("data-live")).toBe("false");
		expect(screen.getByTestId("elapsed-clock").querySelector("[data-live]")?.getAttribute("data-live")).toBe("false");
		expect(screen.getByTestId("time-hero")).toHaveTextContent("Stopped · does not count");
		expect((last(charts.timeline) as { live: boolean }).live).toBe(false);
	});

	it("says so when there are no segments, without drawing a chart", async () => {
		nodeTime.mockResolvedValue({ perNode: null, segments: [], serverNow: at(0) });
		show(44);
		expect(await screen.findByText("There are no time segments yet.")).toBeTruthy();
		expect(charts.timeline).toHaveLength(0);
	});

	it("says when the time cannot be read", async () => {
		nodeTime.mockRejectedValue(new Error("boom"));
		show(44);
		expect(await screen.findByText("The worker's time could not be loaded.")).toBeTruthy();
	});
});
