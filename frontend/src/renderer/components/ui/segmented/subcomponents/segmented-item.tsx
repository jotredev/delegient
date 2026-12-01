import * as React from "react";
import { ToggleGroup as ToggleGroupPrimitive } from "radix-ui";
import { Tooltip, TooltipContent, TooltipTrigger } from "../../tooltip";
import { cn } from "../../../../lib/utils";
import { nextTooltipHovered } from "../helpers/next-tooltip-hovered";
import { useSegmentedContext } from "../segmented-context";
import type { SegmentedItemProps } from "../types";

/**
 * One option of a `Segmented`. With `reveal` and not chosen it shows only its icon (the name stays
 * readable for screen readers) and a tooltip with the name on hover.
 */
export function SegmentedItem({ value, startIcon, children, tooltip, className, ...props }: SegmentedItemProps) {
	const [hovered, setHovered] = React.useState(false);
	const { display, value: current } = useSegmentedContext();
	const selected = current === value;
	const iconOnly = display === "reveal" && !selected;
	const tooltipContent = tooltip === undefined ? children : tooltip;
	const showTooltip = iconOnly && tooltipContent !== false && tooltipContent !== null;

	// Adjusts state while rendering: a hover left over from before the tooltip was disabled is dropped.
	const nextHovered = nextTooltipHovered(hovered, showTooltip);
	if (nextHovered !== hovered) {
		setHovered(nextHovered);
	}

	const button = (
		<ToggleGroupPrimitive.Item
			{...props}
			value={value}
			data-segmented-item=""
			data-segmented-selected={selected ? "" : undefined}
			data-slot="segmented-item"
			className={cn(
				"relative z-10 flex h-10 cursor-pointer items-center justify-center gap-[7px] overflow-hidden rounded-[11px] text-[13px] whitespace-nowrap text-muted-foreground transition-colors duration-250 outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50 data-[segmented-selected]:font-medium data-[segmented-selected]:text-foreground",
				display === "reveal" ? "w-10 flex-none" : "min-w-0 flex-1",
				className,
			)}
		>
			{startIcon ? (
				<span data-segmented-icon="" className="inline-flex shrink-0 [&_svg]:size-[18px]">
					{startIcon}
				</span>
			) : null}
			<span data-segmented-label="" className={cn("inline-block", iconOnly && "sr-only", display === "full" && "min-w-0 truncate")}>
				{children}
			</span>
		</ToggleGroupPrimitive.Item>
	);

	// With `full` every name is visible, so there is no tooltip and the option needs no `TooltipProvider`.
	if (display !== "reveal") {
		return button;
	}

	return (
		<Tooltip open={showTooltip && hovered} onOpenChange={setHovered}>
			<TooltipTrigger asChild>{button}</TooltipTrigger>
			<TooltipContent side="top" sideOffset={6} hideArrow className="rounded-lg px-2.5 py-1.5 text-xs font-medium">
				{tooltipContent}
			</TooltipContent>
		</Tooltip>
	);
}
