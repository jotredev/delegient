import { type MapNodeKind, type MapOrientation, type WorkflowGraph } from "./workflow-graph";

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
const VERTICAL_X = { issue: 8, worker: 36, reviewer: 36, final: 36, sync: 36, end: 36 } as const;
const RAIL_OFFSET = 8;

export type LayoutResult = {
	positions: Record<string, Point>;
	bounds: Size;
	railX: number;
	/** Keyed by worker map id: the row gap its lines cross when they pass other worker columns. */
	lanes?: Record<string, { in?: Lane; out?: Lane }>;
};

/** A level stretch of a line, between two worker columns' edges. */
export type Lane = { y: number; fromX: number; toX: number };

/** The settings preview: a fixed frame for `parts` workers, in columns of at most `PREVIEW_COLUMN_ROWS`. */
export type PreviewLayout = { parts: number };

export const PREVIEW_COLUMN_ROWS = 5;
/** Row height the preview reserves, so its bounds do not change as a card gains or loses a line. */
export const PREVIEW_WORKER_SLOT = 176;
const PREVIEW_SINGLE_SLOT = 190;

function sizeOf(sizes: Record<string, Size>, id: string, kind: MapNodeKind): Size {
	return sizes[id] ?? { width: NODE_WIDTH[kind], height: FALLBACK_HEIGHT };
}

/** Pure placement of the pipeline from measured card sizes. React Flow only draws what this returns. */
export function layoutWorkflow(
	graph: WorkflowGraph,
	sizes: Record<string, Size>,
	orientation: MapOrientation,
	preview?: PreviewLayout,
): LayoutResult {
	if (preview) return layoutPreview(graph, sizes, preview);
	return orientation === "vertical" ? layoutVertical(graph, sizes) : layoutHorizontal(graph, sizes);
}

function layoutHorizontal(graph: WorkflowGraph, sizes: Record<string, Size>): LayoutResult {
	const positions: Record<string, Point> = {};
	const byKind = (kind: MapNodeKind) => graph.nodes.filter((n) => n.type === kind);
	const columnWidth = (kind: MapNodeKind) => {
		const nodes = byKind(kind);
		return nodes.length === 0 ? 0 : Math.max(...nodes.map((n) => sizeOf(sizes, n.id, kind).width));
	};

	// Columns left to right.
	const columns: MapNodeKind[] = ["issue", "worker", "final", "reviewer", "sync", "end"];
	const columnX: Partial<Record<MapNodeKind, number>> = {};
	let x = PAD;
	let right = PAD;
	for (const kind of columns) {
		if (byKind(kind).length === 0) continue;
		columnX[kind] = x;
		right = x + columnWidth(kind);
		x = right + COLUMN_GAP;
	}

	// One row per worker, in graph order.
	let top = PAD;
	let bottom = PAD;
	for (const node of byKind("worker")) {
		const { height } = sizeOf(sizes, node.id, "worker");
		positions[node.id] = { x: columnX.worker ?? PAD, y: top };
		bottom = top + height;
		top += height + ROW_GAP;
	}

	// The single cards share one top, centred on the worker stack, so the lines between them stay
	// straight. The end circle has its line at its middle; it sits level with their lines.
	const singles = graph.nodes.filter((n) => n.type !== "worker" && n.type !== "end");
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
		if (node.type === "worker") continue;
		const y = node.type === "end" ? endTop(singleTop) : singleTop;
		positions[node.id] = { x: columnX[node.type] ?? PAD, y };
		bottom = Math.max(bottom, y + sizeOf(sizes, node.id, node.type).height);
	}
	return { positions, bounds: { width: right + PAD, height: bottom + PAD }, railX: right + RAIL_OFFSET };
}

function layoutPreview(graph: WorkflowGraph, sizes: Record<string, Size>, { parts }: PreviewLayout): LayoutResult {
	const positions: Record<string, Point> = {};
	const lanes: Record<string, { in?: Lane; out?: Lane }> = {};
	const workers = graph.nodes.filter((n) => n.type === "worker");
	const columns = Math.max(1, Math.ceil(parts / PREVIEW_COLUMN_ROWS));
	const rows = Math.max(1, Math.ceil(parts / columns));
	const gap = columns > 1 ? 24 : ROW_GAP;
	// The card that fixes the review's errors gets a row of its own under the last column.
	const reserved = rows + (parts > 1 ? 1 : 0);
	const stack = reserved * PREVIEW_WORKER_SLOT + (reserved - 1) * gap;
	const height = Math.max(stack, PREVIEW_SINGLE_SLOT);
	const middle = PAD + height / 2;
	const stackTop = middle - (rows * PREVIEW_WORKER_SLOT + (rows - 1) * gap) / 2;
	const top = parts > 1 ? stackTop - (PREVIEW_WORKER_SLOT + gap) / 2 : stackTop;

	const workerX = (column: number) => PAD + NODE_WIDTH.issue + COLUMN_GAP + column * (NODE_WIDTH.worker + COLUMN_GAP);
	const finalX = workerX(columns);
	workers.forEach((node, index) => {
		const column = Math.min(columns - 1, Math.floor(index / rows));
		const row = index - column * rows;
		const rowTop = top + row * (PREVIEW_WORKER_SLOT + gap);
		positions[node.id] = { x: workerX(column), y: rowTop };
		const y = rowTop - gap / 2;
		lanes[node.id] = {
			in: column > 0 ? { y, fromX: workerX(0) - COLUMN_GAP / 2, toX: workerX(column) - COLUMN_GAP / 2 } : undefined,
			out: column < columns - 1 ? { y, fromX: workerX(column + 1) - COLUMN_GAP / 2, toX: finalX - COLUMN_GAP / 2 } : undefined,
		};
	});

	// The single cards share one top around the middle of the frame.
	const singles = graph.nodes.filter((n) => n.type !== "worker" && n.type !== "end");
	const tallest = Math.max(0, ...singles.map((n) => sizeOf(sizes, n.id, n.type).height));
	const singleTop = middle - tallest / 2;
	let x = finalX;
	for (const kind of ["issue", "final", "reviewer", "sync", "end"] as const) {
		const node = graph.nodes.find((n) => n.type === kind);
		if (!node) continue;
		const y = kind === "end" ? singleTop + LINK_Y - NODE_WIDTH.end / 2 : singleTop;
		positions[node.id] = { x: kind === "issue" ? PAD : x, y };
		if (kind !== "issue") x += NODE_WIDTH[kind] + COLUMN_GAP;
	}
	const right = x - COLUMN_GAP;
	return { positions, lanes, bounds: { width: right + PAD, height: height + 2 * PAD }, railX: right + RAIL_OFFSET };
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
	return { positions, bounds: { width: railX + PAD, height: y - VERTICAL_GAP + PAD }, railX };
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
