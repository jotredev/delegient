import { EdgeLabelRenderer } from "@xyflow/react";
import { useReducedMotion } from "motion/react";
import { useLayoutEffect, useRef, type RefObject } from "react";
import { pulseKeyframes, pulseOffsets } from "../../lib/workflow-edge-paths";

const WORKING_MS = 2200;

/**
 * Dots that travel along a line. Each is an HTML element animated with Web Animations over
 * `transform` only, so it runs on the compositor: no JS and no style recalculation per frame.
 * Nothing renders under reduced motion.
 */
export function WorkflowPulses({ pathRef, d, tone, count, durationMs, dimmed }: {
	pathRef: RefObject<SVGPathElement | null>;
	/** The path string; the animation is rebuilt when it changes. */
	d: string;
	tone: "working";
	count?: number;
	durationMs?: number;
	dimmed?: "true" | "focus";
}) {
	const reduceMotion = useReducedMotion();
	const total = count ?? 1;
	const duration = durationMs ?? WORKING_MS;
	const dots = useRef<(HTMLDivElement | null)[]>([]);
	const supported = typeof HTMLElement !== "undefined" && typeof HTMLElement.prototype.animate === "function";
	const active = !reduceMotion && supported;

	useLayoutEffect(() => {
		const path = pathRef.current;
		if (!active || !path) return;
		const frames = pulseKeyframes(path);
		const delays = pulseOffsets(total, duration);
		const animations = dots.current.slice(0, total).flatMap((el, i) =>
			el ? [el.animate(frames, { duration, iterations: Infinity, easing: "linear", delay: delays[i] })] : [],
		);
		return () => animations.forEach((animation) => animation.cancel());
	}, [active, pathRef, d, total, duration]);

	if (!active) return null;
	return (
		<EdgeLabelRenderer>
			{Array.from({ length: total }, (_, i) => (
				<div
					className="wf-pulse"
					data-dimmed={dimmed}
					data-tone={tone}
					data-workflow-pulse={tone}
					key={i}
					ref={(el) => {
						dots.current[i] = el;
					}}
				/>
			))}
		</EdgeLabelRenderer>
	);
}
