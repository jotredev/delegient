import {
	Background,
	BackgroundVariant,
	ReactFlow,
	ReactFlowProvider,
	useNodesInitialized,
	useReactFlow,
	type Node,
	type NodeProps,
	type NodeTypes,
	type OnNodesChange,
} from "@xyflow/react";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { WorkflowPlan } from "../../hooks/useWorkflowPlanQuery";
import { buildWorkflowGraph, type MapNodeData, type MapNodeKind, type MapOrientation } from "../../lib/workflow-graph";
import {
	FIT_MIN_ZOOM,
	NODE_WIDTH,
	layoutWorkflow,
	sizeSignature,
	type Point,
	type Size,
} from "../../lib/workflow-layout";
import { cn } from "../../lib/utils";
import { useUiStore } from "../../stores/ui-store";
import "./workflow-map.css";

export type WorkflowSelection = { nodeId: string; section?: "request" } | null;
export type WorkflowMapProps = {
	plan: WorkflowPlan;
	selection: WorkflowSelection;
	onSelect: (selection: WorkflowSelection) => void;
	onGoToChat: () => void;
};

type FlowNode = Node<MapNodeData>;

/** Below this pane width the map is drawn top to bottom. The pane is narrower than the window. */
const VERTICAL_BELOW_PX = 700;
const FIT_PADDING_PX = 24;
const MIN_ZOOM = 0.4;
const MAX_ZOOM = 1.5;
const FIT_MAX_ZOOM = 1;

/** Stand-in card until the board-look cards arrive: the node's own title, or its kind. */
function PlainNode({ id, data, selected }: NodeProps<FlowNode>) {
	const label =
		data.kind === "issue"
			? `#${data.plan.issue.number} ${data.plan.issue.title}`
			: data.kind === "worker"
				? `#${data.node.subIssue.number} ${data.node.subIssue.title}`
				: data.kind;
	return (
		<div
			data-workflow-node={id}
			data-selected={selected ? "true" : undefined}
			style={{ width: NODE_WIDTH[data.kind as MapNodeKind] }}
			className={cn(
				"rounded-lg border bg-surface px-3 py-2 text-sm text-foreground",
				selected ? "border-border-strong" : "border-border",
				data.kind === "reviewer" && "text-muted-foreground",
			)}
		>
			{label}
		</div>
	);
}

// Module-level so React Flow sees stable identities.
const nodeTypes: NodeTypes = {
	issue: PlainNode,
	worker: PlainNode,
	reviewer: PlainNode,
	final: PlainNode,
	sync: PlainNode,
	end: PlainNode,
};

function sameSize(a: Size | undefined, b: Size): boolean {
	return !!a && a.width === b.width && a.height === b.height;
}

/** Width of the pane, in frames: a drag of the pane edge costs one render per frame, not per pixel event. */
function usePaneWidth(ref: React.RefObject<HTMLElement | null>): number | null {
	const [width, setWidth] = useState<number | null>(null);
	useEffect(() => {
		const el = ref.current;
		if (!el || typeof ResizeObserver === "undefined") return;
		let frame = 0;
		let latest = 0;
		const observer = new ResizeObserver((entries) => {
			const entry = entries[entries.length - 1];
			if (!entry) return;
			latest = entry.contentRect.width;
			if (frame) return;
			frame = requestAnimationFrame(() => {
				frame = 0;
				setWidth(latest);
			});
		});
		observer.observe(el);
		return () => {
			if (frame) cancelAnimationFrame(frame);
			observer.disconnect();
		};
	}, [ref]);
	return width;
}

