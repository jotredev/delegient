import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import type { CSSProperties, ReactNode } from "react";
import type { PanelLayout } from "./PanelFrame";
import { PANEL_MOTION } from "./panel-motion";

/**
 * The room the workflow panel takes in the tab's grid. Its size is the same for every panel and tab.
 * The grid changes at once (the map is anchored top-left and never refits on a resize, so it only
 * loses its right edge); the panel itself slides in from the right (from the bottom when it sits
 * below the map or as a sheet) with `transform` and `opacity`, and leaves the same way before it unmounts.
 * Reduced motion mounts and unmounts it with no movement.
 */
export function PanelSlot({ open, layout, size, children }: {
	open: boolean;
	layout: PanelLayout;
	size: CSSProperties;
	children: ReactNode;
}) {
	const reduce = useReducedMotion();
	const beside = layout === "beside";
	// A sheet covers the whole pane, above the map; below and sheet enter from the bottom.
	const slotClass = layout === "sheet" ? "absolute inset-0 z-20 min-h-0 min-w-0 bg-background p-2" : "min-h-0 min-w-0";

	if (reduce) {
		return open ? (
			<div className={slotClass} data-testid="workflow-panel-slot" style={size}>
				{children}
			</div>
		) : null;
	}
	const offset = beside ? { x: PANEL_MOTION.slidePx } : { y: PANEL_MOTION.slidePx };
	return (
		<AnimatePresence>
			{open ? (
				<motion.div
					animate={{ opacity: 1, x: 0, y: 0, transition: PANEL_MOTION.enter }}
					className={slotClass}
					data-testid="workflow-panel-slot"
					exit={{ opacity: 0, ...offset, transition: PANEL_MOTION.exit }}
					initial={{ opacity: 0, ...offset }}
					key="panel"
					style={size}
				>
					{children}
				</motion.div>
			) : null}
		</AnimatePresence>
	);
}
