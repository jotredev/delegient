import { NODE_WIDTH, type Point, type Size } from "./workflow-layout";

export type NavDirection = "left" | "right" | "up" | "down";

/**
 * The point a card is aimed at: its middle, where its side lines meet it. The end node's is the
 * centre of its circle, above the label.
 */
const anchor = (p: Point, s: Size | undefined): Point => {
	const height = s?.height ?? 0;
	return { x: p.x + (s?.width ?? 0) / 2, y: p.y + Math.min(height / 2, s?.width === NODE_WIDTH.end ? NODE_WIDTH.end / 2 : height / 2) };
};

/**
 * The card an arrow key moves to: the nearest anchor strictly inside the half-plane of the
 * direction; ties go to the smaller distance across the direction, then to the smaller id.
 */
export function nextNodeInDirection(
	positions: Record<string, Point>,
	sizes: Record<string, Size>,
	from: string,
	direction: NavDirection,
): string | null {
	const origin = positions[from];
	if (!origin) return null;
	const o = anchor(origin, sizes[from]);
	let best: { id: string; distance: number; across: number } | null = null;
	for (const [id, position] of Object.entries(positions)) {
		if (id === from) continue;
		const c = anchor(position, sizes[id]);
		const dx = c.x - o.x;
		const dy = c.y - o.y;
		const along = direction === "right" ? dx : direction === "left" ? -dx : direction === "down" ? dy : -dy;
		if (along <= 0.5) continue;
		const across = Math.abs(direction === "left" || direction === "right" ? dy : dx);
		const distance = Math.hypot(dx, dy);
		if (
			!best ||
			distance < best.distance - 0.5 ||
			(Math.abs(distance - best.distance) <= 0.5 && (across < best.across || (across === best.across && id < best.id)))
		) {
			best = { id, distance, across };
		}
	}
	return best?.id ?? null;
}
