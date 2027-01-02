import { CiNode } from "./CiNode";
import {
	Background,
	BackgroundVariant,
	ReactFlow,
	ReactFlowProvider,
	useNodesInitialized,
	useReactFlow,
	type EdgeTypes,
	type NodeTypes,
	type OnNodesChange,
} from "@xyflow/react";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import type { WorkflowPlan } from "../../hooks/useWorkflowPlanQuery";
import { buildWorkflowGraph, activeNodeIds, mapId, relatedNodeIds, type MapOrientation } from "../../lib/workflow-graph";
import { nextNodeInDirection, type NavDirection } from "../../lib/workflow-keynav";
import type { WorkflowAgentDefaults } from "../../lib/workflow-agent";
import { computeFitViewport } from "../../lib/workflow-fit";
import { FIT_MIN_ZOOM, layoutWorkflow, sizeSignature, type LayoutResult, type PreviewLayout, type Size } from "../../lib/workflow-layout";
import { cn } from "../../lib/utils";
import { useUiStore } from "../../stores/ui-store";
import "../sessions-board.css";
import { EndNode } from "./EndNode";
import { FinalPrNode } from "./FinalPrNode";
import { IssueNode } from "./IssueNode";
import { ReviewerNode } from "./ReviewerNode";
import { SyncNode } from "./SyncNode";
import { WorkerNode } from "./WorkerNode";
import { WorkflowControls } from "./WorkflowControls";
import { WorkflowEdge, type FlowEdge } from "./WorkflowEdge";
import { WorkflowMapContext, type FlowNode, type WorkflowMapContextValue, type WorkflowSelection } from "./WorkflowMapContext";
import "./workflow-map.css";
import type { QueuedSpawn } from "../../lib/spawn-response";

const NO_QUEUE: QueuedSpawn[] = [];

export type { WorkflowSelection } from "./WorkflowMapContext";
export type WorkflowMapProps = {
	plan: WorkflowPlan;
	selection: WorkflowSelection;
	onSelect: (selection: WorkflowSelection) => void;
	onGoToChat: () => void;
	/** The project's configured agents, shown in card footers until a node reports its own. */
	agentDefaults?: WorkflowAgentDefaults;
	/** The project's tasks waiting in the worker queue. */
	queue?: QueuedSpawn[];
	orchestratorAgent?: string;
	/**
	 * Draws `plan` as the project settings' preview: the whole flow left to right with the workers
	 * in columns, nothing to open, and a camera that only refits when the frame changes.
	 */
	preview?: PreviewLayout;
};

const NO_DEFAULTS: WorkflowAgentDefaults = {};

/** Below this pane width the map is drawn top to bottom. The pane is narrower than the window. */
const VERTICAL_BELOW_PX = 700;
const MIN_ZOOM = 0.4;
/** The preview always shows the whole flow, however small twenty workers make it. */
const PREVIEW_MIN_ZOOM = 0.05;
const MAX_ZOOM = 1.5;
const FIT_MAX_ZOOM = 1;
const CLOCK_MS = 30_000;

// Module-level so React Flow sees stable identities.
const nodeTypes: NodeTypes = {
	issue: IssueNode,
	worker: WorkerNode,
	reviewer: ReviewerNode,
	ci: CiNode,
	final: FinalPrNode,
	sync: SyncNode,
	end: EndNode,
};
const edgeTypes: EdgeTypes = { workflow: WorkflowEdge };

function sameSize(a: Size | undefined, b: Size): boolean {
	return !!a && a.width === b.width && a.height === b.height;
}

/** Size of the pane, in frames: a drag of the pane edge costs one render per frame, not per pixel event. */
function usePaneSize(ref: RefObject<HTMLElement | null>): Size | null {
	const [size, setSize] = useState<Size | null>(null);
	useEffect(() => {
		const el = ref.current;
		if (!el || typeof ResizeObserver === "undefined") return;
		let frame = 0;
		let latest: Size = { width: 0, height: 0 };
		const observer = new ResizeObserver((entries) => {
			const entry = entries[entries.length - 1];
			if (!entry) return;
			// A hidden tab measures 0 x 0: keep the last real size, so nothing is fitted to it.
			if (!entry.contentRect.width || !entry.contentRect.height) return;
			latest = { width: entry.contentRect.width, height: entry.contentRect.height };
			if (frame) return;
			frame = requestAnimationFrame(() => {
				frame = 0;
				setSize(latest);
			});
		});
		observer.observe(el);
		return () => {
			if (frame) cancelAnimationFrame(frame);
			observer.disconnect();
		};
	}, [ref]);
	return size;
}