function WorkflowMapInner({ plan, selection, onSelect }: WorkflowMapProps) {
	const { t } = useTranslation();
	const paneRef = useRef<HTMLDivElement>(null);
	const paneWidth = usePaneWidth(paneRef);
	const orientation: MapOrientation = paneWidth !== null && paneWidth < VERTICAL_BELOW_PX ? "vertical" : "horizontal";
	const resolvedTheme = useUiStore((state) => state.resolvedTheme);

	const graph = useMemo(() => buildWorkflowGraph(plan, orientation), [plan, orientation]);
	const [dims, setDims] = useState<Record<string, Size>>({});
	const [positions, setPositions] = useState<Record<string, Point>>({});
	const [laidOutKey, setLaidOutKey] = useState<string | null>(null);

	const { fitView } = useReactFlow();
	const fitViewRef = useRef(fitView);
	fitViewRef.current = fitView;
	const nodesInitialized = useNodesInitialized();

	// Measurements come back through onNodesChange (controlled flow); keep only real size changes.
	const onNodesChange = useCallback<OnNodesChange<FlowNode>>((changes) => {
		const next: Record<string, Size> = {};
		for (const change of changes.getByType("dimensions")) {
			if (change.dimensions) next[change.id] = { width: change.dimensions.width, height: change.dimensions.height };
		}
		if (Object.keys(next).length === 0) return;
		setDims((prev) => {
			const changed = Object.entries(next).filter(([id, size]) => !sameSize(prev[id], size));
			return changed.length === 0 ? prev : { ...prev, ...Object.fromEntries(changed) };
		});
	}, []);

	const flowNodes = useMemo<FlowNode[]>(
		() =>
			graph.nodes.map((node) => ({
				id: node.id,
				type: node.type,
				data: node.data,
				position: positions[node.id] ?? node.position,
				selected: selection?.nodeId === node.id,
				measured: dims[node.id],
			})),
		[graph, positions, dims, selection],
	);

	// Layout runs only when the orientation, the node set or a measured size changed, never on data-only refetches.
	const layoutKey = `${orientation}#${sizeSignature(graph, dims)}`;
	const allMeasured = graph.nodes.every((node) => dims[node.id]);
	useLayoutEffect(() => {
		if (!nodesInitialized || !allMeasured || laidOutKey === layoutKey) return;
		setPositions(layoutWorkflow(graph, dims, orientation).positions);
		setLaidOutKey(layoutKey);
	}, [nodesInitialized, allMeasured, laidOutKey, layoutKey, graph, dims, orientation]);

	// Fit on the first layout and when the orientation changes; later refetches keep the viewport.
	const fittedOrientation = useRef<MapOrientation | null>(null);
	useEffect(() => {
		if (laidOutKey === null || fittedOrientation.current === orientation) return;
		fittedOrientation.current = orientation;
		void fitViewRef.current({ minZoom: FIT_MIN_ZOOM[orientation], maxZoom: FIT_MAX_ZOOM, padding: FIT_PADDING_PX });
	}, [laidOutKey, orientation]);

	const ready = laidOutKey !== null;
	return (
		<div
			ref={paneRef}
			role="region"
			aria-label={t("workflow.map.aria")}
			data-workflow-map-pane=""
			data-ready={ready ? "true" : "false"}
			data-orientation={orientation}
			className="workflow-map size-full"
			style={{ visibility: ready ? "visible" : "hidden" }}
		>
			<ReactFlow<FlowNode>
				nodes={flowNodes}
				edges={[]}
				nodeTypes={nodeTypes}
				onNodesChange={onNodesChange}
				onNodeClick={(_, node) => onSelect({ nodeId: node.id })}
				onPaneClick={() => onSelect(null)}
				forceColorMode={resolvedTheme}
				nodesDraggable={false}
				nodesConnectable={false}
				elementsSelectable={false}
				nodesFocusable={false}
				panOnDrag
				panOnScroll
				zoomOnPinch
				zoomOnScroll={false}
				zoomOnDoubleClick={false}
				zoomActivationKeyCode={["Control", "Meta"]}
				minZoom={MIN_ZOOM}
				maxZoom={MAX_ZOOM}
				proOptions={{ hideAttribution: true }}
			>
				<Background variant={BackgroundVariant.Dots} gap={20} size={1.2} />
			</ReactFlow>
		</div>
	);
}

export function WorkflowMap(props: WorkflowMapProps) {
	return (
		<ReactFlowProvider>
			<WorkflowMapInner {...props} />
		</ReactFlowProvider>
	);
}
