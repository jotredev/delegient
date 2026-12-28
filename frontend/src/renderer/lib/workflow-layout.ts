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
/** Wider gap that holds a bus: issue to workers, and reviewers to the final PR. */
export const BUS_GAP = 48;
/** How far below a card's top its side lines meet it, level with the status pill. */
export const LINK_Y = 24;
export const ROW_GAP = 16;
export const RETURN_ROW_GAP = 62;
export const VERTICAL_GAP = 18;
export const PAD = 20;
export const FIT_MIN_ZOOM: Record<MapOrientation, number> = { horizontal: 0.8, vertical: 0.6 };

/** Height used for a node React Flow has not measured yet. */
const FALLBACK_HEIGHT = 100;
const VERTICAL_X = { issue: 8, worker: 36, reviewer: 64, final: 36, sync: 36, end: 36 } as const;
const RAIL_OFFSET = 8;

/** x of the vertical line in the gap left of the workers (plan) and left of the final PR (merge). */
export type Buses = { plan: number; merge: number };
export type LayoutResult = {
	positions: Record<string, Point>;
	bounds: Size;
	railX: number;
	/** Height each worker and reviewer is stretched to, so a row's two cards match. Horizontal only. */
	heights: Record<string, number>;
	bus: Buses;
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
	const bus: Buses = { plan: 0, merge: 0 };
	let x = PAD;
	let right = PAD;
	for (const kind of columns) {
		if (byKind(kind).length === 0) continue;
		if (kind === "worker") {
			bus.plan = right + BUS_GAP / 2;
			x = right + BUS_GAP;
		} else if (kind === "final" && byKind("reviewer").length > 0) {
			bus.merge = right + BUS_GAP / 2;
			x = right + BUS_GAP;
		}
		columnX[kind] = x;
		right = x + columnWidth(kind);
		x = right + COLUMN_GAP;
	}

	// One row per worker, in graph order: worker and reviewer share the top and the height of the
	// taller one. A taller gap under a row whose reviewer sends the work back holds the return line.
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
		const returned = node.data.returned;
		bottom = top + height + (returned ? RETURN_ROW_GAP : 0);
		top += height + (returned ? RETURN_ROW_GAP : ROW_GAP);
	}

	// The single cards stand level with the first row, so the map reads from its top edge.
	for (const node of graph.nodes) {
		if (node.type === "worker" || node.type === "reviewer") continue;
		// The end circle has its line at its middle; lift it so that line stays straight.
		const y = node.type === "end" ? PAD + LINK_Y - NODE_WIDTH.end / 2 : PAD;
		positions[node.id] = { x: columnX[node.type] ?? PAD, y };
		bottom = Math.max(bottom, y + sizeOf(sizes, node.id, node.type).height);
	}
	return { positions, bounds: { width: right + PAD, height: bottom + PAD }, railX: right + RAIL_OFFSET, heights, bus };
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
	return { positions, bounds: { width: railX + PAD, height: y - VERTICAL_GAP + PAD }, railX, heights: {}, bus: { plan: 0, merge: 0 } };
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