function useClock(): number {
	const [now, setNow] = useState(() => Date.now());
	useEffect(() => {
		const timer = window.setInterval(() => setNow(Date.now()), CLOCK_MS);
		return () => window.clearInterval(timer);
	}, []);
	return now;
}

function WorkflowMapInner({ plan, selection, onSelect, onGoToChat, agentDefaults = NO_DEFAULTS, orchestratorAgent = "", queue = NO_QUEUE, preview }: WorkflowMapProps) {
	const { t } = useTranslation();
	const paneRef = useRef<HTMLDivElement>(null);
	const paneSize = usePaneSize(paneRef);
	const paneSizeRef = useRef(paneSize);
	paneSizeRef.current = paneSize;
	const orientation: MapOrientation = !preview && paneSize !== null && paneSize.width < VERTICAL_BELOW_PX ? "vertical" : "horizontal";
	const parts = preview?.parts;
	const minZoom = preview ? PREVIEW_MIN_ZOOM : MIN_ZOOM;
	const resolvedTheme = useUiStore((state) => state.resolvedTheme);
	const now = useClock();

	const graph = useMemo(() => buildWorkflowGraph(plan, orientation), [plan, orientation]);
	const [dims, setDims] = useState<Record<string, Size>>({});
	const [layout, setLayout] = useState<LayoutResult>({ positions: {}, railX: 0, bounds: { width: 0, height: 0 } });
	const [laidOutKey, setLaidOutKey] = useState<string | null>(null);
	const [hoveredId, setHoveredId] = useState<string | null>(null);

	const { setViewport, zoomIn, zoomOut, setCenter, getZoom } = useReactFlow();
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
				position: layout.positions[node.id] ?? node.position,
				measured: dims[node.id],
			})),
		[graph, layout.positions, dims],
	);
	const flowEdges = useMemo<FlowEdge[]>(
		() =>
			graph.edges.map((edge) => ({
				...edge,
				selectable: false,
				focusable: false,
				interactionWidth: 0,
			})),
		[graph],
	);

	// Layout runs only when the orientation, the node set or a measured size changed, never on data-only refetches.
	const layoutKey = `${orientation}#${parts ?? ""}#${sizeSignature(graph, dims)}`;
	const allMeasured = graph.nodes.every((node) => dims[node.id]);
	useLayoutEffect(() => {
		if (!nodesInitialized || !allMeasured || laidOutKey === layoutKey) return;
		setLayout(layoutWorkflow(graph, dims, orientation, parts === undefined ? undefined : { parts }));
		setLaidOutKey(layoutKey);
	}, [nodesInitialized, allMeasured, laidOutKey, layoutKey, graph, dims, orientation, parts]);

	// Show the whole map when it fits (never below the readable minimum); when it does not, anchor it
	// to the top-left so the first card is fully visible. Used on the first layout, when the orientation
	// changes, and by the Fit button and the 0 key; later refetches keep the viewport.
	const layoutBounds = layout.bounds;
	const fit = useCallback(
		(duration: number) => {
			const size = paneSizeRef.current;
			if (!size || layoutBounds.width === 0) return;
			const viewport = computeFitViewport(layoutBounds, size, {
				minZoom: parts === undefined ? FIT_MIN_ZOOM[orientation] : PREVIEW_MIN_ZOOM,
				maxZoom: FIT_MAX_ZOOM,
			});
			void setViewport(viewport, { duration });
		},
		[layoutBounds, orientation, parts, setViewport],
	);
	const hasPaneSize = paneSize !== null;
	// The preview's frame also changes with its worker count and the size it is shown at.
	const fitKey =
		parts === undefined ? orientation : `${parts}:${layoutBounds.width}x${layoutBounds.height}:${paneSize?.width}x${paneSize?.height}`;
	const fittedKey = useRef<string | null>(null);
	useEffect(() => {
		// Right after the orientation or the worker count changes the layout is still the old one.
		if (!laidOutKey?.startsWith(`${orientation}#${parts ?? ""}#`) || !hasPaneSize || fittedKey.current === fitKey) return;
		fittedKey.current = fitKey;
		fit(0);
	}, [laidOutKey, orientation, parts, fit, fitKey, hasPaneSize]);

	// One roving Tab stop: the card last focused, else the selected one, else the issue.
	const [focusedId, setFocusedId] = useState<string | null>(null);
	const tabStopId = focusedId ?? selection?.nodeId ?? mapId.issue;

	const focusCard = useCallback(
		(id: string) => {
			const pane = paneRef.current;
			const button = pane?.querySelector<HTMLElement>(`[data-workflow-node="${CSS.escape(id)}"] button[aria-pressed]`);
			if (!pane || !button) return;
			button.focus();
			// Pan only when the card is outside the visible map.
			const box = button.getBoundingClientRect();
			const view = pane.getBoundingClientRect();
			const inside = box.left >= view.left && box.right <= view.right && box.top >= view.top && box.bottom <= view.bottom;
			const position = layout.positions[id];
			const size = dims[id];
			if (!inside && view.width > 0 && position && size) {
				void setCenter(position.x + size.width / 2, position.y + size.height / 2, { zoom: getZoom(), duration: 0 });
			}
		},
		[dims, getZoom, layout.positions, setCenter],
	);

	const onKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
		const target = event.target as HTMLElement;
		if (event.metaKey || event.ctrlKey || event.altKey) return;
		// Menus portal to the body but their events bubble here through React: ignore them and text fields.
		if (!paneRef.current?.contains(target) || target.closest('input, textarea, [contenteditable="true"], [role="menu"]')) return;
		const arrows: Record<string, NavDirection> = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down" };
		const direction = arrows[event.key];
		if (direction) {
			const from = target.closest("[data-workflow-node]")?.getAttribute("data-workflow-node");
			const next = from ? nextNodeInDirection(layout.positions, dims, from, direction) : null;
			if (next) {
				event.preventDefault();
				focusCard(next);
			}
			return;
		}
		if (event.key === "+" || event.key === "=") {
			event.preventDefault();
			void zoomIn({ duration: 0 });
		} else if (event.key === "-") {
			event.preventDefault();
			void zoomOut({ duration: 0 });
		} else if (event.key === "0") {
			event.preventDefault();
			fit(0);
		}
	};

	const related = useMemo(() => (hoveredId ? relatedNodeIds(graph, hoveredId) : null), [graph, hoveredId]);
	const focus = useMemo(() => activeNodeIds(graph), [graph]);
	const context = useMemo<WorkflowMapContextValue>(
		() => ({ selection, select: onSelect, hoveredId, setHoveredId, related, focus, orientation, goToChat: onGoToChat, now, railX: layout.railX, agentDefaults, orchestratorAgent, tabStopId, queue, lanes: layout.lanes }),
		[layout.lanes, selection, onSelect, hoveredId, related, focus, orientation, onGoToChat, now, layout.railX, agentDefaults, orchestratorAgent, tabStopId, queue],
	);

	const ready = laidOutKey !== null;
	return (
		<WorkflowMapContext.Provider value={context}>
			<div
				ref={paneRef}
				role="region"
				aria-label={t(preview ? "settings.workflow.preview.aria" : "workflow.map.aria")}
				// The preview's cards open nothing, so the map itself takes the keyboard.
				tabIndex={preview ? 0 : undefined}
				data-workflow-map-pane=""
				data-ready={ready ? "true" : "false"}
				data-orientation={orientation}
				onFocusCapture={(event) => {
					const id = (event.target as HTMLElement).closest("[data-workflow-node]")?.getAttribute("data-workflow-node");
					if (id) setFocusedId(id);
				}}
				onKeyDown={onKeyDown}
				className={cn("workflow-map size-full overflow-hidden rounded-[18px]", preview && "workflow-preview")}
				style={{ visibility: ready ? "visible" : "hidden" }}
			>
				<ReactFlow<FlowNode, FlowEdge>
					nodes={flowNodes}
					edges={flowEdges}
					nodeTypes={nodeTypes}
					edgeTypes={edgeTypes}
					onNodesChange={onNodesChange}
					onPaneClick={() => onSelect(null)}
					forceColorMode={resolvedTheme}
					nodesDraggable={false}
					nodesConnectable={false}
					elementsSelectable={false}
					nodesFocusable={false}
					edgesFocusable={false}
					panOnDrag
					// A preview inside a scrolling page leaves the wheel to the page.
					panOnScroll={!preview}
					preventScrolling={!preview}
					zoomOnPinch
					zoomOnScroll={false}
					zoomOnDoubleClick={false}
					zoomActivationKeyCode={["Control", "Meta"]}
					minZoom={minZoom}
					maxZoom={MAX_ZOOM}
					proOptions={{ hideAttribution: true }}
				>
					<Background variant={BackgroundVariant.Dots} gap={20} size={1.2} />
					<WorkflowControls minZoom={minZoom} onFit={fit} />
				</ReactFlow>
			</div>
		</WorkflowMapContext.Provider>
	);
}

export function WorkflowMap(props: WorkflowMapProps) {
	return (
		<ReactFlowProvider>
			<WorkflowMapInner {...props} />
		</ReactFlowProvider>
	);
}
