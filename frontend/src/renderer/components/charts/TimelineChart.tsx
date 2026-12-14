import { useMemo } from "react";
import { readChartTheme } from "../../lib/charts/base-option";
import { resolveCssColor } from "../../lib/charts/resolve-css-color";
import { buildTimelineOption, timelineHeight, type TimelineItemSpec, type TimelineRowSpec } from "../../lib/charts/timeline-option";
import { BaseChart } from "./BaseChart";
import { useChartScope } from "./use-chart-scope";
import { useChartThemeKey } from "./use-chart-theme-key";

export type TimelineRow = TimelineRowSpec;
/** One bar. `color` is any CSS colour expression (`var(--color-status-working)`); the chart resolves it for the canvas. */
export type TimelineItem = Omit<TimelineItemSpec, "color"> & { color: string };

export type TimelineChartProps = {
	rows: readonly TimelineRow[];
	/** Keep this array stable between renders (memoize it): colours are resolved when it or the theme changes. */
	items: readonly TimelineItem[];
	/** Epoch ms: where open bars end, and where the «ahora» line goes. */
	now: number;
	/** Draw the «ahora» line. False when nothing is live. */
	live: boolean;
	axis?: { min: number; max: number };
	ariaLabel: string;
	/** A line of help under the chart. */
	hint?: string;
	/** Keep these stable too (module functions or `useCallback`). */
	formatTime: (ms: number) => string;
	formatDuration: (ms: number) => string;
	nowLabel: string;
	rowHeight?: number;
	onItemSelect?: (itemId: string) => void;
};

/** A Gantt: one row per `rows` entry and a bar per item. Only builds an option; `BaseChart` draws it. */
export function TimelineChart({ rows, items, now, live, axis, ariaLabel, hint, formatTime, formatDuration, nowLabel, rowHeight, onItemSelect }: TimelineChartProps) {
	const themeKey = useChartThemeKey();
	const [scope, setScope] = useChartScope();
	const resolved = useMemo(() => {
		if (!scope) return null;
		const resolve = (value: string) => resolveCssColor(value, scope);
		return { items: items.map((item) => ({ ...item, color: resolve(item.color) })), theme: readChartTheme(resolve) };
	}, [items, scope, themeKey]);
	const option = useMemo(
		() => (resolved ? buildTimelineOption({ axis, formatDuration, formatTime, items: resolved.items, live, now, nowLabel, rows, theme: resolved.theme }) : null),
		[resolved, rows, now, live, axis, formatTime, formatDuration, nowLabel],
	);
	const ids = useMemo(() => items.filter((item) => rows.some((row) => row.id === item.rowId)).map((item) => item.id), [items, rows]);
	return (
		<div data-timeline-chart="" ref={setScope}>
			<BaseChart
				ariaLabel={ariaLabel}
				height={timelineHeight(rows.length, rowHeight)}
				mergeUpdates
				metaWheelZoom
				onItemClick={onItemSelect ? ({ dataIndex }) => ids[dataIndex] && onItemSelect(ids[dataIndex]) : undefined}
				option={option}
			/>
			{hint ? <p className="mt-1.5 text-xs text-muted-foreground">{hint}</p> : null}
		</div>
	);
}
