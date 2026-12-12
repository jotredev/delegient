import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createFakeChart, giveElementsSize, stubResizeObserver, type FakeChart } from "./echarts-test-utils";

const hoisted = vi.hoisted(() => ({ charts: [] as unknown[], init: vi.fn() }));
vi.mock("echarts/core", () => ({ init: hoisted.init, use: vi.fn() }));
vi.mock("echarts/charts", () => ({ BarChart: "BarChart", CustomChart: "CustomChart" }));
vi.mock("echarts/components", () => ({ DataZoomInsideComponent: "DataZoom", GridComponent: "Grid", MarkLineComponent: "MarkLine", TooltipComponent: "Tooltip" }));
vi.mock("echarts/renderers", () => ({ CanvasRenderer: "Canvas" }));
vi.mock("../../lib/charts/resolve-css-color", () => ({ resolveCssColor: (value: string) => `rgb(${value})` }));

import { TimelineChart, type TimelineChartProps } from "./TimelineChart";

const T0 = 1_000_000;
const MIN = 60_000;
const formatTime = (ms: number) => `t${Math.round((ms - T0) / MIN)}`;
const formatDuration = (ms: number) => `${Math.round(ms / MIN)}m`;
const rows = [{ id: "working", label: "Trabajando" }, { id: "stopped", label: "Detenido" }];
const items = [
	{ color: "var(--a)", end: T0 + 10 * MIN, id: "s1", label: "Trabajando", rowId: "working", start: T0 },
	{ color: "var(--b)", end: null, id: "s2", label: "Detenido", rowId: "stopped", start: T0 + 10 * MIN, stopped: true },
];
const props: TimelineChartProps = { ariaLabel: "Línea de tiempo del worker", formatDuration, formatTime, hint: "⌘/Ctrl + rueda para acercar", items, live: true, now: T0 + 20 * MIN, nowLabel: "ahora", rows };

let restoreSize: () => void;
let resize: ReturnType<typeof stubResizeObserver>;
const chart = () => hoisted.charts[0] as FakeChart;
type SeriesOption = { series: { data: { itemStyle: { color: string } }[]; markLine?: unknown }[]; yAxis: { data: string[] } };
const lastOption = () => (hoisted.charts.at(-1) as FakeChart).setOption.mock.calls.at(-1)?.[0] as SeriesOption;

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

describe("TimelineChart", () => {
	it("is a labelled image with the hint under it and a height set by the row count", () => {
		const { container } = render(<TimelineChart {...props} />);
		expect(screen.getByRole("img", { name: "Línea de tiempo del worker" })).toBeTruthy();
		expect(screen.getByText("⌘/Ctrl + rueda para acercar")).toBeTruthy();
		expect((container.querySelector("[data-timeline-chart] > div") as HTMLElement).style.height).toBe(`${2 * 38 + 62}px`);
	});

	it("resolves CSS colours for the canvas and draws the rows and the «ahora» line", () => {
		render(<TimelineChart {...props} />);
		const option = lastOption();
		expect(option.yAxis.data).toEqual(["Trabajando", "Detenido"]);
		expect(option.series[0]?.data[0]?.itemStyle.color).toBe("rgb(var(--a))");
		expect(option.series[0]?.markLine).toBeTruthy();
	});

	it("leaves the «ahora» line out when nothing is live", () => {
		render(<TimelineChart {...props} live={false} />);
		expect(lastOption().series[0]?.markLine).toBeUndefined();
	});

	it("updates the same instance, merging, when the clock moves", () => {
		const { rerender } = render(<TimelineChart {...props} />);
		rerender(<TimelineChart {...props} now={props.now + 1000} />);
		expect(hoisted.init).toHaveBeenCalledTimes(1);
		expect(chart().setOption).toHaveBeenCalledTimes(2);
		expect(chart().setOption.mock.calls[1]?.[1]).toMatchObject({ notMerge: false });
	});

	it("rebuilds colours when the theme changes", async () => {
		render(<TimelineChart {...props} />);
		const first = lastOption();
		await act(async () => {
			document.documentElement.setAttribute("data-theme", "light");
			await new Promise((resolve) => setTimeout(resolve, 0));
		});
		expect(hoisted.init.mock.calls.length).toBeGreaterThanOrEqual(2);
		expect(lastOption()).not.toBe(first);
		document.documentElement.removeAttribute("data-theme");
	});

	it("selects an item by id when its bar is clicked", () => {
		const onItemSelect = vi.fn();
		render(<TimelineChart {...props} onItemSelect={onItemSelect} />);
		chart().handlers.click?.({ dataIndex: 1 });
		expect(onItemSelect).toHaveBeenCalledWith("s2");
	});
});
