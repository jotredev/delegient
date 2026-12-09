import type { Node } from "@xyflow/react";
import { createContext, useContext } from "react";
import type { MapNodeData, MapOrientation } from "../../lib/workflow-graph";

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
	orientation: MapOrientation;
	goToChat: () => void;
	/** Shared clock, refreshed every 30 s, so every card's "time in state" agrees. */
	now: number;
	/** x of the right-hand rail in the vertical layout. */
	railX: number;
};

const noop = () => undefined;

export const WorkflowMapContext = createContext<WorkflowMapContextValue>({
	selection: null,
	select: noop,
	hoveredId: null,
	setHoveredId: noop,
	related: null,
	orientation: "horizontal",
	goToChat: noop,
	now: 0,
	railX: 0,
});

export function useWorkflowMap(): WorkflowMapContextValue {
	return useContext(WorkflowMapContext);
}
