import type { EChartsCoreOption } from "echarts/core";
import { baseOption, escapeHtml, tooltipOption, type ChartTheme } from "./base-option";

export type TimelineRowSpec = { id: string; label: string };

/** One bar. `color` is already a concrete colour; `end: null` means it is still open. */
export type TimelineItemSpec = {
	id: string;
	rowId: string;
	start: number;
	end: number | null;
	label: string;
	color: string;
	/** Drawn as a dashed outline with no fill: a gap that does not count. */
	stopped?: boolean;
	who?: string;
};

export type TimelineOptionInput = {
	rows: readonly TimelineRowSpec[];
	items: readonly TimelineItemSpec[];
	/** Epoch ms: where open bars end. */
	now: number;
	/** Draw the «ahora» line. False when nothing is live. */
	live: boolean;
	axis?: { min: number; max: number };
	theme: ChartTheme;
	/** Injected so the builder carries no locale. */
	formatTime: (ms: number) => string;
	formatDuration: (ms: number) => string;
	nowLabel: string;
};

/** A bar never gets thinner than this, so a one-second segment is still visible and hoverable. */
export const MIN_BAR_WIDTH = 3;
const BAR_RADIUS = 4;
const LABEL_WIDTH = 118;
const DASH = [4, 3];

type Rect = { x: number; y: number; width: number; height: number };

/** The part of `rect` inside `bounds`, or null when they do not overlap. */
export function clipRect(rect: Rect, bounds: Rect): Rect | null {
	const x = Math.max(rect.x, bounds.x);
	const y = Math.max(rect.y, bounds.y);
	const right = Math.min(rect.x + rect.width, bounds.x + bounds.width);
	const bottom = Math.min(rect.y + rect.height, bounds.y + bounds.height);
	return right > x && bottom > y ? { height: bottom - y, width: right - x, x, y } : null;
}

/** The default time axis: first start to the last end (or now), plus 2 % so the last bar is not on the edge. */
export function defaultAxis(items: readonly Pick<TimelineItemSpec, "start" | "end">[], now: number): { min: number; max: number } {
	if (items.length === 0) return { max: now, min: now - 60_000 };
	const min = Math.min(...items.map((item) => item.start));
	const max = Math.max(...items.map((item) => item.end ?? now), now);
	const span = Math.max(max - min, 60_000);
	return { max: max + span * 0.02, min };
}

type RenderParams = { dataIndex: number; coordSys: Rect };
type RenderApi = {
	value: (dimension: number) => number;
	coord: (point: [number, number]) => [number, number];
	size: (point: [number, number]) => [number, number];
};

/** The Gantt: a category row per `rows` entry and one custom series of bars. Pure: colours, formats and time come in. */
export function buildTimelineOption(input: TimelineOptionInput): EChartsCoreOption {
	const { rows, items, now, live, theme, formatTime, formatDuration, nowLabel } = input;
	const axis = input.axis ?? defaultAxis(items, now);
	const rowIndex = new Map(rows.map((row, index) => [row.id, index]));
	const placed = items.filter((item) => rowIndex.has(item.rowId));

	const renderItem = (params: RenderParams, api: RenderApi) => {
		const item = placed[params.dataIndex];
		if (!item) return undefined;
		const y = api.value(0);
		const start = api.coord([api.value(1), y]);
		const end = api.coord([api.value(2), y]);
		const height = Math.min(api.size([0, 1])[1] * 0.56, 18);
		const rect = clipRect({ height, width: Math.max(end[0] - start[0], MIN_BAR_WIDTH), x: start[0], y: start[1] - height / 2 }, params.coordSys);
		if (!rect) return undefined;
		const style = item.stopped
			? { fill: "transparent", lineDash: DASH, lineWidth: 1.5, stroke: item.color }
			: { fill: item.color, opacity: api.value(3) ? 0.9 : 1 };
		return { shape: { ...rect, r: BAR_RADIUS }, style, transition: [], type: "rect" };
	};

	return {
		...baseOption(theme),
		dataZoom: [{ filterMode: "weakFilter", moveOnMouseMove: true, moveOnMouseWheel: false, type: "inside", xAxisIndex: 0, zoomOnMouseWheel: "ctrl" }],
		grid: { bottom: 22, containLabel: true, left: 6, right: 18, top: 30 },
		series: [
			{
				data: placed.map((item, index) => {
					const end = item.end ?? now;
					return {
						dur: formatDuration(Math.max(0, end - item.start)),
						from: formatTime(item.start),
						itemId: item.id,
						itemStyle: item.stopped ? { borderColor: item.color, borderType: "dashed", borderWidth: 1.5, color: "transparent" } : { color: item.color },
						name: item.label,
						to: item.end === null ? nowLabel : formatTime(item.end),
						value: [rowIndex.get(item.rowId) as number, item.start, end, item.end === null ? 1 : 0, index],
						who: item.who ?? "",
					};
				}),
				encode: { x: [1, 2], y: 0 },
				markLine: live
					? {
							animation: false,
							data: [{ xAxis: now }],
							label: { color: theme.text, distance: 4, fontSize: 11, formatter: nowLabel, position: "end" },
							lineStyle: { color: theme.text, type: "solid", width: 1.5 },
							silent: true,
							symbol: "none",
						}
					: undefined,
				renderItem,
				type: "custom",
			},
		],
		tooltip: {
			...tooltipOption(theme),
			formatter: (params: { data: { name: string; who: string; from: string; to: string; dur: string } }) => {
				const { name, who, from, to, dur } = params.data;
				return `<b>${escapeHtml(name)}</b>${who ? ` · ${escapeHtml(who)}` : ""}<br>${escapeHtml(from)} → ${escapeHtml(to)} · ${escapeHtml(dur)}`;
			},
			trigger: "item",
		},
		xAxis: {
			axisLabel: { color: theme.muted, fontSize: 11, formatter: (value: number) => formatTime(value), hideOverlap: true },
			axisLine: { show: false },
			axisTick: { show: false },
			max: axis.max,
			min: axis.min,
			position: "top",
			splitLine: { lineStyle: { color: theme.grid }, show: true },
			splitNumber: 5,
			type: "time",
		},
		yAxis: {
			axisLabel: { color: theme.text, fontSize: 12, margin: 12, overflow: "truncate", width: LABEL_WIDTH },
			axisLine: { show: false },
			axisTick: { show: false },
			data: rows.map((row) => row.label),
			inverse: true,
			type: "category",
		},
	};
}

/** Chart height for `rowCount` rows: the grid margins plus a fixed row height, so a data refresh never jumps. */
export function timelineHeight(rowCount: number, rowHeight = 38): number {
	return Math.max(rowCount, 1) * rowHeight + 62;
}
