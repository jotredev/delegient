import type { Point } from "./workflow-layout";

const CORNER = 8;
const RETURN_DEPTH = 34;
const SPINE_FALLBACK_RAIL = 14;
const LABEL_LIFT = 8;

/** Horizontal edge: leaves `a` rightwards, enters `b` from the left, bending at the midpoint. */
export function curvePath(a: Point, b: Point): string {
	const mid = (a.x + b.x) / 2;
	return `M${a.x} ${a.y} C${mid} ${a.y} ${mid} ${b.y} ${b.x} ${b.y}`;
}

/** Horizontal bus: level out of `a`, along the shared vertical line at `busX`, level into `b`. */
export function busPath(a: Point, b: Point, busX: number): string {
	return `M${a.x} ${a.y} H${busX} V${b.y} H${b.x}`;
}

/** Vertical plan/review/tail edge: down the card's left spine, then right into the target. */
export function spinePath(a: Point, b: Point): string {
	if (b.x >= a.x + CORNER) {
		return `M${a.x} ${a.y} V${b.y - CORNER} Q${a.x} ${b.y} ${a.x + CORNER} ${b.y} H${b.x}`;
	}
	const rail = b.x - SPINE_FALLBACK_RAIL;
	return `M${a.x} ${a.y} V${a.y + 9} H${rail} V${b.y} H${b.x}`;
}

/** Vertical merge edge: out of the right side, down the shared rail, back into the right side. */
export function railPath(a: Point, b: Point, railX: number): string {
	return `M${a.x} ${a.y} H${railX - CORNER} Q${railX} ${a.y} ${railX} ${a.y + CORNER} V${b.y - CORNER} Q${railX} ${b.y} ${railX - CORNER} ${b.y} H${b.x}`;
}

/** Reviewer back to its worker: a loop below both bottoms, with the label on the curve. */
export function returnPath(a: Point, b: Point): { d: string; label: Point } {
	const bottom = Math.max(a.y, b.y) + RETURN_DEPTH;
	return {
		d: `M${a.x} ${a.y} C${a.x} ${bottom} ${b.x} ${bottom} ${b.x} ${b.y}`,
		label: { x: (a.x + b.x) / 2, y: bottom - LABEL_LIFT },
	};
}

/** Points along the path as translate keyframes, so a dot rides it on the compositor. */
export function pulseKeyframes(path: SVGPathElement, samples = 32): Keyframe[] {
	const length = path.getTotalLength();
	return Array.from({ length: samples + 1 }, (_, i) => {
		const point = path.getPointAtLength((length * i) / samples);
		return { transform: `translate3d(${point.x}px, ${point.y}px, 0)`, offset: i / samples };
	});
}

/** Negative start delays that spread `count` dots evenly over one loop. */
export function pulseOffsets(count: number, durationMs: number): number[] {
	return Array.from({ length: count }, (_, i) => -((durationMs * i) / count));
}
