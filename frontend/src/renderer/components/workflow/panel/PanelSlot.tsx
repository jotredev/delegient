import { animate } from "motion";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useLayoutEffect, useRef, type CSSProperties, type ReactNode } from "react";
import type { PanelLayout } from "./PanelFrame";
import { PANEL_MOTION } from "./panel-motion";

/**
 * The room the workflow panel takes in the tab's grid. The grid changes at once (the map is anchored
 * top-left and never refits on a resize, so it only loses its right edge); the panel itself slides
 * in from the right (from the bottom when it sits below the map) with `transform` and `opacity`, and
 * leaves the same way before it unmounts. Widening reveals the new strip with a one-shot `clip-path`
 * instead of animating the width, so the map and the panel's content never relayout per frame.
 * Reduced motion mounts and unmounts it with no movement.
 */
export function PanelSlot({ open, nodeId, layout, size, children }: {
	open: boolean;
	/** The selected node: another node starts narrow again and never plays the widening. */
	nodeId: string;
	layout: PanelLayout;
	size: CSSProperties;
	children: ReactNode;
}) {
	const reduce = useReducedMotion();
	const beside = layout === "beside";
	const ref = useRef<HTMLDivElement>(null);
	const previous = useRef<{ nodeId: string; width: number | undefined }>({ nodeId, width: size.width as number | undefined });
	const width = typeof size.width === "number" ? size.width : undefined;
	useLayoutEffect(() => {
		const before = previous.current;
		previous.current = { nodeId, width };
		const el = ref.current;
		if (reduce || !el || !open || width === undefined || before.width === undefined) return;
		if (before.nodeId !== nodeId || width <= before.width) return;
		const hidden = `inset(0px 0px 0px ${width - before.width}px round 18px)`;
		const controls = animate(el, { clipPath: [hidden, "inset(0px 0px 0px 0px round 18px)"] }, PANEL_MOTION.widen);
		void controls.then(() => {
			el.style.clipPath = "";
		});
		return () => controls.stop();
	}, [reduce, open, nodeId, width]);

	if (reduce) {
		return open ? (
			<div className="min-h-0 min-w-0" data-testid="workflow-panel-slot" style={size}>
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
					className="min-h-0 min-w-0"
					data-testid="workflow-panel-slot"
					exit={{ opacity: 0, ...offset, transition: PANEL_MOTION.exit }}
					initial={{ opacity: 0, ...offset }}
					key="panel"
					ref={ref}
					style={size}
				>
					{children}
				</motion.div>
			) : null}
		</AnimatePresence>
	);
}
