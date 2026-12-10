import { describe, expect, it } from "vitest";
import type { ChartTheme } from "./base-option";
import { buildStackedBarOption } from "./stacked-bar-option";

const theme: ChartTheme = { fontFamily: "Geist", grid: "g", muted: "m", text: "t", tooltipBackground: "tb", tooltipText: "tt" };
const input = {
	formatPercent: (f: number) => `${Math.round(f * 100)} %`,
	formatValue: (v: number) => `${v} tok`,
	gap: "card",
	parts: [
		{ color: "green", id: "read", label: "Caché", value: 75 },
		{ color: "purple", id: "write", label: "Escrita", value: 0 },
		{ color: "blue", id: "fresh", label: "Sin caché", value: 25 },
	],
	theme,
};
type Option = {
	animation: boolean;
	series: { name: string; stack: string; data: number[]; itemStyle: { color: string; borderRadius: number[] } }[];
	xAxis: { show: boolean; max: number };
	yAxis: { show: boolean };
	tooltip: { formatter: (p: unknown) => string };
};
const build = () => buildStackedBarOption(input) as unknown as Option;

describe("buildStackedBarOption", () => {
	it("draws one stacked series per part with a value, in order, with no axes", () => {
		const option = build();
		expect(option.animation).toBe(false);
		expect(option.series.map((s) => s.name)).toEqual(["Caché", "Sin caché"]);
		expect(new Set(option.series.map((s) => s.stack))).toEqual(new Set(["total"]));
		expect(option.series.map((s) => s.itemStyle.color)).toEqual(["green", "blue"]);
		expect(option.xAxis).toMatchObject({ max: 100, show: false });
		expect(option.yAxis.show).toBe(false);
	});

	it("rounds only the outer ends", () => {
		const [first, last] = build().series;
		expect(first?.itemStyle.borderRadius).toEqual([4, 0, 0, 4]);
		expect(last?.itemStyle.borderRadius).toEqual([0, 4, 4, 0]);
	});

	it("rounds all corners of a single part", () => {
		const option = buildStackedBarOption({ ...input, parts: [input.parts[0] as never] }) as unknown as Option;
		expect(option.series[0]?.itemStyle.borderRadius).toEqual([4, 4, 4, 4]);
	});

	it("shows the value and the share in the tooltip", () => {
		expect(build().tooltip.formatter({ seriesName: "Caché", value: 75 })).toContain("75 tok · 75 %");
	});

	it("returns null when there is nothing to draw", () => {
		expect(buildStackedBarOption({ ...input, parts: [] })).toBeNull();
		expect(buildStackedBarOption({ ...input, parts: [{ color: "x", id: "a", label: "a", value: 0 }] })).toBeNull();
	});
});
