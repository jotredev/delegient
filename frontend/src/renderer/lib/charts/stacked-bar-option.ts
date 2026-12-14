import type { EChartsCoreOption } from "echarts/core";
import { baseOption, escapeHtml, tooltipOption, type ChartTheme } from "./base-option";

/** One named part of the whole. `color` is already a concrete colour. */
export type StackedBarPart = { id: string; label: string; value: number; color: string };

export type StackedBarOptionInput = {
	parts: readonly StackedBarPart[];
	theme: ChartTheme;
	/** The colour drawn between parts (the surface the bar sits on). */
	gap: string;
	/** Injected so the builder carries no locale. */
	formatValue: (value: number) => string;
	formatPercent: (fraction: number) => string;
	/** Corner radius in px; half the bar height reads as a pill. */
	radius?: number;
};

/** One horizontal bar split into parts by share. Parts of zero are left out. Null when there is nothing to draw. */
export function buildStackedBarOption(input: StackedBarOptionInput): EChartsCoreOption | null {
	const { theme, gap, formatValue, formatPercent, radius = 4 } = input;
	const parts = input.parts.filter((part) => Number.isFinite(part.value) && part.value > 0);
	const total = parts.reduce((sum, part) => sum + part.value, 0);
	if (total <= 0) return null;
	return {
		...baseOption(theme),
		grid: { bottom: 0, left: 0, right: 0, top: 0 },
		series: parts.map((part, index) => ({
			barWidth: "100%",
			data: [part.value],
			emphasis: { disabled: true },
			itemStyle: {
				borderColor: gap,
				borderRadius: [index === 0 ? radius : 0, index === parts.length - 1 ? radius : 0, index === parts.length - 1 ? radius : 0, index === 0 ? radius : 0],
				borderWidth: 1,
				color: part.color,
			},
			name: part.label,
			partId: part.id,
			stack: "total",
			type: "bar",
		})),
		tooltip: {
			...tooltipOption(theme),
			formatter: (params: { seriesName: string; value: number }) =>
				`<b>${escapeHtml(params.seriesName)}</b><br>${escapeHtml(formatValue(params.value))} · ${escapeHtml(formatPercent(params.value / total))}`,
			trigger: "item",
		},
		xAxis: { max: total, min: 0, show: false, type: "value" },
		yAxis: { data: [""], show: false, type: "category" },
	};
}
