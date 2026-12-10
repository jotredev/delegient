import type { EChartsCoreOption, EChartsType } from "echarts/core";
import { cn } from "../../lib/utils";
import { ChartPlaceholder } from "./ChartPlaceholder";
import { useChartThemeKey } from "./use-chart-theme-key";
import { useECharts, type ChartItemClick } from "./use-echarts";

export type BaseChartProps = {
	/** The ECharts option. `null` shows the placeholder and waits. */
	option: EChartsCoreOption | null;
	/** Describes the chart for assistive technology. Required: the canvas itself is not readable. */
	ariaLabel: string;
	/** Pixels or any CSS length. */
	height: number | string;
	className?: string;
	/** Shown while `option` is null. */
	emptyLabel?: string;
	/** Shown instead of the chart when it cannot draw. */
	errorLabel?: string;
	onItemClick?: (item: ChartItemClick) => void;
	/** Runs when the instance is created, to attach handlers of its own. */
	onChartInit?: (chart: EChartsType) => void;
	/** Updates merge into the instance, so a zoom the person made is kept. */
	mergeUpdates?: boolean;
	/** Also zoom on ⌘ + wheel. */
	metaWheelZoom?: boolean;
};

/** The only component that mounts ECharts. Every other chart only builds an option for it. */
export function BaseChart({ option, ariaLabel, height, className, emptyLabel, errorLabel, onItemClick, onChartInit, mergeUpdates, metaWheelZoom }: BaseChartProps) {
	const themeKey = useChartThemeKey();
	const containerRef = useECharts<HTMLDivElement>(errorLabel ? null : option, { merge: mergeUpdates, metaWheelZoom, onInit: onChartInit, onItemClick, themeKey });
	const message = errorLabel ?? (option ? null : emptyLabel);
	return (
		<div className={cn("relative w-full", className)} style={{ height }}>
			<div aria-label={ariaLabel} className="size-full" ref={containerRef} role="img" />
			{message ? <ChartPlaceholder className="absolute inset-0" height="100%">{message}</ChartPlaceholder> : null}
		</div>
	);
}
