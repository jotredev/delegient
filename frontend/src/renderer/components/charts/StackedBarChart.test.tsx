import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createFakeChart, giveElementsSize, stubResizeObserver, type FakeChart } from "./echarts-test-utils";

const hoisted = vi.hoisted(() => ({ charts: [] as unknown[], init: vi.fn() }));
vi.mock("echarts/core", () => ({ init: hoisted.init, use: vi.fn() }));
vi.mock("echarts/charts", () => ({ BarChart: "BarChart", CustomChart: "CustomChart" }));
vi.mock("echarts/components", () => ({ DataZoomInsideComponent: "DataZoom", GridComponent: "Grid", MarkLineComponent: "MarkLine", TooltipComponent: "Tooltip" }));
vi.mock("echarts/renderers", () => ({ CanvasRenderer: "Canvas" }));
vi.mock("../../lib/charts/resolve-css-color", () => ({ resolveCssColor: (value: string) => `rgb(${value})` }));

import { StackedBarChart } from "./StackedBarChart";

const parts = [
	{ color: "var(--g)", id: "read", label: "Caché", value: 75 },
	{ color: "var(--p)", id: "write", label: "Escrita", value: 0 },
	{ color: "var(--b)", id: "fresh", label: "Sin caché", value: 25 },
];
const formatValue = (value: number) => `${value} tok`;
const formatPercent = (fraction: number) => `${Math.round(fraction * 100)} %`;

let restoreSize: () => void;
let resize: ReturnType<typeof stubResizeObserver>;
const chart = () => hoisted.charts[0] as FakeChart;

beforeEach(() => {
	hoisted.charts.length = 0;
	hoisted.init.mockImplementation(() => {
		const created = createFakeChart();
		hoisted.charts.push(created);
		return created;
	});
	restoreSize = giveElementsSize();
	resize = stubResizeObserver();
});
afterEach(() => {
	restoreSize();
	resize.restore();
	vi.clearAllMocks();
});

describe("StackedBarChart", () => {
	it("is a labelled image as thin as asked", () => {
		const { container } = render(<StackedBarChart ariaLabel="Reparto de tokens" formatPercent={formatPercent} formatValue={formatValue} height={8} parts={parts} />);
		expect(screen.getByRole("img", { name: "Reparto de tokens" })).toBeTruthy();
		expect((container.querySelector("[data-stacked-bar-chart] > div") as HTMLElement).style.height).toBe("8px");
	});

	it("draws one series per part with a value, coloured from resolved tokens, pill-rounded", () => {
		render(<StackedBarChart ariaLabel="x" formatPercent={formatPercent} formatValue={formatValue} height={8} parts={parts} />);
		const option = chart().setOption.mock.calls[0]?.[0] as { series: { name: string; itemStyle: { color: string; borderRadius: number[]; borderColor: string } }[] };
		expect(option.series.map((s) => s.name)).toEqual(["Caché", "Sin caché"]);
		expect(option.series[0]?.itemStyle.color).toBe("rgb(var(--g))");
		expect(option.series[0]?.itemStyle.borderColor).toBe("rgb(var(--sb-card))");
		expect(option.series[0]?.itemStyle.borderRadius).toEqual([4, 0, 0, 4]);
	});

	it("keeps its height and draws nothing when every part is zero", () => {
		const { container } = render(<StackedBarChart ariaLabel="x" formatPercent={formatPercent} formatValue={formatValue} height={8} parts={[{ color: "x", id: "a", label: "a", value: 0 }]} />);
		expect(hoisted.init).not.toHaveBeenCalled();
		expect((container.querySelector("[data-stacked-bar-chart] > div") as HTMLElement).style.height).toBe("8px");
	});
});
