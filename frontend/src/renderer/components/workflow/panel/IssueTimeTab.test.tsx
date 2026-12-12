import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { demoPlanTime } from "../../../dev/workflow-demo-panels";
import { formatClock } from "../../../lib/format-clock";
import { TooltipProvider } from "../../ui/tooltip";

const { planTime, charts } = vi.hoisted(() => ({ planTime: vi.fn(), charts: { timeline: [] as Record<string, unknown>[] } }));
vi.mock("../../../lib/workflow-panel-queries", () => ({
	fetchWorkflowPlanTime: planTime,
	workflowPanelKeys: { planTime: (id: string) => ["pt", id] },
}));
vi.mock("../../charts/LazyCharts", () => ({
	LazyTimelineChart: (props: Record<string, unknown>) => {
		charts.timeline.push(props);
		return <div data-testid="timeline-chart" />;
	},
	LazyStackedBarChart: () => null,
}));

import { IssueTimeTab } from "./IssueTimeTab";

const midflight = workflowDemoPlan("midflight", "orch");
type Plan = typeof midflight;
const last = <T,>(list: T[]) => list[list.length - 1] as T;

function show(plan: Plan = midflight, onSelect = vi.fn()) {
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<TooltipProvider>
				<IssueTimeTab onSelect={onSelect} plan={plan} />
			</TooltipProvider>
		</QueryClientProvider>,
	);
	return onSelect;
}

beforeEach(() => {
	vi.clearAllMocks();
	charts.timeline.length = 0;
	planTime.mockImplementation(async () => demoPlanTime("midflight", Date.now()));
});
afterEach(() => vi.useRealTimers());

describe("IssueTimeTab", () => {
	it("shows the issue's live clock, the summed agent work and the estimate, from the daemon's totals", async () => {
		vi.useFakeTimers({ toFake: ["Date"] });
		vi.setSystemTime(new Date("2026-12-10T12:00:00Z"));
		const time = demoPlanTime("midflight", Date.now());
		planTime.mockResolvedValue(time);
		show();
		const elapsed = await screen.findByTestId("issue-elapsed");
		expect(elapsed).toHaveTextContent(formatClock(time.totals.issueElapsedSeconds));
		expect(elapsed.querySelector("[data-live]")?.getAttribute("data-live")).toBe("true");
		expect(screen.getByTestId("issue-agent-work")).toHaveTextContent(formatClock(time.totals.agentWorkSeconds));
		expect(screen.getByTestId("issue-estimate-total")).toHaveTextContent("2h 50m");
		expect(screen.getByTestId("issue-time-hero")).toHaveTextContent(/\d+ working now/);
		expect(screen.getByTestId("issue-parallel")).toHaveTextContent(/In parallel: the agents are doing \d+\.\d× the work of the elapsed time/);
		expect(screen.getByTestId("issue-waits")).toHaveTextContent("summed in waits (CI, review, queue)");
	});

	it("says over or under the estimate against the summed work", async () => {
		show();
		const diff = await screen.findByTestId("issue-estimate-diff");
		expect(diff).toHaveTextContent(/under the estimate|over the estimate/);
	});

	it("never presents a partial estimate as the total: «Not estimated», and no difference", async () => {
		const partial = { ...midflight, nodes: midflight.nodes.map((node, index) => (index === 2 ? { ...node, estimateSeconds: null } : node)) };
		show(partial);
		expect(await screen.findByTestId("issue-estimate-total")).toHaveTextContent("Not estimated");
		expect(screen.queryByTestId("issue-estimate-diff")).toBeNull();
		expect(within(screen.getByTestId("per-worker-total")).getByText("Not estimated")).toBeInTheDocument();
	});

	it("gives the chart one row per worker, the stopped gap as a dashed bar, and «now» while a worker is working", async () => {
		show();
		await screen.findByTestId("timeline-chart");
		const props = last(charts.timeline);
		expect((props.rows as { label: string }[]).map((row) => row.label)).toEqual(["#41 · Claude Code", "#42 · Codex", "#43 · Claude Code", "#44 · Claude Code"]);
		expect((props.items as { stopped?: boolean; rowId: string }[]).filter((item) => item.stopped).map((item) => item.rowId)).toEqual(["node-42"]);
		expect(props.live).toBe(true);
		expect(props.ariaLabel).toBe("Timeline of the issue with one row per worker. The table below has the same data.");
		expect(screen.getByTestId("issue-legend")).toHaveTextContent("Stopped");
	});

	it("draws no «now» line once every worker is done (the finished plan)", async () => {
		planTime.mockImplementation(async () => demoPlanTime("done", Date.now()));
		show(workflowDemoPlan("done", "orch"));
		await screen.findByTestId("timeline-chart");
		expect(last(charts.timeline).live).toBe(false);
	});

	it("repeats the chart's data as a table: a row per worker and the issue total from the daemon", async () => {
		const time = demoPlanTime("midflight", Date.now());
		planTime.mockResolvedValue(time);
		show();
		const rows = await screen.findAllByTestId("per-worker-row");
		expect(rows).toHaveLength(4);
		expect(rows[1]).toHaveTextContent("Stopped · does not count");
		expect(rows[0]).not.toHaveTextContent("Stopped");
		const total = screen.getByTestId("per-worker-total");
		expect(total).toHaveTextContent("Issue total");
		expect(total).toHaveTextContent("2h 50m");
	});

	it("opens a worker from its row in the table", async () => {
		const onSelect = show();
		const rows = await screen.findAllByTestId("per-worker-row");
		await userEvent.click(within(rows[2] as HTMLElement).getByRole("button", { name: /^Open #43/ }));
		expect(onSelect).toHaveBeenCalledWith({ nodeId: "worker:node-43" });
	});

	it("shows no timeline for a plan nobody has started, only the honest zeros", async () => {
		planTime.mockImplementation(async () => demoPlanTime("created", Date.now()));
		show(workflowDemoPlan("created", "orch"));
		await screen.findByTestId("issue-time-hero");
		expect(screen.queryByTestId("issue-timeline")).toBeNull();
		expect(screen.getByTestId("issue-estimate-total")).toHaveTextContent("Not estimated");
	});

	it("freezes the clock of a plan that is not running", async () => {
		vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
		vi.setSystemTime(new Date("2026-12-10T12:00:00Z"));
		planTime.mockResolvedValue(demoPlanTime("done", Date.now()));
		show(workflowDemoPlan("done", "orch"));
		const elapsed = await screen.findByTestId("issue-elapsed");
		const before = elapsed.textContent;
		act(() => void vi.advanceTimersByTime(5000));
		expect(elapsed.textContent).toBe(before);
		expect(elapsed.querySelector("[data-live]")?.getAttribute("data-live")).toBe("false");
	});

	it("says it could not load the time, in words", async () => {
		planTime.mockRejectedValue(new Error("boom"));
		show();
		expect(await screen.findByText("The issue's time could not be loaded.")).toBeInTheDocument();
	});
});
