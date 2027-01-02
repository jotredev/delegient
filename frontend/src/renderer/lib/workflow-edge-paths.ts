import type { Point } from "./workflow-layout";

const CORNER = 8;
const SPINE_FALLBACK_RAIL = 14;

/** Horizontal edge: leaves `a` rightwards, enters `b` from the left, bending at the midpoint. */
export function curvePath(a: Point, b: Point): string {
	const mid = (a.x + b.x) / 2;
	return `M${a.x} ${a.y} C${mid} ${a.y} ${mid} ${b.y} ${b.x} ${b.y}`;
}

/** A horizontal edge that reaches past other cards along a free row gap. */
export function lanePath(a: Point, b: Point, lane: { y: number; fromX: number; toX: number }): string {
	const start = { x: lane.fromX, y: lane.y };
	const end = { x: lane.toX, y: lane.y };
	return `${curvePath(a, start)} L${end.x} ${end.y} ${curvePath(end, b).replace(/^M[^C]*/, "")}`;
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
