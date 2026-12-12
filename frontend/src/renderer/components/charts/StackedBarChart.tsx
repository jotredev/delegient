import { useMemo } from "react";
import { readChartTheme } from "../../lib/charts/base-option";
import { resolveCssColor } from "../../lib/charts/resolve-css-color";
import { buildStackedBarOption, type StackedBarPart } from "../../lib/charts/stacked-bar-option";
import { BaseChart } from "./BaseChart";
import { useChartScope } from "./use-chart-scope";
import { useChartThemeKey } from "./use-chart-theme-key";

/** One named part. `color` is any CSS colour expression; the chart resolves it for the canvas. */
export type StackedBarChartPart = StackedBarPart;

export type StackedBarChartProps = {
	/** Keep this array stable between renders (memoize it). */
	parts: readonly StackedBarChartPart[];
	ariaLabel: string;
	/** Bar thickness in px. Default 12. */
	height?: number;
	/** The surface the bar sits on, drawn between parts. */
	gapColor?: string;
	/** Keep these stable (module functions or `useCallback`). */
	formatValue: (value: number) => string;
	formatPercent: (fraction: number) => string;
	className?: string;
};

/** One thin rounded bar split into parts by share, with a tooltip of value and percentage. */
export function StackedBarChart({ parts, ariaLabel, height = 12, gapColor = "var(--sb-card)", formatValue, formatPercent, className }: StackedBarChartProps) {
	const themeKey = useChartThemeKey();
	const [scope, setScope] = useChartScope();
	const option = useMemo(() => {
		if (!scope) return null;
		const resolve = (value: string) => resolveCssColor(value, scope);
		return buildStackedBarOption({
			formatPercent,
			formatValue,
			gap: resolve(gapColor),
			parts: parts.map((part) => ({ ...part, color: resolve(part.color) })),
			radius: height / 2,
			theme: readChartTheme(resolve),
		});
	}, [parts, scope, themeKey, gapColor, formatValue, formatPercent, height]);
	return (
		<div className={className} data-stacked-bar-chart="" ref={setScope}>
			<BaseChart ariaLabel={ariaLabel} height={height} option={option} />
		</div>
	);
}
