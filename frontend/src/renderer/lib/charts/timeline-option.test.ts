import { describe, expect, it } from "vitest";
import type { ChartTheme } from "./base-option";
import { MIN_BAR_WIDTH, buildTimelineOption, clipRect, defaultAxis, timelineHeight, type TimelineOptionInput } from "./timeline-option";

const theme: ChartTheme = { fontFamily: "Geist", grid: "grid", muted: "muted", text: "text", tooltipBackground: "tb", tooltipText: "tt" };
const T0 = 1_000_000;
const MIN = 60_000;

const base: TimelineOptionInput = {
	formatDuration: (ms) => `${Math.round(ms / MIN)}m`,
	formatTime: (ms) => `t${Math.round((ms - T0) / MIN)}`,
	items: [
		{ color: "blue", end: T0 + 10 * MIN, id: "a", label: "Trabajando", rowId: "working", start: T0 },
		{ color: "grey", end: T0 + 20 * MIN, id: "b", label: "Detenido", rowId: "stopped", start: T0 + 10 * MIN, stopped: true },
		{ color: "blue", end: null, id: "c", label: "Trabajando", rowId: "working", start: T0 + 20 * MIN, who: "Claude Code" },
	],
	live: true,
	nowLabel: "ahora",
	now: T0 + 30 * MIN,
	rows: [
		{ id: "working", label: "Trabajando" },
		{ id: "stopped", label: "Detenido" },
	],
	theme,
};

type Option = {
	animation: boolean;
	xAxis: { type: string; position: string; min: number; max: number; axisLabel: { formatter: (v: number) => string } };
	yAxis: { type: string; inverse: boolean; data: string[]; axisLabel: { width: number; overflow: string } };
	dataZoom: { type: string; zoomOnMouseWheel: string; moveOnMouseWheel: boolean; moveOnMouseMove: boolean }[];
	series: { type: string; data: { value: number[]; itemStyle: Record<string, unknown>; dur: string; from: string; to: string; who: string; name: string }[]; markLine?: { data: { xAxis: number }[] }; renderItem: (p: unknown, a: unknown) => unknown }[];
	tooltip: { formatter: (p: unknown) => string; backgroundColor: string };
};
const build = (patch: Partial<TimelineOptionInput> = {}) => buildTimelineOption({ ...base, ...patch }) as unknown as Option;

describe("buildTimelineOption", () => {
	it("draws an inverse category axis of the row labels and a time axis on top", () => {
		const option = build();
		expect(option.animation).toBe(false);
		expect(option.yAxis).toMatchObject({ axisLabel: { overflow: "truncate", width: 118 }, data: ["Trabajando", "Detenido"], inverse: true, type: "category" });
		expect(option.xAxis).toMatchObject({ position: "top", type: "time" });
		expect(option.xAxis.axisLabel.formatter(T0 + 5 * MIN)).toBe("t5");
	});

	it("has one custom series with [row, start, end, open, index] values", () => {
		const series = build().series;
		expect(series).toHaveLength(1);
		expect(series[0]?.type).toBe("custom");
		expect(series[0]?.data.map((d) => d.value)).toEqual([
			[0, T0, T0 + 10 * MIN, 0, 0],
			[1, T0 + 10 * MIN, T0 + 20 * MIN, 0, 1],
			[0, T0 + 20 * MIN, T0 + 30 * MIN, 1, 2],
		]);
	});

	it("draws the «ahora» line only while something is live", () => {
		expect(build().series[0]?.markLine?.data).toEqual([{ xAxis: T0 + 30 * MIN }]);
		expect(build({ live: false }).series[0]?.markLine).toBeUndefined();
	});

	it("zooms with ctrl plus wheel and pans by dragging", () => {
		expect(build().dataZoom[0]).toMatchObject({ moveOnMouseMove: true, moveOnMouseWheel: false, type: "inside", zoomOnMouseWheel: "ctrl" });
	});

	it("gives stopped items a transparent fill and a dashed border, others a plain colour", () => {
		const [running, stopped] = build().series[0]?.data ?? [];
		expect(running?.itemStyle).toEqual({ color: "blue" });
		expect(stopped?.itemStyle).toMatchObject({ borderType: "dashed", borderColor: "grey", color: "transparent" });
	});

	it("builds tooltip text from the injected formatters with the open end as «ahora»", () => {
		const option = build();
		const open = option.series[0]?.data[2];
		const html = option.tooltip.formatter({ data: open });
		expect(html).toContain("Trabajando");
		expect(html).toContain("Claude Code");
		expect(html).toContain("t20 → ahora · 10m");
		expect(option.tooltip.backgroundColor).toBe("tb");
	});

	it("escapes labels in the tooltip", () => {
		const html = build().tooltip.formatter({ data: { dur: "1m", from: "a", name: "<img>", to: "b", who: "" } });
		expect(html).toContain("&lt;img&gt;");
	});

	it("skips items whose row does not exist", () => {
		const option = build({ items: [...base.items, { color: "x", end: T0, id: "z", label: "z", rowId: "missing", start: T0 }] });
		expect(option.series[0]?.data).toHaveLength(3);
	});

	it("clamps a zero-width bar to the minimum width and draws stopped bars as a dashed outline", () => {
		const option = build({ items: [{ color: "blue", end: T0, id: "z", label: "z", rowId: "working", start: T0 }, base.items[1] as never] });
		const api = { coord: ([x, y]: [number, number]) => [(x - T0) / 1000, y * 30 + 15], size: () => [0, 30], value: (i: number) => (option.series[0]?.data[0]?.value ?? [])[i] ?? 0 } as never;
		const coordSys = { height: 200, width: 5000, x: 0, y: 0 };
		const bar = option.series[0]?.renderItem({ coordSys, dataIndex: 0 }, api) as { shape: { width: number; r: number } };
		expect(bar.shape.width).toBe(MIN_BAR_WIDTH);
		const stoppedApi = { ...(api as object), value: (i: number) => (option.series[0]?.data[1]?.value ?? [])[i] ?? 0 } as never;
		const gap = option.series[0]?.renderItem({ coordSys, dataIndex: 1 }, stoppedApi) as { style: { fill: string; lineDash: number[]; stroke: string } };
		expect(gap.style).toMatchObject({ fill: "transparent", lineDash: [4, 3], stroke: "grey" });
	});

	it("uses the given axis or one from the first start to the last end plus 2 %", () => {
		expect(build({ axis: { max: 5, min: 1 } }).xAxis).toMatchObject({ max: 5, min: 1 });
		const axis = defaultAxis(base.items, base.now);
		expect(axis.min).toBe(T0);
		expect(axis.max).toBeCloseTo(T0 + 30 * MIN + 30 * MIN * 0.02);
	});

	it("keeps the chart height a function of the row count only", () => {
		expect(timelineHeight(3)).toBe(3 * 38 + 62);
		expect(timelineHeight(0)).toBe(100);
		expect(timelineHeight(2, 30)).toBe(122);
	});
});

describe("clipRect", () => {
	const bounds = { height: 100, width: 100, x: 10, y: 10 };
	it("cuts a rectangle to its bounds", () => {
		expect(clipRect({ height: 20, width: 100, x: 0, y: 20 }, bounds)).toEqual({ height: 20, width: 90, x: 10, y: 20 });
	});
	it("returns null outside the bounds", () => {
		expect(clipRect({ height: 5, width: 5, x: 200, y: 20 }, bounds)).toBeNull();
	});
});
