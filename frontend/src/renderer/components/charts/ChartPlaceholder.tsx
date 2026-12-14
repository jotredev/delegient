import type { ReactNode } from "react";
import { cn } from "../../lib/utils";

/** What a chart's box shows while there is nothing to draw: the same height as the chart, so the layout never jumps. */
export function ChartPlaceholder({ height, children, className }: { height: number | string; children?: ReactNode; className?: string }) {
	return (
		<div className={cn("flex w-full items-center justify-center text-control text-muted-foreground", className)} data-chart-placeholder="" style={{ height }}>
			{children}
		</div>
	);
}
