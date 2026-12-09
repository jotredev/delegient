import type { Edge, EdgeProps } from "@xyflow/react";
import { curvePath, railPath, returnPath, spinePath } from "../../lib/workflow-edge-paths";
import type { MapEdgeData } from "../../lib/workflow-graph";
import { useWorkflowMap } from "./WorkflowMapContext";

export type FlowEdge = Edge<MapEdgeData>;

const NEUTRAL = "var(--color-border-strong)";
const MERGED = "var(--sb-purple)";
const RETURN = "var(--sb-coral)";

/** One connection: a plain path, dotted handles at both ends (drawn by the cards), no arrowheads. */
export function WorkflowEdge({ id, source, target, sourceX, sourceY, targetX, targetY, data }: EdgeProps<FlowEdge>) {
	const { orientation, railX, hoveredId } = useWorkflowMap();
	if (!data) return null;
	const a = { x: sourceX, y: sourceY };
	const b = { x: targetX, y: targetY };
	const d =
		data.kind === "return"
			? returnPath(a, b).d
			: orientation === "horizontal"
				? curvePath(a, b)
				: data.kind === "merge"
					? railPath(a, b, railX)
					: spinePath(a, b);

	const merged = data.kind === "merge" || data.kind === "review" || data.kind === "tail" ? data.integrated : false;
	const stroke = data.kind === "return" ? RETURN : merged ? MERGED : NEUTRAL;
	const width = data.kind === "return" ? 1.75 : merged ? 2 : 1.5;
	// Merge lines are dashed until the worker is integrated; the return line is always dashed.
	const dashed = data.kind === "return" || (data.kind === "merge" && !data.integrated);
	const dimmed = hoveredId !== null && source !== hoveredId && target !== hoveredId;
	return (
		<path
			className="wf-edge"
			d={d}
			data-dimmed={dimmed ? "true" : undefined}
			data-edge-id={id}
			data-edge-kind={data.kind}
			fill="none"
			stroke={stroke}
			strokeDasharray={dashed ? "5 4" : undefined}
			strokeWidth={width}
		/>
	);
}
