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
export const ROW_GAP = 16;
export const RETURN_ROW_GAP = 62;
export const VERTICAL_GAP = 18;
export const PAD = 20;
export const FIT_MIN_ZOOM: Record<MapOrientation, number> = { horizontal: 0.8, vertical: 0.6 };

/** Height used for a node React Flow has not measured yet. */
const FALLBACK_HEIGHT = 100;
const VERTICAL_X = { issue: 8, worker: 36, reviewer: 64, final: 36, sync: 36, end: 36 } as const;
const RAIL_OFFSET = 8;

export type LayoutResult = { positions: Record<string, Point>; bounds: Size; railX: number };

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
	const byKind = (kind: MapNodeKind) => graph.nodes.filter((n) => n.type === kind);
	const columnWidth = (kind: MapNodeKind) => {
		const nodes = byKind(kind);
		return nodes.length === 0 ? 0 : Math.max(...nodes.map((n) => sizeOf(sizes, n.id, kind).width));
	};

	// Worker stack: workers in graph order, taller gap under one whose reviewer sends it back.
	// A row is as tall as the taller of the worker and its reviewer, the two centred on each other.
	const workers = byKind("worker");
	let cursor = 0;
	const workerTop: Record<string, number> = {};
	const rowBottom: Record<string, number> = {};
	let lastGap = 0;
	workers.forEach((node, index) => {
		const { height } = sizeOf(sizes, node.id, "worker");
		const reviewerId = node.data.kind === "worker" ? mapId.reviewer(node.data.node.id) : "";
		const rowHeight = graph.nodes.some((n) => n.id === reviewerId) ? Math.max(height, sizeOf(sizes, reviewerId, "reviewer").height) : height;
		workerTop[node.id] = cursor + (rowHeight - height) / 2;
		rowBottom[node.id] = cursor + rowHeight;
		const returned = node.data.kind === "worker" && node.data.returned;
		lastGap = returned ? RETURN_ROW_GAP : ROW_GAP;
		cursor += rowHeight + (index < workers.length - 1 ? lastGap : 0);
	});
	const stackHeight = cursor;
	const centreY = stackHeight / 2;

	// Columns left to right.
	const columns: MapNodeKind[] = ["issue", "worker", "reviewer", "final", "sync", "end"];
	const columnX: Partial<Record<MapNodeKind, number>> = {};
	let x = PAD;
	for (const kind of columns) {
		if (byKind(kind).length === 0) continue;
		columnX[kind] = x;
		x += columnWidth(kind) + COLUMN_GAP;
	}
	const right = x - COLUMN_GAP;

	for (const node of graph.nodes) {
		const { height } = sizeOf(sizes, node.id, node.type);
		let y: number;
		if (node.type === "worker") {
			y = workerTop[node.id];
		} else if (node.type === "reviewer") {
			const workerId = node.data.kind === "reviewer" ? mapId.worker(node.data.node.id) : "";
			const worker = sizeOf(sizes, workerId, "worker");
			y = (workerTop[workerId] ?? 0) + worker.height / 2 - height / 2;
		} else {
			y = centreY - height / 2;
		}
		positions[node.id] = { x: columnX[node.type] ?? PAD, y };
	}

	// Anything centred above the stack (a tall single card) shifts the whole map down.
	const minY = Math.min(0, ...Object.values(positions).map((p) => p.y));
	let bottom = 0;
	for (const node of graph.nodes) {
		const p = positions[node.id];
		p.y += PAD - minY;
		bottom = Math.max(bottom, p.y + sizeOf(sizes, node.id, node.type).height);
	}
	const lastWorker = workers[workers.length - 1];
	if (lastWorker && lastWorker.data.kind === "worker" && lastWorker.data.returned) {
		// `rowBottom` is in stack coordinates; the worker's own shift gives the padding added since.
		bottom = Math.max(bottom, rowBottom[lastWorker.id] + positions[lastWorker.id].y - workerTop[lastWorker.id] + RETURN_ROW_GAP);
	}
	return { positions, bounds: { width: right + PAD, height: bottom + PAD }, railX: right + RAIL_OFFSET };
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
