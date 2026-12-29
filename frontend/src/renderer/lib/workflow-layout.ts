import { mapId, type MapNodeKind, type MapOrientation, type WorkflowGraph } from "./workflow-graph";

export type Size = { width: number; height: number };
export type Point = { x: number; y: number };

export const NODE_WIDTH: Record<MapNodeKind, number> = {
	issue: 226,
	worker: 226,
	reviewer: 176,
	final: 226,
	sync: 226,
	end: 52,
};
export const COLUMN_GAP = 34;
/** How far below a card's top its side lines meet it, level with the status pill. */
export const LINK_Y = 24;
export const ROW_GAP = 16;
export const VERTICAL_GAP = 18;
export const PAD = 20;
export const FIT_MIN_ZOOM: Record<MapOrientation, number> = { horizontal: 0.8, vertical: 0.6 };

/** Height used for a node React Flow has not measured yet. */
const FALLBACK_HEIGHT = 100;
const VERTICAL_X = { issue: 8, worker: 36, reviewer: 64, final: 36, sync: 36, end: 36 } as const;
const RAIL_OFFSET = 8;

export type LayoutResult = {
	positions: Record<string, Point>;
	bounds: Size;
	railX: number;
	/** Height each worker and reviewer is stretched to, so a row's two cards match. Horizontal only. */
	heights: Record<string, number>;
};

function sizeOf(sizes: Record<string, Size>, id: string, kind: MapNodeKind): Size {
	return sizes[id] ?? { width: NODE_WIDTH[kind], height: FALLBACK_HEIGHT };
}

/** Pure placement of the pipeline from measured card sizes. React Flow only draws what this returns. */
export function layoutWorkflow(
	graph: WorkflowGraph,
	sizes: Record<string, Size>,
	orientation: MapOrientation,
): LayoutResult {
	return orientation === "vertical" ? layoutVertical(graph, sizes) : layoutHorizontal(graph, sizes);
}

function layoutHorizontal(graph: WorkflowGraph, sizes: Record<string, Size>): LayoutResult {
	const positions: Record<string, Point> = {};
	const heights: Record<string, number> = {};
	const byKind = (kind: MapNodeKind) => graph.nodes.filter((n) => n.type === kind);
	const columnWidth = (kind: MapNodeKind) => {
		const nodes = byKind(kind);
		return nodes.length === 0 ? 0 : Math.max(...nodes.map((n) => sizeOf(sizes, n.id, kind).width));
	};

	// Columns left to right.
	const columns: MapNodeKind[] = ["issue", "worker", "reviewer", "final", "sync", "end"];
	const columnX: Partial<Record<MapNodeKind, number>> = {};
	let x = PAD;
	let right = PAD;
	for (const kind of columns) {
		if (byKind(kind).length === 0) continue;
		columnX[kind] = x;
		right = x + columnWidth(kind);
		x = right + COLUMN_GAP;
	}

	// One row per worker, in graph order: worker and reviewer share the top and the height of the
	// taller one.
	const workers = byKind("worker");
	let top = PAD;
	let bottom = PAD;
	for (const node of workers) {
		if (node.data.kind !== "worker") continue;
		const reviewerId = mapId.reviewer(node.data.node.id);
		const hasReviewer = graph.nodes.some((n) => n.id === reviewerId);
		const height = Math.max(
			sizeOf(sizes, node.id, "worker").height,
			hasReviewer ? sizeOf(sizes, reviewerId, "reviewer").height : 0,
		);
		positions[node.id] = { x: columnX.worker ?? PAD, y: top };
		heights[node.id] = height;
		if (hasReviewer) {
			positions[reviewerId] = { x: columnX.reviewer ?? PAD, y: top };
			heights[reviewerId] = height;
		}
		bottom = top + height;
		top += height + ROW_GAP;
	}

	// The single cards share one top, centred on the worker stack, so the lines between them stay
	// straight. The end circle has its line at its middle; it sits level with their lines.
	const singles = graph.nodes.filter((n) => n.type !== "worker" && n.type !== "reviewer" && n.type !== "end");
	const tallest = Math.max(0, ...singles.map((n) => sizeOf(sizes, n.id, n.type).height));
	let singleTop = (PAD + bottom) / 2 - tallest / 2;
	// A single card taller than the stack would start above the padding: move everything down.
	const endTop = (y: number) => y + LINK_Y - NODE_WIDTH.end / 2;
	const shift = Math.max(0, PAD - Math.min(singleTop, endTop(singleTop)));
	if (shift > 0) {
		for (const id of Object.keys(positions)) positions[id].y += shift;
		bottom += shift;
		singleTop += shift;
	}
	for (const node of graph.nodes) {
		if (node.type === "worker" || node.type === "reviewer") continue;
		const y = node.type === "end" ? endTop(singleTop) : singleTop;
		positions[node.id] = { x: columnX[node.type] ?? PAD, y };
		bottom = Math.max(bottom, y + sizeOf(sizes, node.id, node.type).height);
	}
	return { positions, bounds: { width: right + PAD, height: bottom + PAD }, railX: right + RAIL_OFFSET, heights };
}

function layoutVertical(graph: WorkflowGraph, sizes: Record<string, Size>): LayoutResult {
	const positions: Record<string, Point> = {};
	let y = PAD;
	let maxRight = 0;
	for (const node of graph.nodes) {
		const size = sizeOf(sizes, node.id, node.type);
		const x = VERTICAL_X[node.type];
		positions[node.id] = { x, y };
		y += size.height + VERTICAL_GAP;
		maxRight = Math.max(maxRight, x + size.width);
	}
	const railX = maxRight + RAIL_OFFSET;
	return { positions, bounds: { width: railX + PAD, height: y - VERTICAL_GAP + PAD }, railX, heights: {} };
}

/** Changes only when the node ids or their measured sizes change, never with node data. */
export function sizeSignature(graph: WorkflowGraph, sizes: Record<string, Size>): string {
	return graph.nodes
		.map((n) => {
			const s = sizes[n.id];
			return s ? `${n.id}:${Math.round(s.width)}x${Math.round(s.height)}` : `${n.id}:?`;
		})
		.join("|");
}
