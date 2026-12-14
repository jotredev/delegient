import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { workflowDemoPlan } from "../../../dev/workflow-demo-fixture";
import { TooltipProvider } from "../../ui/tooltip";

const charts = vi.hoisted(() => ({ bar: [] as Record<string, unknown>[] }));
vi.mock("../../charts/LazyCharts", () => ({
	LazyStackedBarChart: (props: Record<string, unknown>) => {
		charts.bar.push(props);
		return <div data-testid="bar-chart" />;
	},
	LazyTimelineChart: () => null,
}));

import { WorkerUsageTab } from "./WorkerUsageTab";

const plan = workflowDemoPlan("midflight", "orch");
const nodeOf = (n: number) => plan.nodes.find((node) => node.subIssue.number === n) as (typeof plan.nodes)[number];
const show = (node: (typeof plan.nodes)[number]) => render(<TooltipProvider><WorkerUsageTab node={node} /></TooltipProvider>);
const withUsage = (patch: Partial<(typeof plan.nodes)[number]["usage"]>) => ({ ...nodeOf(41), usage: { ...nodeOf(41).usage, ...patch } });

beforeEach(() => {
	charts.bar.length = 0;
});

describe("WorkerUsageTab", () => {
	it("shows the cost, how it is known, the four token counts and the cache share (#41)", () => {
		show(nodeOf(41));
		expect(screen.getByTestId("usage-cost")).toHaveTextContent("$1.92");
		expect(screen.getByTestId("usage-cost-kind")).toHaveTextContent("The agent reported this cost.");
		expect(screen.getAllByTestId("usage-token").map((cell) => cell.textContent)).toEqual(["96.3K", "640K", "51.2K", "22.8K"]);
		expect(screen.getByTestId("usage-cache")).toHaveTextContent("81 % of the input came from the cache (cheaper) · 19 % without cache");
	});

	it("draws the bar as cache read, cache write and uncached, with their token counts", () => {
		show(nodeOf(41));
		const parts = (charts.bar[0] as { parts: { id: string; value: number }[] }).parts;
		expect(parts.map((part) => [part.id, part.value])).toEqual([["cacheRead", 640_000], ["cacheWrite", 51_200], ["uncached", 96_300]]);
	});

	it("says a cost computed from tokens is calculated (#42)", () => {
		show(nodeOf(42));
		expect(screen.getByTestId("usage-cost-kind")).toHaveTextContent("Cost calculated from the tokens.");
	});

	it("shows an honest empty state when there is no usage yet (#44)", () => {
		show(nodeOf(44));
		expect(screen.getByText("No usage has been recorded for this worker yet.")).toBeTruthy();
		expect(screen.queryByTestId("usage-cost")).toBeNull();
		expect(charts.bar).toHaveLength(0);
	});

	it("hides the amount when the cost is unknown but keeps the tokens", () => {
		show(withUsage({ costKind: "none", costNanos: 0 }));
		expect(screen.queryByTestId("usage-cost")).toBeNull();
		expect(screen.getAllByTestId("usage-token")).toHaveLength(4);
	});

	it("shows zeros and no bar when nothing was read", () => {
		show(withUsage({ cacheHitRatio: 0, cacheReadTokens: 0, cacheWriteTokens: 0, outputTokens: 0, uncachedInputTokens: 0 }));
		expect(screen.getAllByTestId("usage-token").map((cell) => cell.textContent)).toEqual(["0", "0", "0", "0"]);
		expect(screen.queryByTestId("usage-cache")).toBeNull();
		expect(charts.bar).toHaveLength(0);
	});

	it("rounds the cache share to a whole percent", () => {
		show(withUsage({ cacheHitRatio: 0.994 }));
		expect(screen.getByTestId("usage-cache")).toHaveTextContent("99 % of the input came from the cache (cheaper) · 1 % without cache");
	});
});
