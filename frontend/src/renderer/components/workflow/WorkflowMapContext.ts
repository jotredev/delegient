import type { Node } from "@xyflow/react";
import { createContext, useContext } from "react";
import type { QueuedSpawn } from "../../lib/spawn-response";
import type { WorkflowAgentDefaults } from "../../lib/workflow-agent";
import type { MapNodeData, MapOrientation } from "../../lib/workflow-graph";
import type { LayoutResult } from "../../lib/workflow-layout";

export type FlowNode = Node<MapNodeData>;

export type WorkflowSelection = { nodeId: string; section?: "request" } | null;

export type WorkflowMapContextValue = {
	selection: WorkflowSelection;
	select: (selection: WorkflowSelection) => void;
	/** The card under the pointer or holding keyboard focus, null when none. */
	hoveredId: string | null;
	setHoveredId: (id: string | null) => void;
	/** The hovered node's neighbourhood (see `relatedNodeIds`); null when nothing is hovered. */
	related: Set<string> | null;
	/** The cards at work or waiting on the person (see `activeNodeIds`); null when none, so nothing is dimmed. */
	focus: Set<string> | null;
	orientation: MapOrientation;
	goToChat: () => void;
	/** Shared clock, refreshed every 30 s, so every card's "time in state" agrees. */
	now: number;
	/** x of the right-hand rail in the vertical layout. */
	railX: number;
	/** The preview's row gaps for lines that pass other worker columns. */
	lanes?: LayoutResult["lanes"];
	/** Height each card is stretched to so the cards of a row match. */
	rowHeights?: Record<string, number>;
	/** A card reports the height of its own content, which the stretch never changes. */
	reportHeight?: (id: string, height: number) => void;
	/** What the project is configured to run, shown in card footers until a node reports its own. */
	agentDefaults: WorkflowAgentDefaults;
	/** The agent of the orchestrator session this map belongs to. */
	orchestratorAgent: string;
	/** The one card that is a Tab stop (arrow keys move between cards); chips and menus follow it. */
	tabStopId: string;
	/** The project's tasks waiting in the worker queue, matched to cards by sub-issue. */
	queue: QueuedSpawn[];
};

const noop = () => undefined;

export const WorkflowMapContext = createContext<WorkflowMapContextValue>({
	selection: null,
	select: noop,
	hoveredId: null,
	setHoveredId: noop,
	related: null,
	focus: null,
	orientation: "horizontal",
	goToChat: noop,
	now: 0,
	railX: 0,
	agentDefaults: {},
	orchestratorAgent: "",
	tabStopId: "",
	queue: [],
});

export function useWorkflowMap(): WorkflowMapContextValue {
	return useContext(WorkflowMapContext);
}
